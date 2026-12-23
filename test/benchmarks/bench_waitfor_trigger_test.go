package benchmarks_test

import (
	"context"
	"errors"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/compiler"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/vm"
	"github.com/MontFerret/ferret/v2/test/spec/mock"
)

const waitForEventTriggerRecoveryQuery = `
FUNC boom() => FAIL()
FUNC listen(target) => WAITFOR EVENT "test" IN target TRIGGER boom()
RETURN listen(@target) ON ERROR RETURN 7`

func BenchmarkCompilerCompileWaitForEventTrigger_Full(b *testing.B) {
	benchmarkCompileQuery(b, waitForEventTriggerRecoveryQuery, compiler.Full)
}

func BenchmarkWaitForEventTriggerRecovery_Full(b *testing.B) {
	failure := errors.New("trigger failed")
	RunBenchmarkFull(b, waitForEventTriggerRecoveryQuery,
		vm.WithParam("target", mock.NewTriggerObservable()),
		vm.WithFunction("FAIL", func(context.Context, ...runtime.Value) (runtime.Value, error) {
			return runtime.None, failure
		}),
	)
}
