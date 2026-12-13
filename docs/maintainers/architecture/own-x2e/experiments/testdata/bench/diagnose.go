package measure

import (
	"context"
	"testing"

	r "github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/sdk"
	"github.com/MontFerret/ferret/v2/pkg/stdlib/collections"
)

type (
	embedded struct{ context.Context }
	explicit struct{ context.Context }
)

func (e *explicit) Err() error { return e.Context.Err() }

// Isolate Err forwarding and the cost of adding an empty guard. The two
// unmanaged wrappers are only controls for a native, acquisition-free New.
func BenchmarkDiagnostic(b *testing.B) {
	ctx, end := begin()
	defer func() { check(end()) }()
	native := r.NewArrayWith(r.Int(1), r.Int(2))
	plain := context.Background()
	for _, p := range []struct {
		name string
		c    context.Context
	}{
		{"root", ctx}, {"embedded", &embedded{plain}}, {"explicit", &explicit{plain}}, {"plain", plain},
	} {
		b.Run("reverse-"+p.name, func(b *testing.B) {
			for b.Loop() {
				_, e := collections.Reverse(p.c, native)
				check(e)
			}
		})
		b.Run("err-"+p.name, func(b *testing.B) {
			for b.Loop() {
				check(p.c.Err())
			}
		})
	}
	src := &host{r.Int(1), 8}
	scan := func(c context.Context) error { _, e := collections.Count(c, src); return e }
	b.Run("scan", func(b *testing.B) {
		for b.Loop() {
			check(scan(ctx))
		}
	})
	b.Run("scan-bracket", func(b *testing.B) {
		for b.Loop() {
			check(sdk.Scope(ctx, scan))
		}
	})
}
