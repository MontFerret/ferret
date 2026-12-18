package vm_test

import (
	"fmt"
	"sync/atomic"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/vm"
	"github.com/MontFerret/ferret/v2/test/spec"
	"github.com/MontFerret/ferret/v2/test/spec/exec"
)

func TestVarLoopBindingResourceCleanup(t *testing.T) {
	const query = `
LET cache = []
VAR resource = OPEN(cache)
FOR i IN 1..3 {
    %s
    FILTER i == %d
    resource = @replacement
}
%s
RETURN resource`

	// Rebinding on iteration two copies the same handle twice. Iteration
	// three overwrites the snapshot, leaving only the alias in cache.
	const snapshot = "LET saved = resource FILTER saved != NONE"
	const discard = "LET _ = [cache[0]]"

	var cases []spec.Spec
	for _, tc := range []struct {
		name     string
		binding  string
		after    string
		rebindAt int
	}{
		{"repeated_copy", snapshot, discard, 2},
		{"no_copy", "FILTER resource != NONE", discard, 2},
		{"single_copy", snapshot, discard, 1},
		{"no_discarded_array", snapshot, "", 2},
	} {
		src := fmt.Sprintf(query, tc.binding, tc.rebindAt, tc.after)
		cases = append(cases, exec.Native(src, int64(42), tc.name).WithFixture(loopBindingResourceFixture))
	}

	exec.RunSpecsLevels(t, cases, spec.AllOptimizationLevels()...)
	exec.RunDebugSpecs(t, cases)
}

func loopBindingResourceFixture(*testing.T) (spec.Fixture, error) {
	var opened int
	var closed atomic.Int32

	// OPEN returns a fresh resource to the VM. The local array keeps a
	// reference so the query can read it again after both bindings change.
	open := vm.WithFunction("OPEN", func(ctx runtime.CallContext, args ...runtime.Value) (runtime.Value, error) {
		opened++
		value := newBodyCompletionResource(uint64(opened), &closed)
		if err := args[0].(*runtime.Array).Append(ctx, value); err != nil {
			return nil, err
		}

		return value, nil
	})

	return spec.Fixture{
		Env: []vm.EnvironmentOption{open, vm.WithParam("replacement", runtime.Int(42))},
		After: func(t *testing.T) {
			if got := closed.Load(); opened != 1 || got != 1 {
				t.Errorf("after result and VM close, opened=%d closed=%d, want one each", opened, got)
			}
		},
	}, nil
}
