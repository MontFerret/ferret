package session

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"github.com/MontFerret/ferret/v2/pkg/encoding"
	"github.com/MontFerret/ferret/v2/pkg/engine/internal/host"
	"github.com/MontFerret/ferret/v2/pkg/engine/internal/resource"
	"github.com/MontFerret/ferret/v2/pkg/fs"
	"github.com/MontFerret/ferret/v2/pkg/internal/cleanup"
	"github.com/MontFerret/ferret/v2/pkg/internal/invocation"
	"github.com/MontFerret/ferret/v2/pkg/logging"
	ferretnet "github.com/MontFerret/ferret/v2/pkg/net"
	"github.com/MontFerret/ferret/v2/pkg/rnd"
	"github.com/MontFerret/ferret/v2/pkg/vm"
)

// Execution owns an ordinary session's borrowed VM, host resources, and permit.
// The native Session owns run admission and hook orchestration. Execution must
// be used serially, except that concurrent Close calls retain the same result.
type Execution struct {
	random            *rnd.Source
	logger            logging.Logger
	closeErr          error
	cleanupReporter   func(error)
	run               *runScope
	network           ferretnet.Network
	hooks             *host.SessionHooks
	filesystem        fs.FileSystem
	environment       *vm.Environment
	encoding          *encoding.Registry
	vm                *vm.VM
	release           PermitRelease
	resources         *resource.Manager
	outputContentType string
	closeOnce         sync.Once
}

type (
	// runScope is the one allocation a run makes for its cleanup route: the
	// scope and the two contexts that carry it. The VM run and materialization
	// have different parent contexts, so each gets its own view of the scope.
	runScope struct {
		exec        scopedContext
		materialize scopedContext
		scope       cleanup.Scope
	}

	// scopedContext adds a cleanup scope to its parent context. Deadline,
	// cancellation, cause and every other value are the parent's.
	scopedContext struct {
		context.Context
		scope *cleanup.Scope
	}
)

// NewExecution acquires session resources and a pooled VM. Failure rolls back
// without close hooks; success transfers cleanup to Execution. The native
// caller must check cancellation before publishing and close on cancellation.
func NewExecution(ctx context.Context, config Config, h *host.Host, hooks *host.SessionHooks, limiter *Limiter, pool *vm.Pool, planClosed <-chan struct{}) (_ *Execution, err error) {
	a := acquisition{limiter: limiter, reporter: h.CleanupReporter}
	defer a.rollback(&err)

	var execution *Execution

	if err = a.prepare(ctx, config, h, planClosed); err == nil {
		execution, err = a.newExecution(config, h, hooks, pool)
	}

	a.returned = true

	return execution, err
}

// CleanupReporter returns the policy detached output can retain.
func (e *Execution) CleanupReporter() func(error) { return e.cleanupReporter }

// BeginRun arms the diagnostic scope before any application hook can run.
func (e *Execution) BeginRun() {
	e.run = &runScope{}
	e.run.scope.Init(e.cleanupReporter)
}

// Run invokes the VM with session services.
func (e *Execution) Run(ctx context.Context) (*vm.Result, error) {
	if e.run == nil {
		e.BeginRun()
	}
	run := e.run
	return e.vm.Run(run.bind(&run.exec, e.extendContext(ctx)), e.environment)
}

// HookContext preserves the caller or the replacement context while routing
// private-operation failures to this session run.
func (e *Execution) HookContext(ctx context.Context) context.Context {
	if !e.hooks.HasRunHooks() {
		return ctx
	}
	return invocation.WithCleanupScope(ctx, &e.run.scope)
}

// BeforeRunFailures settles private work recovered by an admission hook.
func (e *Execution) BeforeRunFailures() error { return e.run.scope.Take() }

// MaterializeAndClose encodes and releases a successful VM result. Separate
// errors let the native Session preserve hook, encoding, and cleanup ordering.
func (e *Execution) MaterializeAndClose(ctx context.Context, result *vm.Result) (output *encoding.Content, materializeErr, closeErr error) {
	ctx = e.extendContext(ctx)

	if run := e.run; run != nil {
		ctx = run.bind(&run.materialize, ctx)
	}

	output, materializeErr = Materialize(ctx, e.encoding, e.outputContentType, result)
	closeErr = result.Close()

	return output, materializeErr, closeErr
}

// SettleRun ends the run's cleanup scope and returns the failures still
// recorded there, for the run's cleanup outcome. A failed VM run has already
// taken its own and joined them to its error.
func (e *Execution) SettleRun() error {
	run := e.run
	e.run = nil

	if run == nil {
		return nil
	}

	return run.scope.Seal()
}

// AbandonRun ends a run that a panic is unwinding. Nothing can be returned
// through the panic, so the recorded failures and closeErr, the result of the
// guard that released the VM result, go to the cleanup reporter.
func (e *Execution) AbandonRun(vmFailures, closeErr error) {
	cleanup.Report(e.cleanupReporter, errors.Join(vmFailures, e.SettleRun(), closeErr))
}

// Close runs close hooks, closes owned host resources, and returns the
// borrowed VM and the permit. Every close hook and owned resource gets one
// attempt whether an earlier one returned an error or panicked, and the VM
// and permit return whatever the cleanups do. Repeated and concurrent calls
// return the same cleanup result. Close must not overlap execution.
func (e *Execution) Close() error {
	e.closeOnce.Do(func() {
		instance := e.vm
		release := e.release
		resources := e.resources

		e.vm = nil
		e.release = nil
		e.filesystem = nil
		e.resources = nil

		// Capacity is returned last and independently of the cleanups above
		// it: services stay live while close hooks run.
		defer func() {
			if release != nil && instance != nil {
				release(instance)
			}
		}()

		if hookErr := e.hooks.RunClose(); hookErr != nil {
			e.closeErr = fmt.Errorf("close hooks: %w", hookErr)
		}

		if closeErr := resources.Close(); closeErr != nil {
			e.closeErr = errors.Join(e.closeErr, closeErr)
		}
	})

	return e.closeErr
}

func (e *Execution) extendContext(parent context.Context) context.Context {
	ctx := parent
	ctx = rnd.WithContext(ctx, e.random)
	ctx = e.logger.WithContext(ctx)
	ctx = encoding.WithReadOnlyRegistry(ctx, e.encoding)
	ctx = fs.WithFileSystem(ctx, e.filesystem)

	return cleanup.PreserveAfterFunc(ferretnet.WithNetwork(ctx, e.network), parent)
}

// bind returns parent extended with the run's scope. It uses view, a slot of
// the run's own allocation, the first time and a separate context for a slot
// that is already handed out, whose holder may still be using it.
func (r *runScope) bind(view *scopedContext, parent context.Context) context.Context {
	if view.Context != nil {
		return cleanup.WithScope(parent, &r.scope)
	}

	view.Context = parent
	view.scope = &r.scope

	return cleanup.PreserveAfterFunc(view, parent)
}

// Value answers the scope lookup and forwards every other key.
func (c *scopedContext) Value(key any) any {
	if cleanup.IsScopeKey(key) {
		return c.scope
	}

	return c.Context.Value(key)
}
