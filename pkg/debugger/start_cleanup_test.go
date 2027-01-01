package debugger

import (
	"context"
	"errors"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/internal/cleanup"
	"github.com/MontFerret/ferret/v2/pkg/vm"
)

func TestDebugAdmissionSettlement(t *testing.T) {
	failure := errors.New("before hook's private cleanup")
	n := 0
	services := &fakeSessionServices{beforeRun: func(ctx context.Context) (context.Context, error) {
		n++
		if n == 1 {
			cleanup.Unwinding(ctx, failure)
		}
		return ctx, nil
	}}
	exec := &fakeExecution{startEvent: &vm.DebugExecutionEvent{Reason: vm.DebugStopEntry}}
	s := newLifecycleTestSession(t, exec, services)
	if _, err := s.Start(t.Context()); !errors.Is(err, failure) {
		t.Fatalf("first start = %v", err)
	}
	if _, err := s.Start(t.Context()); err != nil {
		t.Fatalf("second start = %v", err)
	}
}
