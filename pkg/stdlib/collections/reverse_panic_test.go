package collections_test

import (
	"errors"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/stdlib/collections"
)

// A population fault releases the fresh destination exactly once whether it
// returns or unwinds (#1143); the borrowed source is never closed.
func TestReverseReleasesDestinationOnPopulationPanic(t *testing.T) {
	payload := errors.New("append panicked")
	for _, mode := range []string{"error", "panic"} {
		t.Run(mode, func(t *testing.T) {
			ctx := runtime.NewDirectCallContext(t.Context())
			source := &configuredList{Array: runtime.NewArrayWith(runtime.Int(1), runtime.Int(2)), expected: ctx, calls: make(map[string]int), failures: make(map[string]error)}
			if mode == "error" {
				source.failures["Append"] = payload
			} else {
				source.after = func(name string) {
					if name == "Append" {
						panic(payload)
					}
				}
			}

			var result runtime.Value
			var err error
			recovered := func() (recovered any) {
				defer func() { recovered = recover() }()
				result, err = collections.Reverse(ctx, source)

				return nil
			}()
			if mode == "panic" {
				if recovered != payload {
					t.Fatalf("panic = %v", recovered)
				}
			} else if recovered != nil || result != runtime.None || !errors.Is(err, payload) {
				t.Fatalf("result = %v, %v, panic = %v", result, err, recovered)
			}

			if source.created == nil || source.created.closes != 1 || source.closes != 0 {
				t.Fatalf("destination closes = %v, source closes = %d", source.created, source.closes)
			}
		})
	}
}
