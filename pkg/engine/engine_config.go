package engine

import (
	"errors"
	"fmt"

	"github.com/MontFerret/ferret/v2/pkg/bytecode/artifact"
	"github.com/MontFerret/ferret/v2/pkg/encoding"
	encodingjson "github.com/MontFerret/ferret/v2/pkg/encoding/json"
	encodingmsgpack "github.com/MontFerret/ferret/v2/pkg/encoding/msgpack"
	"github.com/MontFerret/ferret/v2/pkg/engine/internal/host"
	"github.com/MontFerret/ferret/v2/pkg/engine/internal/resource"
	"github.com/MontFerret/ferret/v2/pkg/internal/cleanup"
	"github.com/MontFerret/ferret/v2/pkg/logging"
	"github.com/MontFerret/ferret/v2/pkg/module"
	ferretnet "github.com/MontFerret/ferret/v2/pkg/net"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/stdlib"
)

type config struct {
	network           ferretnet.Network
	library           runtime.Library
	cleanupReporter   func(error)
	resources         *resource.Manager
	hooks             *host.Hooks
	encoding          *encoding.Registry
	params            runtime.Params
	programLoader     *artifact.Loader
	fsRoot            string
	stdlib            stdlib.Set
	logger            []logging.Option
	modules           []module.Module
	optimizationLevel OptimizationLevel
	maxActiveSessions int
	maxIdleVMsPerPlan int
	maxVMsPerPlan     int
	fsReadOnly        bool
}

const (
	defaultMaxActiveSessions = 0 // 0 means no limit on active sessions.
	defaultVMPoolSize        = 8
	defaultMaxVMsPerPlan     = 0 // 0 means no limit on total VMs per plan.
)

func defaultConfig() config {
	return config{
		library:           runtime.NewLibrary(),
		resources:         resource.NewManager(),
		params:            make(map[string]runtime.Value),
		encoding:          encoding.NewRegistry(encodingjson.Default, encodingmsgpack.Default),
		programLoader:     artifact.NewDefaultLoader(),
		hooks:             host.NewHooks(),
		optimizationLevel: OptimizationFull,
		maxActiveSessions: defaultMaxActiveSessions,
		maxIdleVMsPerPlan: defaultVMPoolSize,
		maxVMsPerPlan:     defaultMaxVMsPerPlan,
		stdlib:            stdlib.Full(),
	}
}

func newConfig(setters []Option) (config, error) {
	opts := defaultConfig()

	// Options register what they acquire with this manager. An option or
	// stdlib registration that panics leaves through New unchanged, after
	// what earlier options acquired is released. Rollback uses the reporter installed so far.
	applied := false

	defer func() {
		if !applied {
			cleanup.Report(opts.cleanupReporter, opts.resources.Close())
		}
	}()

	var failures []error
	for _, apply := range setters {
		if apply != nil {
			if failure := apply(&opts); failure != nil {
				failures = append(failures, failure)
			}
		}
	}
	err := errors.Join(failures...)
	if err == nil {
		if registerErr := opts.stdlib.Register(opts.library); registerErr != nil {
			err = fmt.Errorf("stdlib: %w", registerErr)
		}
	}

	applied = true

	if err != nil {
		if closeErr := opts.resources.Close(); closeErr != nil {
			err = errors.Join(err, closeErr)
		}

		return config{}, err
	}

	return opts, nil
}
