package vm_test

import (
	"errors"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/vm"
	"github.com/MontFerret/ferret/v2/test/spec"
	"github.com/MontFerret/ferret/v2/test/spec/assert"
	"github.com/MontFerret/ferret/v2/test/spec/mock"
)

func TestWaitforEventCloseAfterRecovery(t *testing.T) {
	const wait = `
LET target = @target
LET evt = WAITFOR EVENT "test" IN target
	TRIGGER target <- "test"`

	for _, level := range spec.AllOptimizationLevels() {
		for _, tc := range []struct {
			name     string
			binding  string
			fallback bool
		}{
			{name: "control", binding: "LET v = 7"},
			{name: "recovered", binding: "LET v = (1 / 0) ON ERROR RETURN 7"},
			{name: "control-with-fallback", binding: "LET v = 7", fallback: true},
			{name: "recovered-with-fallback", binding: "LET v = (1 / 0) ON ERROR RETURN 7", fallback: true},
		} {
			t.Run(level.String()+"/"+tc.name, func(t *testing.T) {
				query := tc.binding + wait
				if tc.fallback {
					query += ` ON ERROR RETURN "cleanup"`
				}
				query += "\nRETURN [v, evt]"

				program, err := spec.Compile(query, level)
				if err != nil {
					t.Fatal(err)
				}

				closeErr := errors.New("stream cleanup failed")
				target := &triggerCleanupTarget{
					TriggerObservable: mock.NewTriggerObservable(),
					closeErr:          closeErr,
				}
				out, err := spec.Run(program, vm.WithParam("target", target))

				assertTriggerObservableCounts(t, target.TriggerObservable, 1, 1, 1)
				if target.closeCalls != 1 {
					t.Errorf("got %d stream close attempts, want 1", target.closeCalls)
				}

				if !tc.fallback {
					if !errors.Is(err, closeErr) {
						t.Errorf("want the stream close error, got %s and %v", out, err)
					}

					return
				}

				if err != nil {
					t.Fatal(err)
				}
				if err := assert.EqualJSON(out, `[7,"cleanup"]`); err != nil {
					t.Errorf("want the WAITFOR fallback, got %s: %v", out, err)
				}
			})
		}
	}
}
