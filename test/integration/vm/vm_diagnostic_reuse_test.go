package vm_test

import (
	"context"
	"errors"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/compiler"
	"github.com/MontFerret/ferret/v2/pkg/diagnostics"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/source"
	"github.com/MontFerret/ferret/v2/pkg/vm"
	"github.com/MontFerret/ferret/v2/test/spec"
	"github.com/MontFerret/ferret/v2/test/spec/mock"
)

func TestReusedWaitDiagnostic(t *testing.T) {
	program, err := spec.Compile(joinedHostWait, compiler.Full)
	if err != nil {
		t.Fatal(err)
	}

	cause := errors.New("trigger failed")
	cached := &vm.RuntimeError{Diagnostic: diagnostics.NewUnexpectedErrorWith(source.NewAnonymous("host"), "work", cause)}
	for _, opts := range [][]vm.Option{nil, {vm.WithResourceLimit(1)}} {
		target := &triggerCleanupTarget{TriggerObservable: mock.NewTriggerObservable(), closeErr: runtime.ErrTimeout}
		_, err := spec.RunWith(program, opts, vm.WithParam("target", target),
			vm.WithFunction("FAIL", func(context.Context, ...runtime.Value) (runtime.Value, error) {
				return runtime.None, cached
			}))

		d, ok := errors.AsType[*vm.RuntimeError](err)
		if !ok || d.Message != "work" || d.Note != "VM stack: boom" || !errors.Is(err, cached) ||
			!errors.Is(err, cause) || !errors.Is(err, target.closeErr) || target.closeCalls != 1 {
			t.Fatalf("lost work or release: closes=%d error=%v", target.closeCalls, err)
		}

		if cached.Note != "" || cached.Spans != nil || cached.Cause != cause {
			t.Error("changed the host error during cleanup")
		}
	}
}
