package vm

import (
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/encoding"
	encodingjson "github.com/MontFerret/ferret/v2/pkg/encoding/json"
	"github.com/MontFerret/ferret/v2/pkg/internal/encodingownership"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/vm/internal/data"
)

// BenchmarkObjectRowsJSON encodes the common query result shape, a list of
// small objects, with the adoption callback used to materialize results.
func BenchmarkObjectRowsJSON(b *testing.B) {
	cache := data.NewShapeCache(8, 0)
	rows := make([]runtime.Value, 1024)

	for i := range rows {
		object := cache.NewFastObject()
		object.SetStringCached("id", runtime.Int(i))
		object.SetStringCached("name", runtime.String("row"))
		rows[i] = object
	}

	value := runtime.NewArrayOf(rows)
	ctx := encodingownership.WithValueAdopter(b.Context(), func(runtime.Value, bool) {})

	b.ReportAllocs()

	for b.Loop() {
		if _, err := encoding.EncodeBytes(ctx, encodingjson.Default, value); err != nil {
			b.Fatal(err)
		}
	}
}
