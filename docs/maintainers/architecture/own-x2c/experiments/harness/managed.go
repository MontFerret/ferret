//go:build !ownx2c_patched

package harness

import (
	"context"
	"errors"

	"github.com/MontFerret/ferret/v2/pkg/vm"

	"github.com/MontFerret/ferret/v2/docs/maintainers/architecture/own-x2c/experiments/own"
)

// Managed is one execution of an unmodified baseline VM under an execution
// context that the embedder created. The VM forwards that context untouched,
// so no VM change is needed for natives and capabilities to acquire.
type Managed struct {
	// Ctx is the execution context that was passed to the VM.
	Ctx context.Context

	// Raw is the VM's raw result; nil when the run failed.
	Raw *vm.Result

	// Own is the detached owner of the run's published duties.
	Own *own.Result

	// Err is the execution error.
	Err error

	// CleanupErr is what the terminal drain or the handoff reported.
	CleanupErr error

	// Exec is the sealed execution handle.
	Exec own.Execution
}

// RunManaged begins an execution context, runs the program and performs the
// terminal transition: abort and drain on failure, handoff on success.
func (m *Machine) RunManaged(parent context.Context, opts ...own.Option) (run *Managed) {
	ctx, exec := own.Begin(parent, opts...)
	run = &Managed{Ctx: ctx, Exec: exec}

	defer func() {
		// A panic that escapes the VM still reaches the terminal drain.
		if r := recover(); r != nil {
			run.CleanupErr = exec.Abort()
			panic(r)
		}
	}()

	run.Raw, run.Err = m.VM.Run(ctx, m.Env)

	if run.Err != nil {
		run.CleanupErr = exec.Abort()

		return run
	}

	run.Own, run.CleanupErr = exec.Handoff()

	return run
}

// Root renders the raw root value, or the empty string.
func (r *Managed) Root() string {
	if r.Raw == nil {
		return ""
	}

	return r.Raw.Root().String()
}

// Close disposes the raw result and then its detached duties.
func (r *Managed) Close() error {
	var errs []error

	if r.Raw != nil {
		errs = append(errs, r.Raw.Close())
	}

	if r.Own != nil {
		errs = append(errs, r.Own.Close())
	}

	return errors.Join(errs...)
}
