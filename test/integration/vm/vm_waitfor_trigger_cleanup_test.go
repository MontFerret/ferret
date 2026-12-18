package vm_test

import (
	"context"
	"errors"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/vm"
	"github.com/MontFerret/ferret/v2/test/spec"
	"github.com/MontFerret/ferret/v2/test/spec/mock"
)

type (
	triggerCleanupTarget struct {
		*mock.TriggerObservable
		closeErr   error
		closeCalls int
	}

	triggerCleanupStream struct {
		runtime.Stream
		target *triggerCleanupTarget
	}
)

func (o *triggerCleanupTarget) Subscribe(ctx context.Context, sub runtime.Subscription) (runtime.Stream, error) {
	stream, err := o.TriggerObservable.Subscribe(ctx, sub)
	if err != nil {
		return nil, err
	}

	return &triggerCleanupStream{Stream: stream, target: o}, nil
}

func (s *triggerCleanupStream) Close() error {
	// Count attempts before the underlying mock coalesces repeated closes.
	s.target.closeCalls++

	return errors.Join(s.Stream.Close(), s.target.closeErr)
}

func TestWaitforEventTriggerCleanupPreservesUDFFailure(t *testing.T) {
	const query = `FUNC boom() => FAIL()
LET target = @target
RETURN WAITFOR EVENT "test" IN target
	TRIGGER boom()`

	for _, level := range spec.AllOptimizationLevels() {
		for _, tc := range []struct {
			closeErr error
			name     string
		}{
			{name: "successful-close"},
			{name: "failed-close", closeErr: errors.New("stream cleanup failed")},
		} {
			t.Run(level.String()+"/"+tc.name, func(t *testing.T) {
				program, err := spec.Compile(query, level)
				if err != nil {
					t.Fatal(err)
				}

				target := &triggerCleanupTarget{TriggerObservable: mock.NewTriggerObservable(), closeErr: tc.closeErr}
				triggerErr := errors.New("trigger failed")
				_, err = spec.Run(program,
					vm.WithParam("target", target),
					vm.WithFunction("FAIL", func(runtime.CallContext, ...runtime.Value) (runtime.Value, error) {
						return runtime.None, triggerErr
					}),
				)

				assertTriggerObservableCounts(t, target.TriggerObservable, 1, 0, 1)
				if target.closeCalls != 1 {
					t.Errorf("got %d stream close attempts, want 1", target.closeCalls)
				}
				if !errors.Is(err, triggerErr) {
					t.Errorf("lost the original trigger error, got %v", err)
				}

				assertTriggerRuntimeError(t, err, "called from boom (#1)")
			})
		}
	}
}
