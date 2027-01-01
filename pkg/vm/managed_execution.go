package vm

import (
	"context"
	"io"

	"github.com/MontFerret/ferret/v2/pkg/internal/invocation"
	"github.com/MontFerret/ferret/v2/pkg/internal/materialization"
	"github.com/MontFerret/ferret/v2/pkg/internal/ownership"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

type managedExecution struct {
	owner    ownership.Owner
	permit   ownership.Permit
	reporter invocation.Reporter
}

// runManaged surrounds the normal dispatcher, including all FQL recovery.
// No attempt can detach the account or make a cleanup failure trigger retry.
func (vm *VM) runManaged(ctx context.Context, env *Environment) (*Result, error) {
	state := &vm.state
	if state.execution.active() {
		return nil, ownership.ErrBusy
	}

	owner, err := ownership.NewExecution(vm.config.resourceLimit)
	if err != nil {
		return nil, err
	}

	execution := &state.execution
	*execution = managedExecution{owner: owner, reporter: vm.config.cleanupReporter}
	defer func() {
		state.resetRunStorage()
		state.execution = managedExecution{}
	}()

	// On an escaping panic leave the payload on the stack. Cleanup and
	// reporting have their own panic boundaries and no return destination.
	returned := false
	defer func() {
		if !returned {
			execution.permit.Seal()
			faults := state.drainPrivate(nil)
			execution.reporter.Notify(ownership.Join(owner.DrainInto(faults)...))
		}
	}()

	// Only registered calls bind this execution's permit. Other dispatch
	// paths must never fall through to a surrounding owner's account.
	ctx = invocation.Isolate(ctx)

	var root runtime.Value
	if vm.config.panicPolicy == PanicPropagate {
		root, err = vm.runUnchecked(ctx, env)
	} else {
		root, err = vm.runRecovered(ctx, env)
	}

	execution.permit.Seal()
	err = ownership.WithCancellationCause(ctx, err)
	returned = true
	if err != nil {
		failures := state.drainPrivate([]error{err})

		return nil, ownership.Join(owner.DrainInto(failures)...)
	}

	execution.reporter.Notify(ownership.Join(state.drainPrivate(nil)...))
	detached, err := materialization.DetachWithReporter(root, owner, execution.reporter)
	if err != nil {
		return nil, ownership.Join(owner.DrainInto([]error{err})...)
	}

	return &Result{managed: detached}, nil
}

func (e *managedExecution) active() bool {
	return e.owner != (ownership.Owner{})
}

// bind runs only on first host dispatch. The same permit survives callback
// returns, catches, retries and cache hits within this execution.
func (e *managedExecution) bind(parent context.Context) context.Context {
	ctx, permit := invocation.Bind(parent, e.owner, e.reporter)
	e.permit = permit

	return ctx
}

// drainPrivate retires VM-created temporaries. Host publications and loans
// never enter this legacy frame tracker in a managed run.
func (s *execState) drainPrivate(failures []error) []error {
	s.unwindFrames()
	s.deferred.ForEach(func(c io.Closer) {
		if err := ownership.AttemptRelease(c.Close); err != nil {
			failures = append(failures, err)
		}
	})

	return failures
}
