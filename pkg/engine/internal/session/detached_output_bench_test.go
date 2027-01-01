package session

import (
	"context"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/encoding"
	encodingjson "github.com/MontFerret/ferret/v2/pkg/encoding/json"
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
			return sdk.AcquireManaged(ctx, func() (*runtime.Acquisition, error) { return runtime.NewAcquisition(func() error { return nil }), nil })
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

// BenchmarkDetachedCursorEncoding encodes a 256-row iterable through the
// explicit traversal: a borrowed grant versus a fresh cursor reserved against
// the result's account and settled at encoder exit.
func BenchmarkDetachedCursorEncoding(b *testing.B) {
	rows := make([]runtime.Value, 256)
	for i := range rows {
		rows[i] = runtime.NewInt(i)
	}
	registry := encoding.NewRegistry(encodingjson.Default)
	for _, mode := range []string{"borrowed", "fresh"} {
		b.Run(mode, func(b *testing.B) {
			source := &grantIterable{Value: runtime.String("rows")}
			if mode == "borrowed" {
				source.grant = func(context.Context) (runtime.CursorGrant, error) {
					return runtime.BorrowedCursor(runtime.NewArrayIterator(runtime.NewArrayWith(rows...))), nil
				}
			} else {
				source.grant = func(context.Context) (runtime.CursorGrant, error) {
					return runtime.FreshCursor(func(context.Context) (runtime.Iterator, error) {
						return &rowCursor{rows: rows}, nil
					}), nil
				}
			}
			b.ReportAllocs()
			for b.Loop() {
				r := detachValue(b, source)
				if _, err := MaterializeDetached(b.Context(), registry, encodingjson.ContentType, r); err != nil {
					b.Fatal(err)
				}
				if err := r.Close(); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
