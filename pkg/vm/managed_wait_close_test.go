package vm

import (
	"context"
	"errors"
	"io"
	"slices"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/compiler"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

// Reading a closed arm can perform a release within NEXT. A failure there
// cannot stand in for successful exhaustion or the group's actual timeout.
func TestManagedWaitRetirementFault(t *testing.T) {
	for _, fault := range []error{io.EOF, runtime.ErrTimeout, context.Canceled} {
		t.Run(fault.Error(), func(t *testing.T) {
			traversalModes(t, func(t *testing.T, level compiler.OptimizationLevel, policy PanicPolicy) {
				const query = "RETURN WAITFOR EVENT ANY { 'a' IN @a 'b' IN @b } TIMEOUT 1s ON TIMEOUT RETURN 8"
				m := mustNewVM(t, mustCompileAt(t, level, query), WithResourceLimit(2), WithPanicPolicy(policy),
					WithCleanupReporter(func(err error) { t.Errorf("duplicate report: %v", err) }))
				other := errors.New("remaining close")
				a := &traversalObservable{newStrictObservable(), func() error { return fault }}
				b := &traversalObservable{newOpenStrictObservable(nil), func() error { return other }}
				out, err := m.Run(t.Context(), mustNewEnvironment(t, WithParam("a", a), WithParam("b", b)))
				requireManaged(t, m.Close())
				if out != nil || a.stream.closeCount() != 1 || b.stream.closeCount() != 1 ||
					!slices.Equal(traversalCauses(err), []error{fault, other}) {
					t.Fatalf("out=%v causes=%v closes=%d/%d", out, traversalCauses(err), a.stream.closeCount(), b.stream.closeCount())
				}
			})
		})
	}
}

func TestManagedWaitCloseCancellation(t *testing.T) {
	for _, expr := range []string{"'a' IN @a", "ANY { 'a' IN @a 'b' IN @b }", "ALL { 'a' IN @a 'b' IN @b }"} {
		for _, path := range []string{"sentinel", "caller", "rethrow"} {
			t.Run(expr+"/"+path, func(t *testing.T) {
				traversalModes(t, func(t *testing.T, level compiler.OptimizationLevel, policy PanicPolicy) {
					ctx, cancel := context.WithCancelCause(t.Context())
					defer cancel(nil)
					cause, work, release := errors.New("stop"), errors.New("read"), errors.New("release")
					message := runtime.NewValueMessage(runtime.Int(5))
					query := "RETURN WAITFOR EVENT " + expr + " TRIGGER ()"
					if path == "rethrow" {
						message = runtime.NewErrorMessage(work)
					} else {
						query += " ON ERROR RETURN 9"
					}

					a := &traversalObservable{newStrictObservable(message), func() error {
						if path == "sentinel" {
							return context.Canceled
						}

						cancel(cause)

						return release
					}}
					b := newOpenStrictObservable(nil)
					m := mustNewVM(t, mustCompileAt(t, level, query), WithResourceLimit(2), WithPanicPolicy(policy),
						WithCleanupReporter(func(err error) { t.Errorf("duplicate report: %v", err) }))
					out, err := m.Run(ctx, mustNewEnvironment(t, WithParam("a", a), WithParam("b", b)))
					requireManaged(t, m.Close())
					if a.stream.closeCount() != 1 || b.stream.closeCount() != b.subscriptions {
						t.Fatalf("closes=%d/%d", a.stream.closeCount(), b.stream.closeCount())
					}

					if path == "sentinel" {
						requireManaged(t, err)
						if out.Root() != runtime.Int(9) {
							t.Fatalf("fallback=%v", out.Root())
						}

						requireManaged(t, out.Close())

						return
					}

					want := []error{context.Canceled, cause, release}
					if path == "rethrow" {
						want = append([]error{work}, want...)
					}

					if out != nil || !slices.Equal(traversalCauses(err), want) {
						t.Fatalf("out=%v causes=%v want=%v", out, traversalCauses(err), want)
					}
				})
			})
		}
	}
}
