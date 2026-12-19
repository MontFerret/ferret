package vm

import (
	"github.com/ziflex/go-options"

	"github.com/MontFerret/ferret/v2/pkg/vm/test"
)

type (
	PanicPolicy uint8

	config struct {
		cleanupReporter         func(error)
		testing                 test.Testing[*Result]
		resourceLimit           int
		shapeCacheLimit         int
		fastObjectDictThreshold int
		panicPolicy             PanicPolicy
	}

	// Option configures a VM during construction.
	Option = options.Option[config]
)

const (
	defaultShapeCacheLimit         = 128
	defaultFastObjectDictThreshold = 64
)

const (
	PanicRecover PanicPolicy = iota
	PanicPropagate
)

func defaultConfig() config {
	return config{
		shapeCacheLimit:         defaultShapeCacheLimit,
		fastObjectDictThreshold: defaultFastObjectDictThreshold,
		panicPolicy:             PanicRecover,
	}
}

// WithResourceLimit opts normal raw Run calls into explicit host ownership.
// Each run shares its positive limit across host publications and fresh
// cursors in compiled FOR loops and count, and subscriptions in compiled
// single, ANY and ALL event waits. Undeclared iterators are loans on those
// traversal paths. Undeclared subscriptions are fresh. Each fresh arm holds
// one slot through release or rollback. A declared stream loan costs no
// slot and stays with its lender. The independent result retains the account
// through conversion. Default and retained debug execution keep legacy ownership.
//
// Managed FOR requires the compiler's loop markers in
// Program.Metadata.ManagedLoops. Preserve program metadata when storing
// programs. Older programs without markers use legacy iteration, which can
// close undeclared iterators. Recompile their source before relying on
// managed FOR. Labels are debug names only. A managed NewWith rejects loop
// or cleanup markers that do not name their instructions, as do program
// validation, artifact encoding and debug execution. Count does not depend on
// loop markers.
func WithResourceLimit(limit int) Option {
	return options.New(func(cfg *config, limit int) {
		cfg.resourceLimit = limit
	}).
		Value(limit).
		Named("resource limit").
		Validators(options.Positive[int]()).
		Build()
}

// WithCleanupReporter receives unassigned cleanup failures from managed runs.
// The sink must be prompt, concurrency-safe and independent of the operation it
// reports. Missing or panicking sinks get one guarded standard-log fallback.
func WithCleanupReporter(report func(error)) Option {
	return func(cfg *config) error {
		cfg.cleanupReporter = report

		return nil
	}
}

// WithShapeCacheLimit overrides the per-VM shape transition cache size. The
// limit must be positive; invalid values make VM construction fail.
func WithShapeCacheLimit(limit int) Option {
	return options.New(func(cfg *config, limit int) {
		cfg.shapeCacheLimit = limit
	}).
		Value(limit).
		Named("shape cache limit").
		Validators(options.Positive[int]()).
		Build()
}

// WithFastObjectDictThreshold overrides the key count after which FastObject
// switches to dict mode. The threshold must be positive; invalid values make VM
// construction fail.
func WithFastObjectDictThreshold(limit int) Option {
	return options.New(func(cfg *config, limit int) {
		cfg.fastObjectDictThreshold = limit
	}).
		Value(limit).
		Named("fast object dict threshold").
		Validators(options.Positive[int]()).
		Build()
}

// WithPanicPolicy controls panic handling policy during Run.
// PanicRecover wraps panics into runtime errors, while PanicPropagate lets
// panics propagate. Unsupported values make VM construction fail.
func WithPanicPolicy(mode PanicPolicy) Option {
	return options.New(func(cfg *config, mode PanicPolicy) {
		cfg.panicPolicy = mode
	}).
		Value(mode).
		Named("panic policy").
		Validators(options.OneOf(PanicRecover, PanicPropagate)).
		Build()
}

// WithTesting configures a testing instance for the VM, which is used to support test/benchmark-only features like the benchmark result mode.
// This is not intended for public use and may be removed in the future as test/benchmark features are integrated into the public API.
func WithTesting(opts ...test.Option) Option {
	return func(cfg *config) error {
		testing, err := test.NewTesting[*Result](opts)
		if err != nil {
			return err
		}

		cfg.testing = testing

		return nil
	}
}
