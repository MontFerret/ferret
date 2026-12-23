package vm_test

import (
	"context"
	"errors"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/bytecode/artifact"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/vm"
	"github.com/MontFerret/ferret/v2/test/spec"
	"github.com/MontFerret/ferret/v2/test/spec/mock"
)

// The first CLOSE is secondary to a UDF failure. The second is an ordinary
// operation error with its own handler, even after a program round trip.
func TestWaitforCallerRecoveryArtifacts(t *testing.T) {
	const query = `FUNC boom() => failx()
		LET first = WAITFOR EVENT 'a' IN @a TRIGGER boom() ON ERROR RETURN checkx()
		LET target = @b
		LET second = WAITFOR EVENT 'b' IN target TRIGGER target <- "b" ON ERROR RETURN 9
		RETURN [first, second]`
	for _, level := range spec.AllOptimizationLevels() {
		program, err := spec.Compile(query, level)
		if err != nil {
			t.Fatal(err)
		}

		for _, format := range []struct {
			name string
			id   artifact.FormatID
		}{{"direct", 0}, {"json", artifact.FormatJSON}, {"msgpack", artifact.FormatMsgPack}} {
			t.Run(level.String()+"/"+format.name, func(t *testing.T) {
				loaded := program
				if format.id != 0 {
					data, err := artifact.Marshal(program, artifact.WithFormat(format.id))
					if err != nil {
						t.Fatal(err)
					}

					loaded, err = artifact.Unmarshal(data)
					if err != nil {
						t.Fatal(err)
					}
				}

				a := &triggerCleanupTarget{TriggerObservable: mock.NewTriggerObservable(), closeErr: errors.New("secondary")}
				b := &triggerCleanupTarget{TriggerObservable: mock.NewTriggerObservable(), closeErr: errors.New("ordinary")}
				var reports []error
				opts := []vm.Option{vm.WithResourceLimit(1), vm.WithCleanupReporter(func(err error) {
					reports = append(reports, err)
				})}
				out, err := spec.RunWith(loaded, opts, vm.WithParam("a", a), vm.WithParam("b", b),
					vm.WithFunction("failx", func(context.Context, ...runtime.Value) (runtime.Value, error) {
						return nil, errors.New("trigger")
					}),
					vm.WithFunction("checkx", func(context.Context, ...runtime.Value) (runtime.Value, error) {
						if a.closeCalls != 1 || len(reports) != 1 || !errors.Is(reports[0], a.closeErr) {
							t.Errorf("at fallback: closes=%d reports=%v", a.closeCalls, reports)
						}

						return runtime.Int(7), nil
					}))
				if err != nil || string(out) != "[7,9]" || len(reports) != 1 || a.closeCalls != 1 || b.closeCalls != 1 {
					t.Fatalf("out=%s err=%v reports=%v closes=%d/%d", out, err, reports, a.closeCalls, b.closeCalls)
				}

				assertTriggerObservableCounts(t, a.TriggerObservable, 1, 0, 1)
				assertTriggerObservableCounts(t, b.TriggerObservable, 1, 1, 1)
			})
		}
	}
}
