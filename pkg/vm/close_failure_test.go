package vm

import (
	"context"
	"errors"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/internal/cleanup"
)

// A close failure is cleanup whether it fails its own instruction or follows
// the failure a rethrow handler carries. Its sentinel never reads as the work
// error, so it cannot pass for a cancellation of the run.
func TestCloseFailureIsLabelledCleanup(t *testing.T) {
	for _, tc := range []struct {
		name    string
		handler int
		rethrow bool
	}{
		{"ordinary close", -1, false},
		{"current handler", 3, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var state execState

			trigger := errors.New("trigger")
			state.enterCatch(pendingFailure{err: trigger, kind: errKindRuntime, originPC: 1}, 3)
			state.raiseCloseError(4, tc.handler, context.Canceled)

			var work error
			if tc.rethrow {
				state.rethrowRuntimeAt(6)

				work = trigger
			}

			err := state.failureError()
			if got := cleanup.WorkError(err); got != work {
				t.Fatalf("work error = %v, want %v", got, work)
			}

			if failures := cleanup.ReturnedFailures(err); !errors.Is(failures, context.Canceled) || errors.Is(failures, trigger) {
				t.Fatalf("cleanup failures = %v, want only the close error", failures)
			}

			if isExecutionCancellation(err) {
				t.Fatalf("close error read as a cancellation of the run: %v", err)
			}
		})
	}
}
