package session

import (
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/encoding"
	"github.com/MontFerret/ferret/v2/pkg/internal/materialization"
	"github.com/MontFerret/ferret/v2/pkg/internal/ownership"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/sdk"
)

func BenchmarkIsolatedMaterialization(b *testing.B) {
	benchmarkMaterialization(b, func(b *testing.B, registry *encoding.Registry, media string, root runtime.Value) {
		for b.Loop() {
			r := detachValue(b, root)
			_, err := MaterializeDetached(b.Context(), registry, media, r)
			if err != nil {
				b.Fatal(err)
			}
			if err := r.Close(); err != nil {
				b.Fatal(err)
			}
		}
	})
}

func BenchmarkMaterializerAcquisition(b *testing.B) {
	for b.Loop() {
		r := detachValue(b, runtime.None)
		_, err := materialization.Materialize(b.Context(), r, func(ctx runtime.CallContext, _ runtime.Value) (*runtime.Acquisition, error) {
			return sdk.Acquire(ctx, func() (*runtime.Acquisition, error) { return runtime.NewAcquisition(func() error { return nil }), nil })
		})
		if err != nil {
			b.Fatal(err)
		}
		if err := r.Close(); err != nil {
			b.Fatal(err)
		}
	}
}

func detachValue(t testing.TB, v runtime.Value) *materialization.Result {
	owner, err := ownership.NewExecution(1)
	if err != nil {
		t.Fatal(err)
	}
	r, err := materialization.Detach(v, owner)
	if err != nil {
		t.Fatal(err)
	}
	return r
}
