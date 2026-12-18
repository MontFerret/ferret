package engine

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"

	"github.com/MontFerret/ferret/v2/pkg/bytecode/artifact"
	"github.com/MontFerret/ferret/v2/pkg/compiler"
	"github.com/MontFerret/ferret/v2/pkg/encoding"
	"github.com/MontFerret/ferret/v2/pkg/engine/internal/bootstrap"
	"github.com/MontFerret/ferret/v2/pkg/engine/internal/host"
	"github.com/MontFerret/ferret/v2/pkg/engine/internal/resource"
	enginesession "github.com/MontFerret/ferret/v2/pkg/engine/internal/session"
	"github.com/MontFerret/ferret/v2/pkg/fs"
	"github.com/MontFerret/ferret/v2/pkg/internal/cleanup"
	"github.com/MontFerret/ferret/v2/pkg/internal/ownership"
	"github.com/MontFerret/ferret/v2/pkg/logging"
	ferretnet "github.com/MontFerret/ferret/v2/pkg/net"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/source"
)

// Engine compiles queries into reusable plans and runs them against the configured host.
// Callers own directly created plans and must close them before the engine.
type Engine struct {
	closeErr          error
	compiler          *compiler.Compiler
	debugCompiler     *compiler.Compiler
	loader            *artifact.Loader
	host              *host.Host
	hooks             *host.Hooks
	resources         *resource.Manager
	limiter           *enginesession.Limiter
	codecView         *codecResolverView
	paramsView        *paramsReaderView
	functionsView     *functionRegistryView
	closeOnce         sync.Once
	closed            atomic.Bool
	optimizationLevel compiler.OptimizationLevel
	idleCap           int
	totalCap          int
}

// New constructs an Engine from the provided options, registers all modules,
// builds the host, and runs engine init hooks. It returns an error if any
// option, module registration, or init hook fails. All non-nil options are
// applied in order, and failures from multiple options are joined before
// construction stops.
func New(setters ...Option) (*Engine, error) {
	opts, err := newConfig(setters)
	if err != nil {
		return nil, err
	}

	compilerLevel, err := opts.optimizationLevel.compilerLevel()
	if err != nil {
		err = fmt.Errorf("compiler: %w", err)
		if closeErr := opts.resources.Close(); closeErr != nil {
			err = errors.Join(err, fmt.Errorf("close engine: %w", closeErr))
		}

		return nil, err
	}

	state, err := bootstrap.Build(bootstrap.Config{
		Host: host.Config{
			Library:    opts.library,
			Params:     opts.params,
			Encoding:   opts.encoding,
			Logger:     opts.logger,
			FSRoot:     opts.fsRoot,
			Network:    opts.network,
			FSReadOnly: opts.fsReadOnly,

			CleanupReporter: opts.cleanupReporter,
		},
		Hooks:             opts.hooks,
		Resources:         opts.resources,
		Modules:           opts.modules,
		OptimizationLevel: compilerLevel,
		MaxActiveSessions: opts.maxActiveSessions,
	})
	if err != nil {
		return nil, err
	}

	return &Engine{
		compiler:          state.Compiler,
		optimizationLevel: compilerLevel,
		debugCompiler:     state.DebugCompiler,
		loader:            opts.programLoader,
		host:              state.Host,
		hooks:             state.Hooks,
		resources:         state.Resources,
		limiter:           state.Limiter,
		codecView:         &codecResolverView{registry: state.Host.Encoding},
		paramsView:        &paramsReaderView{params: state.Host.Params},
		functionsView:     &functionRegistryView{functions: state.Host.Functions},
		idleCap:           opts.maxIdleVMsPerPlan,
		totalCap:          opts.maxVMsPerPlan,
	}, nil
}

// FileSystem returns the filesystem configured for the engine. With no root,
// file operations return [fs.ErrRootNotConfigured]. The filesystem is borrowed
// and remains owned by the engine. Callers must finish using it before calling
// [Engine.Close] and must leave filesystem closure to the engine.
func (e *Engine) FileSystem() fs.FileSystem {
	return e.host.FileSystem
}

// Network returns the engine's configured network service. The caller borrows
// the service. Finish work using an engine-owned network before calling
// [Engine.Close] and leave its cleanup to the engine. A network supplied through
// [WithNetwork] remains caller-owned.
func (e *Engine) Network() ferretnet.Network {
	return e.host.Network
}

// Logger returns the configured engine logger with its writer, level, and
// structured fields. The returned logger shares its field buffer with the engine.
// Derive a child with With().Logger() before calling UpdateContext.
func (e *Engine) Logger() logging.Logger {
	return e.host.Logger
}

// Compile synchronously compiles source into a reusable execution plan. Omitted
// optimization inherits the engine configuration; explicit per-plan options do
// not mutate the engine. The context must be non-nil. Compilation admitted before
// Close may finish afterward; callers must settle it before releasing resources
// used by their compile hooks.
func (e *Engine) Compile(ctx context.Context, src source.Source, opts ...PlanOption) (*Plan, error) {
	return e.compile(ctx, src, false, opts)
}

// CompileDebug compiles a reusable plan with debug metadata and no optimization.
// Context, concurrent closure, and ownership follow Compile.
func (e *Engine) CompileDebug(ctx context.Context, src source.Source, opts ...PlanOption) (*Plan, error) {
	return e.compile(ctx, src, true, opts)
}

// Load decodes a serialized program artifact and wraps it in a reusable plan.
// An admitted load may finish after Close; the caller owns the returned plan.
func (e *Engine) Load(data []byte) (*Plan, error) {
	if e.closed.Load() {
		return nil, runtime.Error(runtime.ErrInvalidOperation, "engine is closed")
	}

	prog, err := e.loader.Load(data)
	if err != nil {
		return nil, err
	}

	return e.newPlan(prog)
}

// Run compiles, executes, and encodes eagerly in a temporary session. It returns
// a caller-owned output handle with nil error after execution admission; terminal
// failures and available content are observed through Consume or Collect.
// Temporary resources are released before return; their cleanup errors remain
// observable through consumption and repeated Output.Close. Keep ctx alive until
// the output is settled, and Close an output abandoned without consumption.
func (e *Engine) Run(ctx context.Context, src source.Source, opts ...SessionOption) (encoding.Output, error) {
	outcome, err := e.run(ctx, src, opts...)
	if err != nil {
		return nil, err
	}

	outcome.reporter = e.host.CleanupReporter
	return newOutput(ctx, outcome), nil
}

// Close runs the engine close hooks and releases engine-scoped resources,
// including the configured rooted filesystem and owned network idle connections.
// It rejects new compilation and loading without waiting for admitted operations
// or closing descendants. Callers must settle outstanding work and close children
// first. Concurrent/repeated calls retain the cleanup result. An engine close
// hook must not recursively call Close on the same engine.
func (e *Engine) Close() error {
	e.closeOnce.Do(func() {
		e.closed.Store(true)
		e.closeErr = e.close()
	})

	return e.closeErr
}

func (e *Engine) run(ctx context.Context, src source.Source, opts ...SessionOption) (outcome runOutcome, err error) {
	plan, err := e.Compile(ctx, src)
	if err != nil {
		return outcome, err
	}

	// The temporary plan and session close on every exit. On a normal return
	// their failures join the error or the output's cleanup outcome. When a
	// panic of the run unwinds through here nothing is returned, so they go
	// to the cleanup reporter and the panic continues unchanged.
	returned := false
	var session *Session
	defer func() {
		var sessionErr error
		if session != nil {
			sessionErr = ownership.AttemptRelease(session.Close)
		}
		closeErr := joinOutputErrors(sessionErr, ownership.AttemptRelease(plan.Close))
		switch {
		case !returned:
			cleanup.Report(e.host.CleanupReporter, closeErr)
		case err != nil:
			err = joinOutputErrors(err, closeErr)
		default:
			outcome.cleanupErr = errors.Join(outcome.cleanupErr, closeErr)
		}
	}()

	session, err = plan.NewSession(ctx, opts...)
	if err != nil {
		returned = true

		return outcome, err
	}

	outcome, err = session.execute(ctx)
	returned = true

	return outcome, err
}
