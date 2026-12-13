//go:build ownx2d_managed

package qual

import (
	"context"
	"errors"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/compiler"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/sdk"

	"github.com/MontFerret/ferret/v2/docs/maintainers/architecture/own-x2d/experiments/extmod"
	"github.com/MontFerret/ferret/v2/docs/maintainers/architecture/own-x2d/experiments/fixture"
	"github.com/MontFerret/ferret/v2/docs/maintainers/architecture/own-x2d/experiments/harness"
)

// The twelve OWN.X2c counterexamples, re-run against the integrated build.
// Those already covered by a scenario table are named there:
//
//	CX02 TestStaleContextAfterVMReuse        CX07 TestPublication
//	CX04 TestAdmissionLimit                  CX09 TestResultConversionKeepsOriginalPolicy
//	CX05 TestSingleReleaseAuthority          CX10 TestBlockedFactoryAtVMTerminal
//	CX06 TestTraversalPrivateLifetime, TestCaughtTraversalFailureSettlesExitedGuards
//	CX11 own/retention_test.go

// CX01. A context saved by one callback is used by a later callback of the
// same execution: admitted and charged to that execution. A context saved from
// inside a traversal scope is refused once the traversal has ended.
func TestCX01RetainedContextWithinExecution(t *testing.T) {
	eachLevel(t, func(t *testing.T, level compiler.OptimizationLevel) {
		w := fixture.NewWorld()

		var scopeCtx context.Context

		var scopedErr error

		w.SetHook("table", func(context.Context, runtime.Value) (runtime.Value, error) {
			return &fixture.Table{W: w, Rows: 2, OnIterate: func(ctx context.Context) { scopeCtx = ctx }}, nil
		})

		w.SetHook("later", func(_ context.Context, arg runtime.Value) (runtime.Value, error) {
			// Through the execution context that RETAIN saved.
			h, err := sdk.Acquire(w.Retained(0), w.Open("late"))
			if err != nil {
				return runtime.None, err
			}

			// Through the context of the traversal that has ended.
			_, scopedErr = sdk.Acquire(scopeCtx, w.Open("after-scope"))

			return &fixture.Conn{H: h}, nil
		})

		checkScenarioIn(t, level, w, scenario{
			query: `LET a = RETAIN(1) LET rows = (FOR x IN HOOK("table", 0) RETURN x) RETURN USE(HOOK("later", 0))`,
			root:  `"late"`, opens: 2, liveAtReturn: 1,
			order: [][2]string{{"release:cursor", "open:late"}},
		})

		if !errors.Is(scopedErr, sdk.ErrExpired) {
			t.Fatalf("context of an ended traversal: got %v, want ErrExpired", scopedErr)
		}

		if w.Starts() != 2 {
			t.Fatalf("an expired scope reached a factory: %v", w.Events())
		}
	})
}

// CX03. Derivation cannot bypass cancellation, and replacing the context
// loses the authority instead of leaking it.
func TestCX03DerivationAndCancellationBypass(t *testing.T) {
	w := fixture.NewWorld()
	ctx, cancel := context.WithCancelCause(context.Background())
	cause := errors.New("stop")

	var detached, deadline, replaced error

	w.SetHook("probe", func(ctx context.Context, arg runtime.Value) (runtime.Value, error) {
		cancel(cause)

		_, detached = sdk.Acquire(context.WithoutCancel(ctx), w.Open("detached"))

		fresh, stop := context.WithTimeout(context.WithoutCancel(ctx), 1<<40)
		defer stop()

		_, deadline = sdk.Acquire(fresh, w.Open("deadline"))
		_, replaced = sdk.Acquire(context.Background(), w.Open("replaced"))

		return arg, nil
	})

	m := compile(t, compiler.Full, w, `RETURN HOOK("probe", 1)`)

	if _, err := m.Run(ctx); err == nil {
		t.Fatal("a cancelled execution completed")
	}

	if !errors.Is(detached, cause) || !errors.Is(deadline, cause) {
		t.Fatalf("derived contexts: %v / %v, want the cancellation cause", detached, deadline)
	}

	if !errors.Is(replaced, sdk.ErrUnmanaged) {
		t.Fatalf("replaced context: %v, want ErrUnmanaged", replaced)
	}

	if w.Starts() != 0 {
		t.Fatalf("a factory ran after cancellation: %v", w.Events())
	}
}

// CX04 (recoverable form). A refusal at the limit is an ordinary recoverable
// failure and leaves the admitted resource untouched.
func TestCX04LimitRefusalIsRecoverable(t *testing.T) {
	setLimit(t, 1)

	runScenarios(t, []scenario{{
		name:  "caught refusal",
		query: `LET a = OPEN("a") LET b = OPEN("b")? RETURN [USE(a), b]`,
		root:  `["a",null]`, opens: 1, liveAtReturn: 1,
	}})
}

// CX05. A borrowed application resource stays usable after the result that
// carried it is disposed.
func TestCX05BorrowedOutlivesResult(t *testing.T) {
	w := fixture.NewWorld()
	m := compile(t, compiler.Full, w, `RETURN [APP(), PROVIDER().app, PROVIDER()[0]]`)

	res, err := m.Run(context.Background())
	if err != nil {
		t.Fatal(err)
	}

	if err := res.Close(); err != nil {
		t.Fatal(err)
	}

	if err := w.App.Use(); err != nil || w.App.Attempts() != 0 {
		t.Fatalf("borrowed resource after disposal: %v, %d release attempts", err, w.App.Attempts())
	}
}

// CX06 (cancellation exit). A traversal that cancellation interrupts still
// releases its cursor exactly once.
func TestCX06CancelledTraversal(t *testing.T) {
	eachLevel(t, func(t *testing.T, level compiler.OptimizationLevel) {
		w := fixture.NewWorld()
		ctx, cancel := context.WithCancel(context.Background())

		w.SetHook("row", func(_ context.Context, arg runtime.Value) (runtime.Value, error) {
			if arg == runtime.NewInt(2) {
				cancel()
			}

			return arg, nil
		})

		m := compile(t, level, w, `RETURN (FOR x IN TABLE(5) RETURN HOOK("row", x))`)

		if _, err := m.Run(ctx); !errors.Is(err, context.Canceled) {
			t.Fatalf("got %v, want cancellation", err)
		}

		if w.Released("cursor") != 1 || w.Active() != 0 || len(w.Doubles()) != 0 {
			t.Fatalf("after a cancelled traversal: %v", w.Events())
		}
	})
}

// CX08. Independent raw results dispose in either order; the survivor stays
// usable.
func TestCX08IndependentResults(t *testing.T) {
	for _, firstClosed := range []int{0, 1} {
		w := fixture.NewWorld()
		machines := []*harness.Machine{
			compile(t, compiler.Full, w, `RETURN OPEN("r0")`),
			compile(t, compiler.Full, w, `RETURN OPEN("r1")`),
		}

		results := make([]interface{ Close() error }, 2)
		conns := make([]*fixture.Conn, 2)

		for i, machine := range machines {
			res, err := machine.Run(context.Background())
			if err != nil {
				t.Fatal(err)
			}

			results[i], conns[i] = res, res.Root().(*fixture.Conn)
		}

		survivor := 1 - firstClosed

		if err := results[firstClosed].Close(); err != nil {
			t.Fatal(err)
		}

		if err := conns[survivor].H.Use(); err != nil {
			t.Fatalf("survivor after the other result closed: %v", err)
		}

		if err := conns[firstClosed].H.Use(); !errors.Is(err, fixture.ErrReleased) {
			t.Fatalf("closed result's resource: %v", err)
		}

		if err := results[survivor].Close(); err != nil {
			t.Fatal(err)
		}

		if w.Active() != 0 || len(w.Doubles()) != 0 {
			t.Fatalf("after disposal: %v", w.Events())
		}
	}
}

// CX12, and the unknown third-party interface scenario. A module's own
// capability interfaces acquire, lend and scope with no counterpart interface
// in Ferret, no registration of the interface, and no VM-specific dispatch:
// the standard context is the only channel.
func TestCX12ThirdPartyInterface(t *testing.T) {
	eachLevel(t, func(t *testing.T, level compiler.OptimizationLevel) {
		backend := &extmod.Backend{}
		register := func(fns runtime.FunctionDefs) { extmod.Register(fns, backend, backend) }

		m, err := harness.CompileAt(level,
			`LET s = FETCH("doc") LET n = SCAN_COUNT() RETURN [FETCH_STATE(s), FETCH_STATE(s.peer), n]`, nil, register)
		if err != nil {
			t.Fatal(err)
		}

		res, err := m.Run(context.Background())
		if err != nil {
			t.Fatal(err)
		}

		if got := rootJSON(t, res); got != `["doc","doc/peer",3]` {
			t.Fatalf("root %s", got)
		}

		// Two published sessions are still open; the scan's session ended
		// with the module's own operation scope, before Run returned.
		if backend.Opens.Load() != 3 || backend.Releases.Load() != 1 {
			t.Fatalf("opens %d releases %d", backend.Opens.Load(), backend.Releases.Load())
		}

		if err := res.Close(); err != nil {
			t.Fatal(err)
		}

		if backend.Releases.Load() != 3 || backend.Doubles.Load() != 0 {
			t.Fatalf("after disposal: releases %d doubles %d", backend.Releases.Load(), backend.Doubles.Load())
		}
	})

	// A lending implementation of the same interface registers nothing.
	backend := &extmod.Backend{}
	shared := &extmod.Shared{Session: &extmod.Session{ID: "shared"}}

	m, err := harness.CompileAt(compiler.Full, `RETURN FETCH_STATE(FETCH("x"))`, nil,
		func(fns runtime.FunctionDefs) { extmod.Register(fns, shared, backend) })
	if err != nil {
		t.Fatal(err)
	}

	res, err := m.Run(context.Background())
	if err != nil {
		t.Fatal(err)
	}

	_ = res.Close()

	if shared.Session.Released() != 0 {
		t.Fatal("a lent session was released")
	}

	// Direct Go use outside Ferret: unmanaged refuses before opening, and
	// the explicit standalone owner is the caller's disposal boundary.
	if _, err := backend.Fetch(context.Background(), "direct"); !errors.Is(err, sdk.ErrUnmanaged) {
		t.Fatalf("unmanaged direct call: %v", err)
	}

	if backend.Opens.Load() != 0 {
		t.Fatal("an unmanaged call opened a session")
	}

	ctx, dispose := sdk.Standalone(context.Background())

	session, err := backend.Fetch(ctx, "direct")
	if err != nil {
		t.Fatal(err)
	}

	if n, err := extmod.CountRows(ctx, backend); err != nil || n != 3 || backend.Releases.Load() != 1 {
		t.Fatalf("standalone scan: %d %v, releases %d", n, err, backend.Releases.Load())
	}

	if err := dispose(); err != nil || session.Released() != 1 || backend.Doubles.Load() != 0 {
		t.Fatalf("standalone disposal: %v", err)
	}
}
