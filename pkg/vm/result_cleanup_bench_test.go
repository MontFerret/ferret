package vm

import (
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

func BenchmarkDetachedResultCleanup(b *testing.B) {
	var result Result
	for b.Loop() {
		result.reset(runtime.None)
		TrackLegacy(&result, runtime.NewAcquisition(func() error { return nil }))
		if err := result.Close(); err != nil {
			b.Fatal(err)
		}
	}
}
