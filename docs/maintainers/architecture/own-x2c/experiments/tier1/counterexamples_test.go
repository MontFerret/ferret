//go:build !ownx2c_patched

package tier1

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/MontFerret/ferret/v2/pkg/runtime"

	"github.com/MontFerret/ferret/v2/docs/maintainers/architecture/own-x2c/experiments/extmod"
	"github.com/MontFerret/ferret/v2/docs/maintainers/architecture/own-x2c/experiments/fixture"
	"github.com/MontFerret/ferret/v2/docs/maintainers/architecture/own-x2c/experiments/own"
	"github.com/MontFerret/ferret/v2/docs/maintainers/architecture/own-x2c/experiments/sdkx"
)

// CX01. A context saved by callback A is used during callback B.
// Candidate A admits it: authority is execution scoped (amended guarantee).
// The duty is charged to the same execution and drained at its terminal.
// A saved operation-scope context (B1) is refused once the scope ended.
func TestCX01RetainedContextDuringNextCallback(t *testing.T) {
	w := fixture.NewWorld()
	r := run(t, w, `LET a = HOLD(1) LET b = OPEN_HELD(0, "from-A") RETURN USE(b)`, own.WithLimit(1))

	if r.Err != nil || r.Root() != "from-A" {
		t.Fatalf("execution-scoped authority refused a live execution: %v", r.Err)
	}

	if st := r.Own.Stats(); st.Accepted != 1 || st.Charged != 1 {
		t.Fatalf("not charged to the owning execution: %+v", st)
	}

	settle(t, w, r)

	// The same retention at capacity is refused before the factory runs.
	w = fixture.NewWorld()
	r = run(t, w, `LET a = HOLD(OPEN("first")) RETURN OPEN_HELD(0, "second")`, own.WithLimit(1))

	if !errors.Is(r.Err, own.ErrLimit) || w.Starts() != 1 {
		t.Fatalf("retained context escaped the limit: %v starts %d", r.Err, w.Starts())
	}

	settle(t, w, r)

	// B1: a context saved from inside an operation scope.
	w = fixture.NewWorld()

	var saved context.Context

	w.SetHook("scope", func(ctx context.Context, _ runtime.Value) (runtime.Value, error) {
		return runtime.None, sdkx.Scope(ctx, func(sctx context.Context) error {
			saved = sctx

			return nil
		})
	})
	w.SetHook("late", func(context.Context, runtime.Value) (runtime.Value, error) {
		_, err := sdkx.Acquire(saved, w.Open("late"))
		if !errors.Is(err, sdkx.ErrExpired) {
			return runtime.None, errors.New("ended scope still admits")
		}

		return str("refused"), nil
	})

	r = run(t, w, `LET a = HOOK("scope", 1) RETURN HOOK("late", 1)`)
	if r.Err != nil || r.Root() != "refused" || w.Starts() != 0 {
		t.Fatalf("scope context: %v root %q starts %d", r.Err, r.Root(), w.Starts())
	}

	settle(t, w, r)
}

// CX02. A context saved by one execution is used after completion, while the
// same VM runs a later execution. Enforced for every candidate.
func TestCX02RetainedContextAfterCompletionAndVMReuse(t *testing.T) {
	w := fixture.NewWorld()
	calls := 0

	w.SetHook("step", func(ctx context.Context, _ runtime.Value) (runtime.Value, error) {
		calls++

		if calls == 1 {
			w.Retain(ctx)

			return str("saved"), nil
		}

		for _, stale := range []context.Context{
			w.Retained(0),
			context.WithoutCancel(w.Retained(0)),
			context.WithValue(w.Retained(0), "k", 1),
		} {
			if _, err := sdkx.Acquire(stale, w.Open("stale")); !errors.Is(err, sdkx.ErrExpired) {
				return runtime.None, errors.New("stale authority admitted")
			}
		}

		return str("refused"), nil
	})

	m := compile(t, w, `RETURN HOOK("step", 1)`)
	first := m.RunManaged(context.Background(), own.WithLimit(4))

	if first.Err != nil || first.Root() != "saved" {
		t.Fatal(first.Err)
	}

	// Same VM, second execution, first result still open.
	second := m.RunManaged(context.Background(), own.WithLimit(4))
	if second.Err != nil || second.Root() != "refused" {
		t.Fatalf("second run: %v %q", second.Err, second.Root())
	}

	if w.Starts() != 0 {
		t.Fatalf("stale context started %d factories", w.Starts())
	}

	if st := second.Own.Stats(); st != (own.Stats{}) {
		t.Fatalf("stale context touched the later execution: %+v", st)
	}

	settle(t, w, second)
	settle(t, w, first)
}

// CX03. Deriving a context cannot bypass the execution's cancellation.
func TestCX03DerivationCannotBypassCancellation(t *testing.T) {
	w := fixture.NewWorld()
	cause := errors.New("embedder stopped the query")
	parent, cancel := context.WithCancelCause(context.Background())

	w.SetHook("bypass", func(ctx context.Context, _ runtime.Value) (runtime.Value, error) {
		cancel(cause)

		detached := context.WithoutCancel(ctx)
		fresh, stop := context.WithTimeout(detached, time.Hour)
		defer stop()

		for name, c := range map[string]context.Context{"withoutCancel": detached, "freshDeadline": fresh} {
			_, err := sdkx.Acquire(c, w.Open(name))
			if !errors.Is(err, context.Canceled) || !errors.Is(err, cause) {
				return runtime.None, errors.New(name + " bypassed cancellation")
			}
		}

		// A context that replaces the supplied one entirely is unmanaged.
		if _, err := sdkx.Acquire(context.Background(), w.Open("replaced")); !errors.Is(err, sdkx.ErrUnmanaged) {
			return runtime.None, errors.New("replaced context was not reported as unmanaged")
		}

		return str("refused"), nil
	})

	r := compile(t, w, `RETURN HOOK("bypass", 1)`).RunManaged(parent)

	if w.Starts() != 0 {
		t.Fatalf("%d factories ran after cancellation", w.Starts())
	}

	// The VM reports the cancellation at its own safepoint; either way the
	// hook itself must not have failed.
	if r.Err != nil && !errors.Is(r.Err, context.Canceled) {
		t.Fatalf("unexpected failure: %v", r.Err)
	}

	settle(t, w, r)
}

// CX04. A nested, indirect acquisition at exhausted capacity is refused
// before its factory starts, through getter, helper and custom interface.
func TestCX04NestedIndirectAcquisitionAtCapacity(t *testing.T) {
	w := fixture.NewWorld()
	r := run(t, w, `LET a = OPEN("a") LET p = PROVIDER() RETURN p.connection`, own.WithLimit(1))

	if !errors.Is(r.Err, own.ErrLimit) || w.Starts() != 1 {
		t.Fatalf("getter: %v starts %d", r.Err, w.Starts())
	}

	settle(t, w, r)

	// Recoverable in FQL, and the earlier duty is kept.
	w = fixture.NewWorld()
	r = run(t, w, `LET a = OPEN("a") LET p = PROVIDER() RETURN p.connection ON ERROR RETURN USE(a)`, own.WithLimit(1))

	if r.Err != nil || r.Root() != "a" || w.Starts() != 1 {
		t.Fatalf("caught refusal: %v %q", r.Err, r.Root())
	}

	if st := r.Own.Stats(); st.Refused != 1 {
		t.Fatalf("refusal not counted: %+v", st)
	}

	settle(t, w, r)

	// Native -> helper -> module interface -> getter on the returned view.
	w = fixture.NewWorld()
	backend := &extmod.Backend{}
	m := compile(t, w, `LET s = FETCH("root") RETURN s.peer`, func(fns runtime.FunctionDefs) {
		extmod.Register(fns, backend)
	})
	r = m.RunManaged(context.Background(), own.WithLimit(1))

	if !errors.Is(r.Err, own.ErrLimit) || backend.Opens.Load() != 1 {
		t.Fatalf("custom interface chain: %v opens %d", r.Err, backend.Opens.Load())
	}

	if err := r.Close(); err != nil || backend.Closes.Load() != 1 {
		t.Fatalf("close: %v closes %d", err, backend.Closes.Load())
	}
}

// CX05. A borrowed application resource returned through capabilities is
// never registered and never closed.
func TestCX05BorrowedApplicationResource(t *testing.T) {
	w := fixture.NewWorld()
	shared := &extmod.Shared{Session: &extmod.Session{ID: "app-session"}}
	m := compile(t, w, `LET p = PROVIDER() RETURN [USE(p.app), USE(p[0]), USE(APP()), FETCH_STATE(FETCH("x")), COUNT_SCOPED(LENT(3))]`,
		func(fns runtime.FunctionDefs) { extmod.Register(fns, shared) })
	r := m.RunManaged(context.Background(), own.WithLimit(1))

	if r.Err != nil {
		t.Fatal(r.Err)
	}

	if w.Opens() != 0 || r.Own.Stats().Accepted != 0 {
		t.Fatalf("a loan was registered: opens %d stats %+v", w.Opens(), r.Own.Stats())
	}

	settle(t, w, r)

	if err := w.App.Use(); err != nil || shared.Session.Closed() != 0 {
		t.Fatal("the lender's resource did not survive result disposal")
	}
}

// CX06. Fresh and borrowed cursors on normal and exceptional exits. The
// consumer here is an SDK-style helper using an operation scope. The VM's own
// FOR is covered by the patched baseline (tier 2).
func TestCX06CursorCleanup(t *testing.T) {
	cases := []struct {
		name       string
		query      string
		wantErr    error
		openAtExit int // open when the run returned
		cursor     int // closes of the cursor at disposal
	}{
		{"exhaustion", `RETURN COUNT_SCOPED(TABLE(3))`, nil, 0, 1},
		{"early exit", `RETURN FIRST_SCOPED(TABLE(3))`, nil, 0, 1},
		{"read failure", `RETURN COUNT_SCOPED(TABLE_FAIL(3, 2))`, fixture.ErrBoom, 0, 1},
		{"caught read failure", `RETURN COUNT_SCOPED(TABLE_FAIL(3, 2)) ON ERROR RETURN "caught"`, nil, 0, 1},
		{"rows escape, cursor does not", `RETURN COUNT_SCOPED(TABLE_ROWS(3))`, nil, 3, 1},
		{"borrowed", `RETURN COUNT_SCOPED(LENT(3))`, nil, 0, 0},
		{"producer settles at EOF", `FOR x IN TABLE_EOF(3) RETURN x`, nil, 0, 1},
		{"unscoped consumer is safe but late", `FOR x IN TABLE(3) RETURN x`, nil, 1, 1},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := fixture.NewWorld()
			r := run(t, w, tc.query)

			if !errors.Is(r.Err, tc.wantErr) || (tc.wantErr == nil && r.Err != nil) {
				t.Fatalf("err %v", r.Err)
			}

			if w.Active() != tc.openAtExit {
				t.Fatalf("%d open at return, want %d", w.Active(), tc.openAtExit)
			}

			settle(t, w, r)

			if got := w.ClosedCount("cursor"); got != tc.cursor {
				t.Fatalf("cursor closed %d times, want %d", got, tc.cursor)
			}
		})
	}

	t.Run("self iterator is lent to the traversal", func(t *testing.T) {
		w := fixture.NewWorld()
		r := run(t, w, `LET s = SELF(3) LET n = COUNT_SCOPED(s) LET again = COUNT_SCOPED(s) RETURN [n, again, USE(s)]`)

		if r.Err != nil || r.Root() != `[3,3,"self"]` {
			t.Fatalf("%v %q", r.Err, r.Root())
		}

		settle(t, w, r)

		if w.ClosedCount("self") != 1 {
			t.Fatal("published source closed by a traversal or closed twice")
		}
	})

	t.Run("panic and cancellation", func(t *testing.T) {
		w := fixture.NewWorld()
		parent, cancel := context.WithCancel(context.Background())

		w.SetHook("panic", func(ctx context.Context, _ runtime.Value) (runtime.Value, error) {
			return runtime.None, sdkx.Scope(ctx, func(sctx context.Context) error {
				if _, err := (&fixture.Table{W: w, Rows: 3}).Iterate(sctx); err != nil {
					return err
				}

				panic("consumer panic")
			})
		})
		w.SetHook("cancel", func(ctx context.Context, _ runtime.Value) (runtime.Value, error) {
			n, err := 0, error(nil)

			scopeErr := sdkx.Scope(ctx, func(sctx context.Context) error {
				if _, err = (&fixture.Table{W: w, Rows: 3}).Iterate(sctx); err != nil {
					return err
				}

				cancel()

				// Admission now fails for every further acquisition.
				_, err = sdkx.Acquire(sctx, w.Open("after-cancel"))

				return err
			})

			return runtime.NewInt(n), scopeErr
		})

		r := run(t, w, `RETURN HOOK("panic", 1)`)
		if r.Err == nil || w.Active() != 0 || w.ClosedCount("cursor") != 1 {
			t.Fatalf("panic exit: err %v active %d", r.Err, w.Active())
		}

		settle(t, w, r)

		r = compile(t, w, `RETURN HOOK("cancel", 1)`).RunManaged(parent)
		if !errors.Is(r.Err, context.Canceled) || w.Active() != 0 || w.ClosedCount("cursor") != 2 || w.Starts() != 2 {
			t.Fatalf("cancel exit: err %v active %d starts %d", r.Err, w.Active(), w.Starts())
		}

		settle(t, w, r)
	})
}

// CX07. A published acquisition is followed by a setter failure or panic.
func TestCX07PublicationSurvivesSetterFailure(t *testing.T) {
	w := fixture.NewWorld()
	r := run(t, w, `LET s = STORE() LET r = XPUT(s, "bad", 1) ON ERROR RETURN "caught" RETURN r`)

	if r.Err != nil || r.Root() != "caught" || w.Active() != 1 {
		t.Fatalf("caught setter failure lost its publication: %v active %d", r.Err, w.Active())
	}

	settle(t, w, r)

	for _, query := range []string{
		`RETURN XPUT(STORE(), "bad", 1)`,
		`RETURN XPUT(STORE(), "panic", 1)`,
		`RETURN OPEN_THEN_FAIL("published")`,
	} {
		w = fixture.NewWorld()
		r = run(t, w, query)

		if r.Err == nil || w.Opens() != 1 || w.Active() != 0 {
			t.Fatalf("%s: err %v opens %d active %d", query, r.Err, w.Opens(), w.Active())
		}

		settle(t, w, r)
	}

	// Private work of the failing callback ends with it, not at the terminal.
	w = fixture.NewWorld()
	r = run(t, w, `LET a = OPEN_PRIVATE_THEN_FAIL("temp") ON ERROR RETURN "caught" RETURN [a, OPEN("next") != NONE]`, own.WithLimit(1))

	if r.Err != nil || w.ClosedCount("temp") != 1 || w.Active() != 1 {
		t.Fatalf("private rollback: %v active %d", r.Err, w.Active())
	}

	settle(t, w, r)

	// A producer that rolls back its own partial work restores capacity.
	w = fixture.NewWorld()
	r = run(t, w, `LET s = STORE() LET a = XPUSH(s, "bad") ON ERROR RETURN "caught" RETURN XPUSH(s, "ok")`, own.WithLimit(1))

	if r.Err != nil || w.ClosedCount("append:bad") != 1 || w.Active() != 1 {
		t.Fatalf("producer rollback: %v", r.Err)
	}

	settle(t, w, r)
}

// CX08. Independent raw results are disposed in either order.
func TestCX08IndependentRawResults(t *testing.T) {
	for _, firstClosed := range []int{0, 1} {
		w := fixture.NewWorld()
		m := compile(t, w, `RETURN OPEN("r")`)
		runs := []*struct {
			h *fixture.Handle
		}{{}, {}}
		results := make([]interface{ Close() error }, 2)

		for i := range runs {
			r := m.RunManaged(context.Background(), own.WithLimit(1))
			if r.Err != nil {
				t.Fatal(r.Err)
			}

			runs[i].h = r.Raw.Root().(*fixture.Conn).H
			results[i] = r
		}

		other := 1 - firstClosed

		if err := results[firstClosed].Close(); err != nil {
			t.Fatal(err)
		}

		if runs[firstClosed].h.Closed() != 1 || runs[other].h.Use() != nil {
			t.Fatalf("order %d: disposing one result affected the other", firstClosed)
		}

		if err := results[other].Close(); err != nil || w.Active() != 0 || w.Closes() != 2 {
			t.Fatalf("order %d: %v", firstClosed, err)
		}
	}
}

// CX09. Result conversion acquires after the VM was reused.
func TestCX09ConversionAcquiresAfterVMReuse(t *testing.T) {
	w := fixture.NewWorld()
	m := compile(t, w, `RETURN HOLD(OPEN("root"))`)
	first := m.RunManaged(context.Background(), own.WithLimit(2))
	second := m.RunManaged(context.Background(), own.WithLimit(2)) // VM reused, first still raw

	if first.Err != nil || second.Err != nil {
		t.Fatal(first.Err, second.Err)
	}

	cctx, end, err := first.Own.Conversion(context.Background())
	if err != nil {
		t.Fatal(err)
	}

	// A codec that opens while encoding the first result's root.
	encode := func(ctx context.Context) error {
		if _, err := sdkx.Acquire(ctx, w.Open("codec")); err != nil {
			return err
		}

		_, err := sdkx.Acquire(ctx, w.Open("over-limit"))

		return err
	}

	if err := encode(cctx); !errors.Is(err, own.ErrLimit) {
		t.Fatalf("conversion did not inherit the first result's account: %v", err)
	}

	// The first execution's own context has no rights, and neither result
	// spends the other's capacity.
	if _, err := sdkx.Acquire(w.Retained(0), w.Open("stale")); !errors.Is(err, own.ErrExpired) {
		t.Fatalf("stale execution context during conversion: %v", err)
	}

	if st := second.Own.Stats(); st.Charged != 1 || st.Refused != 0 {
		t.Fatalf("conversion charged the other result: %+v", st)
	}

	if err := first.Close(); !errors.Is(err, own.ErrBusy) {
		t.Fatalf("close during conversion: %v", err)
	}

	end()

	if w.ClosedCount("codec") != 0 {
		t.Fatal("conversion duty ended before raw close")
	}

	if err := first.Own.Close(); err != nil || w.ClosedCount("codec") != 1 || w.Active() != 1 {
		t.Fatalf("first close: %v active %d", err, w.Active())
	}

	settle(t, w, second)
}

// CX10. A blocked dependent factory races terminal disposal. The owner-level
// policies are in own.TestBlockedFactoryAtTerminal; this adds the provider
// lease that keeps a dependency valid without a dependency graph.
func TestCX10DependentFactoryAndProviderLease(t *testing.T) {
	w := fixture.NewWorld()
	pool := newLeasedPool(w)
	entered := make(chan struct{})
	release := make(chan struct{})
	worker := make(chan error, 1)

	w.SetHook("spawn", func(ctx context.Context, _ runtime.Value) (runtime.Value, error) {
		conn, err := sdkx.Acquire(ctx, pool.open)
		if err != nil {
			return runtime.None, err
		}

		// Contract violation: the worker is not joined before the callback
		// returns. The transaction depends on conn.
		go func() {
			_, err := sdkx.Acquire(ctx, func(context.Context) (*leasedTx, error) {
				tx := pool.begin(conn)
				close(entered)
				<-release

				return tx, nil
			})
			worker <- err
		}()

		<-entered

		return str("spawned"), nil
	})

	r := compile(t, w, `RETURN HOOK("spawn", 1)`).RunManaged(context.Background(), own.WithLimit(2), own.WithJoin(false))
	if r.Err != nil {
		t.Fatal(r.Err)
	}

	// Result disposal drains the published connection while the dependent
	// factory is still blocked.
	if err := r.Close(); err != nil {
		t.Fatal(err)
	}

	if pool.physical.Closed() != 0 {
		t.Fatal("the provider lease did not keep the backend open for its dependent")
	}

	close(release)

	if err := <-worker; !errors.Is(err, own.ErrExpired) {
		t.Fatalf("late worker published: %v", err)
	}

	if pool.physical.Closed() != 1 || pool.rollbackSawOpenBackend.Load() != 1 {
		t.Fatalf("dependent rollback ran against a closed backend: closed %d", pool.physical.Closed())
	}

	if st := r.Own.Stats(); st.Charged != 0 || st.Rollbacks != 1 {
		t.Fatalf("late rollback did not return its slot: %+v", st)
	}
}

// CX12. An external module's own interface acquires with no VM dispatch.
func TestCX12ExternalCustomInterface(t *testing.T) {
	w := fixture.NewWorld()
	backend := &extmod.Backend{}
	m := compile(t, w, `LET s = FETCH("doc") RETURN [FETCH_STATE(s), FETCH_STATE(s.peer)]`,
		func(fns runtime.FunctionDefs) { extmod.Register(fns, backend) })
	r := m.RunManaged(context.Background())

	if r.Err != nil || !strings.Contains(r.Root(), "doc/peer") {
		t.Fatalf("%v %q", r.Err, r.Root())
	}

	if backend.Opens.Load() != 2 || backend.Closes.Load() != 0 {
		t.Fatalf("opens %d closes %d", backend.Opens.Load(), backend.Closes.Load())
	}

	if err := r.Close(); err != nil || backend.Closes.Load() != 2 {
		t.Fatalf("close: %v closes %d", err, backend.Closes.Load())
	}

	// Direct Go use outside Ferret: unmanaged is an explicit error, and the
	// explicit standalone owner is the caller's disposal boundary.
	if _, err := backend.Fetch(context.Background(), "direct"); !errors.Is(err, sdkx.ErrUnmanaged) {
		t.Fatalf("unmanaged direct call: %v", err)
	}

	ctx, done := sdkx.Standalone(context.Background())

	session, err := backend.Fetch(ctx, "direct")
	if err != nil || session.Closed() != 0 {
		t.Fatal(err)
	}

	if err := done(); err != nil || session.Closed() != 1 {
		t.Fatal("standalone disposal")
	}
}

// What the unmodified VM cannot do. Its FOR does not bracket the traversal,
// so a finished fresh cursor stays published until the terminal: safe, but
// late. With room for two cursors, three sequential ones are refused. The
// patched baseline (tier 2) runs the same program within the same limit.
func TestUnmodifiedConsumerReleasesLate(t *testing.T) {
	w := fixture.NewWorld()
	r := run(t, w, `RETURN FLATTEN([(FOR a IN TABLE(2) FOR b IN TABLE(2) RETURN b)])`, own.WithLimit(2))

	if !errors.Is(r.Err, own.ErrLimit) || w.Starts() != 2 {
		t.Fatalf("err %v starts %d", r.Err, w.Starts())
	}

	settle(t, w, r)
}
