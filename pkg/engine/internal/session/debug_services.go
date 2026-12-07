package session

import (
	"context"
	"errors"
	"fmt"

	"github.com/MontFerret/ferret/v2/pkg/encoding"
	"github.com/MontFerret/ferret/v2/pkg/engine/internal/host"
	"github.com/MontFerret/ferret/v2/pkg/engine/internal/resource"
	"github.com/MontFerret/ferret/v2/pkg/fs"
	"github.com/MontFerret/ferret/v2/pkg/internal/cleanup"
	"github.com/MontFerret/ferret/v2/pkg/logging"
	ferretnet "github.com/MontFerret/ferret/v2/pkg/net"
	"github.com/MontFerret/ferret/v2/pkg/rnd"
	"github.com/MontFerret/ferret/v2/pkg/vm"
)

type (
	// DebugServices implements debugger.SessionServices for native executions.
	// The debugger serializes its use and owns once-only closure; retained VM state
	// is owned by the debugger, independently of these host resources and permit.
	DebugServices struct {
		random            *rnd.Source
		logger            logging.Logger
		hooks             *host.SessionHooks
		filesystem        fs.FileSystem
		network           ferretnet.Network
		encoding          *encoding.Registry
		limiter           *Limiter
		resources         *resource.Manager
		outputContentType string
		// scope records the cleanup failures the session's private
		// operations cannot return while a panic unwinds through them. A
		// debug session is one execution, so one scope serves all of it.
		scope cleanup.Scope
	}

	// DebugServicesConfig supplies the Session-owned source, borrowed host services,
	// and output settings. Host resources are tracked separately by their manager.
	DebugServicesConfig struct {
		Random            *rnd.Source
		Logger            logging.Logger
		Hooks             *host.SessionHooks
		FileSystem        fs.FileSystem
		Network           ferretnet.Network
		Encoding          *encoding.Registry
		CleanupReporter   func(error)
		OutputContentType string
	}
)

// NewDebugServices binds session services to an already-acquired limiter permit
// and host-resource manager. Construction does not acquire or release resources;
// the caller retains rollback until the debugger session is successfully built.
func NewDebugServices(config DebugServicesConfig, limiter *Limiter, resources *resource.Manager) *DebugServices {
	services := &DebugServices{
		random:            config.Random,
		logger:            config.Logger,
		hooks:             config.Hooks,
		filesystem:        config.FileSystem,
		network:           config.Network,
		encoding:          config.Encoding,
		outputContentType: config.OutputContentType,
		limiter:           limiter,
		resources:         resources,
	}
	services.scope.Init(config.CleanupReporter)

	return services
}

// BeforeRun runs the configured before-run hook chain.
func (s *DebugServices) BeforeRun(ctx context.Context) (context.Context, error) {
	return s.hooks.RunBeforeRun(ctx)
}

// AfterRun runs the configured after-run hooks with the primary execution error.
func (s *DebugServices) AfterRun(ctx context.Context, runErr error) error {
	return s.hooks.RunAfterRun(ctx, runErr)
}

// ExtendContext injects the session host services in their established order,
// then the session's cleanup scope.
func (s *DebugServices) ExtendContext(ctx context.Context) context.Context {
	ctx = rnd.WithContext(ctx, s.random)
	ctx = s.logger.WithContext(ctx)
	ctx = encoding.WithReadOnlyRegistry(ctx, s.encoding)
	ctx = fs.WithFileSystem(ctx, s.filesystem)
	ctx = ferretnet.WithNetwork(ctx, s.network)

	return cleanup.WithScope(ctx, &s.scope)
}

// Materialize encodes output while leaving result cleanup to the debugger.
func (s *DebugServices) Materialize(ctx context.Context, result *vm.Result) (*encoding.Content, error) {
	return Materialize(s.ExtendContext(ctx), s.encoding, s.outputContentType, result)
}

// Close runs close hooks, releases host resources, and finally returns the
// permit. Every close hook and owned resource gets one attempt whether an
// earlier one returned an error or panicked, and the permit returns whatever
// the cleanups do. The cleanup failures that a panic left recorded during the
// execution are returned last.
func (s *DebugServices) Close() error {
	var err error

	defer func() {
		if s.limiter != nil {
			s.limiter.Release()
			s.limiter = nil
		}
	}()

	if s.hooks != nil {
		if hookErr := s.hooks.RunClose(); hookErr != nil {
			err = fmt.Errorf("close hooks: %w", hookErr)
		}
	}

	if closeErr := s.resources.Close(); closeErr != nil {
		err = errors.Join(err, closeErr)
	}

	s.filesystem = nil

	if pending := s.scope.Seal(); pending != nil {
		err = errors.Join(err, pending)
	}

	return err
}
