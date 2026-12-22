package vm

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/compiler"
	"github.com/MontFerret/ferret/v2/pkg/internal/ownership"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

// A canceled factory still owns its grant until rollback. After that run,
// the same VM must accept a new subscription with its own permit.
func TestManagedWaitSingleSetupRollback(t *testing.T) {
	const query = "RETURN WAITFOR EVENT 'a' IN @a"
	traversalModes(t, func(t *testing.T, level compiler.OptimizationLevel, policy PanicPolicy) {
		cause, fault := errors.New("canceled setup"), errors.New("rollback")
		ctx, cancel := context.WithCancelCause(t.Context())
		defer cancel(nil)
		m := mustNewVM(t, mustCompileAt(t, level, query), WithResourceLimit(1), WithPanicPolicy(policy),
			WithCleanupReporter(func(err error) { t.Errorf("unexpected cleanup: %v", err) }))

		var releases int
		a := &waitDeclaration{runtime.String("a"), func(request context.Context) (runtime.StreamGrant, error) {
			if out, err := m.Run(request, nil); out != nil || err != ownership.ErrBusy {
				t.Errorf("reentrant Run returned %v, %v", out, err)
			}

			return runtime.FreshStream(func(context.Context) (runtime.Stream, error) {
				cancel(cause)

				return &waitCanonical{ManagedResource: runtime.NewAcquisition(func() error {
					releases++

					return fault
				})}, nil
			}), nil
		}}
		out, err := m.Run(ctx, mustNewEnvironment(t, WithParam("a", a)))
		if out != nil || releases != 1 || !slices.Equal(traversalCauses(err), []error{context.Canceled, cause, fault}) {
			t.Fatalf("out=%v causes=%v rollbacks=%d", out, traversalCauses(err), releases)
		}

		b := newStrictObservable(runtime.NewValueMessage(runtime.Int(7)))
		out, err = m.Run(t.Context(), mustNewEnvironment(t, WithParam("a", b)))
		requireManaged(t, err)
		if out.Root() != runtime.Int(7) || b.stream.closeCount() != 1 || releases != 1 {
			t.Fatalf("value=%v closes=%d rollbacks=%d", out.Root(), b.stream.closeCount(), releases)
		}

		requireManaged(t, out.Close())
		requireManaged(t, m.Close())
	})
}
