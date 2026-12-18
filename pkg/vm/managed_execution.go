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
	context.Context
	rethrow       *ownership.CursorFailure
	owner         ownership.Owner
	permit        ownership.Permit
	reporter      invocation.Reporter
	recoveryClose int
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

	// A scan can have already settled its own cursor during a panic.
	// Report those faults first and propagate the original work payload.
	returned := false
	defer func() {
		if returned {
			return
		}

		payload := recover()
		var faults []error
		if scan, ok := payload.(*ownership.CursorPanic); ok {
			payload = scan.Payload
			faults = append(faults, scan.Cleanup)
		}

		faults = state.sealAndDrainPrivate(faults)
		execution.reporter.Notify(ownership.Join(owner.DrainInto(faults)...))
		if payload != nil {
			panic(payload)
		}
	}()

	// Registered calls and cursor admission alone use this run's permit.
	// Ordinary I/O must never fall through to the surrounding owner.
	ctx = invocation.Isolate(ctx)
	execution.Context = ctx

	var root runtime.Value
	if vm.config.panicPolicy == PanicPropagate {
		root, err = vm.runUnchecked(ctx, env)
	} else {
		root, err = vm.runRecovered(ctx, env)
	}

	returned = true
	if err != nil {
		failures := state.sealAndDrainPrivate([]error{err})
		failures[0] = ownership.WithCancellationCause(ctx, err)

		return nil, ownership.Join(owner.DrainInto(failures)...)
	}

	execution.reporter.Notify(ownership.Join(state.sealAndDrainPrivate(nil)...))
	detached, err := materialization.DetachWithReporter(root, owner, execution.reporter)
	if err != nil {
		return nil, ownership.Join(owner.DrainInto([]error{err})...)
	}

	return &Result{managed: detached}, nil
}

func (e *managedExecution) active() bool {
	return e.owner != (ownership.Owner{})
}

// The execution is an admission scope only, never a producer's request.
// Runtime asks for its permit only after resolving a fresh declaration.
// A loop over loans needs no binding unless it also calls a host.
func (e *managedExecution) OwnershipPermit() ownership.Permit {
	if e.permit == (ownership.Permit{}) {
		e.permit = e.owner.PermitContext(e.Context)
	}

	return e.permit
}

func (e *managedExecution) bind() context.Context {
	return invocation.BindExecution(e.Context, e.OwnershipPermit(), e.reporter)
}

// Each private cursor is itself a worker that Seal joins. Every callback has
// returned by now, so a committed cursor still open is abandoned: a host that
// never closed it, or a live loop guard. Revoke admission and settle them all
// newest first, so a cursor abandoned inside a loop body precedes the loop's
// own. Seal then joins only operations still opening or rolling back.
func (s *execState) sealAndDrainPrivate(failures []error) []error {
	// A panic in a cleanup handler can prevent its RETHROW.
	if pending := s.execution.rethrow; pending != nil {
		failures = append(failures, pending.Cleanup)
		s.execution.rethrow = nil
	}

	failures = s.execution.permit.SettleAbandoned(failures)
	if len(s.loops) != 0 {
		// Fresh loop cursors are settled already; this only ends the guards.
		failures = s.unwindLoops(-1, -1, failures)
	}

	s.execution.permit.Seal()
	s.unwindFrames()
	s.deferred.ForEach(func(c io.Closer) {
		if err := ownership.AttemptRelease(c.Close); err != nil {
			failures = append(failures, err)
		}
	})

	return failures
}
