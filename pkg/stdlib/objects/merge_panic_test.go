package objects_test

import (
	"context"
	"errors"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/stdlib/objects"
)

// A population fault releases the fresh destination exactly once whether it
// returns or unwinds (#1143); the borrowed sources are never closed.
func TestMergeReleasesDestinationOnPopulationPanic(t *testing.T) {
	payload := errors.New("set panicked")
	for name, merge := range map[string]func(runtime.CallContext, ...runtime.Value) (runtime.Value, error){"shallow": objects.Merge, "deep": objects.MergeDeep} {
		for _, mode := range []string{"error", "panic"} {
			t.Run(name+"/"+mode, func(t *testing.T) {
				ctx := runtime.NewDirectCallContext(t.Context())
				first := &configuredMap{Object: runtime.NewObjectWith(map[string]runtime.Value{"a": runtime.Int(1)})}
				first.onNew = func(created *configuredMap) {
					created.onSet = func(context.Context, runtime.Value, runtime.Value) error {
						if mode == "panic" {
							panic(payload)
						}

						return payload
					}
				}

				var result runtime.Value
				var err error
				recovered := func() (recovered any) {
					defer func() { recovered = recover() }()
					result, err = merge(ctx, first)

					return nil
				}()
				if mode == "panic" {
					if recovered != payload {
						t.Fatalf("panic = %v", recovered)
					}
				} else if recovered != nil || result != runtime.None || !errors.Is(err, payload) {
					t.Fatalf("result = %v, %v, panic = %v", result, err, recovered)
				}

				if first.created == nil || first.created.closes != 1 || first.closes != 0 {
					t.Fatalf("destination closes = %v, source closes = %d", first.created, first.closes)
				}
			})
		}
	}
}
