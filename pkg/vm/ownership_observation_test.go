package vm

import (
	"context"
	"errors"
	"reflect"
	goruntime "runtime"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/sdk"
)

// Probe the execution directly during an opener. The isolated request
// passed to the producer has no admission rights of its own.
func accountFull(t *testing.T, m *VM) bool {
	t.Helper()

	slot, err := m.state.execution.permit.Reserve()
	if errors.Is(err, sdk.ErrResourceLimit) {
		return true
	}

	if err != nil {
		t.Errorf("unexpected reservation error: %v", err)
	} else if err := slot.Cancel(); err != nil {
		t.Error(err)
	}

	return false
}

func readerStopped(ctx context.Context) bool {
	select {
	case <-ctx.Done():
		return true
	default:
		return false
	}
}

// Both legacy consumers honor a declared loan. A zero close count cannot
// distinguish them. At the producer callback, identify the actual Go entry
// point by address, independent of program labels and compiler metadata.
func cursorConsumer() string {
	var pcs [32]uintptr
	n := goruntime.Callers(2, pcs[:])
	frames := goruntime.CallersFrames(pcs[:n])
	for {
		frame, more := frames.Next()
		switch frame.Entry {
		case reflect.ValueOf(runtime.OpenScopedCursor).Pointer():
			return "scoped"
		case reflect.ValueOf(openLoopIterator).Pointer():
			return "loop"
		case reflect.ValueOf(runtime.ForEach).Pointer():
			return "forEach"
		}

		if !more {
			return "unknown"
		}
	}
}
