package session

import (
	"context"
	"errors"
	"fmt"

	"github.com/MontFerret/ferret/v2/pkg/bytecode"
	"github.com/MontFerret/ferret/v2/pkg/debugger"
	"github.com/MontFerret/ferret/v2/pkg/engine/internal/host"
	"github.com/MontFerret/ferret/v2/pkg/engine/internal/resource"
	"github.com/MontFerret/ferret/v2/pkg/fs"
	"github.com/MontFerret/ferret/v2/pkg/internal/cleanup"
	"github.com/MontFerret/ferret/v2/pkg/internal/ownership"
	"github.com/MontFerret/ferret/v2/pkg/logging"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/vm"
)

// acquisition retains rollback until it constructs the final execution owner.
// It is local to one constructor and never escapes to native engine code.
type acquisition struct {
	logger      logging.Logger
	filesystem  fs.FileSystem
	environment *vm.Environment
	resources   *resource.Manager
	limiter     *Limiter
	reporter    func(error)
	acquired    bool
	transferred bool
	// returned is set once construction is about to return normally. While
	// it is unset a deferred rollback is running because a panic unwinds.
	returned bool
}

func (a *acquisition) prepare(ctx context.Context, config Config, h *host.Host, planClosed <-chan struct{}) error {
	logger, err := logging.NewFrom(h.Logger, config.Logger...)
	if err != nil {
		return fmt.Errorf("logger: %w", err)
	}

	a.logger = logger

	if err := a.limiter.Acquire(ctx, planClosed); err != nil {
		return err
	}

	a.acquired = true
	a.resources = resource.NewManager()

	if err := a.resources.Borrow(resource.FileSystem); err != nil {
		return err
	}

	if err := a.resources.Borrow(resource.Network); err != nil {
		return err
	}

	a.filesystem = h.FileSystem

	if config.FSRoot != "" {
		a.filesystem, err = fs.New(fs.WithRoot(config.FSRoot), fs.WithReadOnly(h.FSReadOnly))
		if err != nil {
			return fmt.Errorf("filesystem: %w", err)
		}

		if err := a.resources.Own(resource.FileSystem, a.filesystem.Close); err != nil {
			return err
		}
	}

	a.environment, err = vm.ExtendEnvironment(&vm.Environment{
		Functions: h.Functions,
		Params:    h.Params,
	}, config.Environment)

	return err
}

func (a *acquisition) newExecution(config Config, h *host.Host, hooks *host.SessionHooks, pool *vm.Pool) (*Execution, error) {
	instance, err := pool.Acquire()
	if err != nil {
		if errors.Is(err, vm.ErrPoolClosed) {
			return nil, runtime.Error(runtime.ErrInvalidOperation, "plan is closed")
		}

		return nil, err
	}

	execution := &Execution{
		random:            config.newRandomSource(),
		vm:                instance,
		environment:       a.environment,
		logger:            a.logger,
		filesystem:        a.filesystem,
		network:           h.Network,
		encoding:          h.Encoding,
		outputContentType: config.OutputContentType,
		hooks:             hooks,
		release:           NewPermitRelease(a.limiter, pool),
		resources:         a.resources,
		cleanupReporter:   a.reporter,
	}
	a.transferred = true

	return execution, nil
}

func (a *acquisition) newDebugSession(config Config, h *host.Host, hooks *host.SessionHooks, program *bytecode.Program) (_ *debugger.Session, err error) {
	instance, err := vm.NewWith(program, vm.WithCleanupErrorReporter(a.reporter))
	if err != nil {
		return nil, err
	}

	// Until the debugger session owns it, the dedicated VM is closed on
	// every exit: a returned setup error carries the close failure, and a
	// setup panic leaves it to the cleanup reporter.
	closeVM := instance.Close
	settled := false

	defer func() {
		if a.transferred {
			return
		}

		closeErr := ownership.AttemptRelease(closeVM)
		if !settled {
			cleanup.Report(a.reporter, closeErr)

			return
		}

		if closeErr != nil {
			err = errors.Join(err, closeErr)
		}
	}()

	execution, err := vm.NewDebugExecution(instance, a.environment)
	if err != nil {
		settled = true

		return nil, err
	}

	closeVM = execution.Close

	session, err := debugger.NewSession(debugger.Config{
		Execution: execution,
		Values:    vm.NewDebugValueAccess(),
		Services: NewDebugServices(DebugServicesConfig{
			Random:            config.newRandomSource(),
			Hooks:             hooks,
			Encoding:          h.Encoding,
			OutputContentType: config.OutputContentType,
			Logger:            a.logger,
			FileSystem:        a.filesystem,
			Network:           h.Network,
			CleanupReporter:   a.reporter,
		}, a.limiter, a.resources),
		Source:               program.Source,
		DebugPoints:          program.Metadata.DebugPoints,
		Params:               program.Params,
		Format:               config.DebugFormat,
		CleanupErrorReporter: a.reporter,
	})
	settled = true

	if err != nil {
		return nil, err
	}

	a.transferred = true

	return session, nil
}

// rollback releases what a failed construction acquired. A returned error
// carries the cleanup failures after it. A construction panic keeps
// propagating unchanged, so the failures go to the cleanup reporter instead.
func (a *acquisition) rollback(err *error) {
	if !a.acquired || a.transferred {
		return
	}

	a.acquired = false

	// Keep permit release independent of resource cleanup, including its panics.
	defer a.limiter.Release()

	if a.resources == nil {
		return
	}

	closeErr := a.resources.Close()
	if closeErr == nil {
		return
	}

	if !a.returned {
		cleanup.Report(a.reporter, closeErr)

		return
	}

	*err = errors.Join(*err, closeErr)
}
