package vm

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/MontFerret/ferret/v2/pkg/compiler"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

// abandonHarness registers hosts that open fresh cursors through their call
// context and keep them without closing, breaking the documented contract.
type abandonHarness struct {
	trace   strings.Builder
	cursors []runtime.Cursor
	reports []error
}

func (h *abandonHarness) source(name string, fault error) *traversalSource {
	src := &traversalSource{Value: runtime.String(name), trace: &h.trace}
	if fault != nil {
		src.onRelease = func(int) error { return fault }
	}

	return src
}

func (h *abandonHarness) leak(ctx context.Context, args ...runtime.Value) (runtime.Value, error) {
	src, ok := args[0].(runtime.Iterable)
	if !ok {
		return nil, errors.New("leakx expects an iterable")
	}

	cursor, err := runtime.OpenScopedCursor(ctx, ctx, src)
	if err != nil {
		return nil, err
	}

	h.cursors = append(h.cursors, cursor)

	return runtime.True, nil
}

func (h *abandonHarness) vm(t *testing.T, level compiler.OptimizationLevel, policy PanicPolicy, query string) *VM {
	t.Helper()

	return mustNewVM(t, mustCompileAt(t, level, query), WithResourceLimit(4), WithPanicPolicy(policy),
		WithCleanupReporter(func(err error) { h.reports = append(h.reports, err) }))
}

// runWithin fails the test instead of hanging when Run never returns.
func runWithin(t *testing.T, ctx context.Context, m *VM, env *Environment) (out *Result, caught any, err error) {
	t.Helper()
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer func() { caught = recover() }()
		out, err = m.Run(ctx, env)
	}()

	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("run did not return with an abandoned cursor")
	}

	return out, caught, err
}

func TestManagedAbandonedCursorSuccess(t *testing.T) {
	for _, failing := range []bool{false, true} {
		name := "clean"
		if failing {
			name = "failing release"
		}

		t.Run(name, func(t *testing.T) {
			traversalModes(t, func(t *testing.T, level compiler.OptimizationLevel, policy PanicPolicy) {
				var h abandonHarness
				var fault error
				if failing {
					fault = errors.New("release")
				}

				m := h.vm(t, level, policy, "RETURN leakx(@a)")
				env := mustNewEnvironment(t, WithParam("a", h.source("A", fault)), WithFunction("leakx", h.leak))
				out, caught, err := runWithin(t, t.Context(), m, env)
				if err != nil || caught != nil || out.Root() != runtime.True {
					t.Fatalf("out=%v err=%v panic=%v", out, err, caught)
				}

				if got := h.trace.String(); got != "+A-A" {
					t.Fatalf("trace %q", got)
				}
				if failing != (len(h.reports) == 1) || (failing && h.reports[0] != fault) || len(h.reports) > 1 {
					t.Fatalf("reports %v", h.reports)
				}

				// The host may still close late; nothing is left to release.
				requireManaged(t, h.cursors[0].Close())
				requireManaged(t, out.Close())
				requireManaged(t, m.Close())
				if got := h.trace.String(); got != "+A-A" {
					t.Fatalf("late close released again: %q", got)
				}
			})
		})
	}
}

func TestManagedAbandonedCursorFailure(t *testing.T) {
	traversalModes(t, func(t *testing.T, level compiler.OptimizationLevel, policy PanicPolicy) {
		var h abandonHarness
		work, fault := errors.New("work"), errors.New("release")
		m := h.vm(t, level, policy, "LET a = leakx(@a) RETURN failx(a)")
		env := mustNewEnvironment(t, WithParam("a", h.source("A", fault)), WithFunction("leakx", h.leak),
			WithFunction("failx", func(context.Context, ...runtime.Value) (runtime.Value, error) {
				return nil, work
			}))

		out, caught, err := runWithin(t, t.Context(), m, env)
		if out != nil || caught != nil || len(h.reports) != 0 {
			t.Fatalf("out=%v panic=%v reports=%v", out, caught, h.reports)
		}

		parts := errorParts(err)
		if len(parts) != 2 || !errors.Is(parts[0], work) || parts[1] != fault {
			t.Fatalf("error lost the primary or the release fault: %v", err)
		}
		if got := h.trace.String(); got != "+A-A" {
			t.Fatalf("trace %q", got)
		}
		requireManaged(t, m.Close())
	})
}

func TestManagedAbandonedCursorCancellation(t *testing.T) {
	traversalModes(t, func(t *testing.T, level compiler.OptimizationLevel, policy PanicPolicy) {
		var h abandonHarness
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()

		// Cancel only once the host holds the abandoned cursor and blocks, so
		// the run is always cancelled mid-execution however slow setup is.
		blocked := make(chan struct{})
		go func() {
			select {
			case <-blocked:
				cancel()
			case <-ctx.Done():
			}
		}()

		m := h.vm(t, level, policy, "LET a = leakx(@a) RETURN waitx(a)")
		env := mustNewEnvironment(t, WithParam("a", h.source("A", nil)), WithFunction("leakx", h.leak),
			WithFunction("waitx", func(ctx context.Context, _ ...runtime.Value) (runtime.Value, error) {
				close(blocked)
				<-ctx.Done()

				return nil, ctx.Err()
			}))

		out, caught, err := runWithin(t, ctx, m, env)
		if out != nil || caught != nil || !errors.Is(err, context.Canceled) {
			t.Fatalf("out=%v err=%v panic=%v", out, err, caught)
		}
		if got := h.trace.String(); got != "+A-A" || len(h.reports) != 0 {
			t.Fatalf("trace=%q reports=%v", got, h.reports)
		}
		requireManaged(t, m.Close())
	})
}

func TestManagedAbandonedCursorPanic(t *testing.T) {
	traversalModes(t, func(t *testing.T, level compiler.OptimizationLevel, policy PanicPolicy) {
		var h abandonHarness
		work, fault := errors.New("work"), errors.New("release")
		m := h.vm(t, level, policy, "LET a = leakx(@a) RETURN panicx(a)")
		env := mustNewEnvironment(t, WithParam("a", h.source("A", fault)), WithFunction("leakx", h.leak),
			WithFunction("panicx", func(context.Context, ...runtime.Value) (runtime.Value, error) {
				panic(work)
			}))

		out, caught, err := runWithin(t, t.Context(), m, env)
		if out != nil {
			t.Fatalf("out=%v", out)
		}
		if got := h.trace.String(); got != "+A-A" {
			t.Fatalf("trace %q", got)
		}

		if policy == PanicPropagate {
			if caught != work || err != nil || len(h.reports) != 1 || h.reports[0] != fault {
				t.Fatalf("panic=%v err=%v reports=%v", caught, err, h.reports)
			}
		} else {
			parts := errorParts(err)
			if caught != nil || len(h.reports) != 0 || len(parts) != 2 || !errors.Is(parts[0], work) || parts[1] != fault {
				t.Fatalf("panic=%v err=%v reports=%v", caught, err, h.reports)
			}
		}
		requireManaged(t, m.Close())
	})
}

// A host can keep publishing from another goroutine while the run ends.
// Whichever side wins, the cursor is released exactly once.
func TestManagedAbandonedCursorRacingPublication(t *testing.T) {
	for _, policy := range []PanicPolicy{PanicRecover, PanicPropagate} {
		for range 50 {
			var h abandonHarness
			start := make(chan struct{})
			published := make(chan error, 1)
			m := h.vm(t, compiler.Full, policy, "LET a = leakx(@a) LET b = racex(a) RETURN b")
			env := mustNewEnvironment(t, WithParam("a", h.source("A", nil)),
				WithFunction("leakx", func(ctx context.Context, args ...runtime.Value) (runtime.Value, error) {
					out, err := h.leak(ctx, args...)
					if err == nil {
						cursor := h.cursors[0]
						go func() {
							<-start
							published <- cursor.Publish()
						}()
					}

					return out, err
				}),
				WithFunction("racex", func(_ context.Context, args ...runtime.Value) (runtime.Value, error) {
					close(start)

					return args[0], nil
				}))

			out, caught, err := runWithin(t, t.Context(), m, env)
			if err != nil || caught != nil {
				t.Fatalf("err=%v panic=%v", err, caught)
			}

			if perr := <-published; perr != nil && !errors.Is(perr, runtime.ErrOwnershipUnavailable) {
				t.Fatalf("publish = %v", perr)
			}
			requireManaged(t, out.Close())
			requireManaged(t, m.Close())
			if got := h.trace.String(); got != "+A-A" || len(h.reports) != 0 {
				t.Fatalf("trace=%q reports=%v", got, h.reports)
			}
		}
	}
}

// Terminal cleanup releases loop guards and abandoned host cursors together,
// newest acquisition first.
func TestManagedAbandonedCursorOrder(t *testing.T) {
	traversalModes(t, func(t *testing.T, level compiler.OptimizationLevel, policy PanicPolicy) {
		var h abandonHarness
		work := errors.New("work")
		m := h.vm(t, level, policy, "LET a = leakx(@a) RETURN (FOR x IN @f LET b = leakx(@b) RETURN failx(a, b, x))")
		env := mustNewEnvironment(t, WithParam("a", h.source("A", nil)), WithParam("f", h.source("F", nil)),
			WithParam("b", h.source("B", nil)), WithFunction("leakx", h.leak),
			WithFunction("failx", func(context.Context, ...runtime.Value) (runtime.Value, error) {
				return nil, work
			}))

		_, caught, err := runWithin(t, t.Context(), m, env)
		if caught != nil || !errors.Is(err, work) {
			t.Fatalf("err=%v panic=%v", err, caught)
		}
		if got := h.trace.String(); got != "+A+F+B-B-F-A" || len(h.reports) != 0 {
			t.Fatalf("trace=%q reports=%v", got, h.reports)
		}
		requireManaged(t, m.Close())
	})
}

func errorParts(err error) []error {
	if joined, ok := err.(interface{ Unwrap() []error }); ok {
		return joined.Unwrap()
	}

	return []error{err}
}
