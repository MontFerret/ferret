package measure

import (
	"context"
	"testing"

	x "github.com/MontFerret/ferret/v2/pkg/internal/lifetime"
	r "github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/sdk"
	a "github.com/MontFerret/ferret/v2/pkg/xmeasure/astra"
	f "github.com/MontFerret/ferret/v2/pkg/xmeasure/fable"
)

var held context.Context

func keep(ctx context.Context) error { held = ctx; return nil }

func BenchmarkPrior(b *testing.B) {
	bg := context.Background()
	for _, what := range []string{"setupSeal", "handoffClose", "scope"} {
		for _, id := range []string{"Astra", "Fable", "X2d"} {
			b.Run(what+"_"+id, func(b *testing.B) {
				var ctx context.Context
				var close func() error
				switch id {
				case "Astra":
					ctx, close = a.Root(bg)
				case "Fable":
					ctx, close = f.Standalone(bg, f.WithLimit(256))
				case "X2d":
					ctx, close = sdk.Standalone(bg, 256)
				}
				defer close()
				label := what + "_" + id
				b.ReportAllocs()
				for b.Loop() {
					switch label {
					case "setupSeal_Astra":
						a.Empty(bg, keep)
					case "setupSeal_Fable":
						c, e := f.Begin(bg, f.WithLimit(256))
						keep(c)
						check(e.Abort())
					case "setupSeal_X2d":
						s := x.Begin(bg, x.Policy{Limit: 256})
						keep(s)
						check(s.End())
					case "handoffClose_Astra":
						r, e := a.Run(bg, 256, nil, keep)
						check(e)
						check(r.Close())
					case "handoffClose_Fable":
						c, e := f.Begin(bg, f.WithLimit(256))
						keep(c)
						r, err := e.Handoff()
						check(err)
						check(r.Close())
					case "handoffClose_X2d":
						s := x.Begin(bg, x.Policy{Limit: 256})
						keep(s)
						check(s.Handoff().Close())
					case "scope_Astra":
						check(a.WithScope(ctx, keep))
					case "scope_Fable":
						check(f.Scope(ctx, keep))
					case "scope_X2d":
						check(sdk.Scope(ctx, keep))
					}
				}
			})
		}
	}
}

type inert struct{ context.Context }

//go:noinline
func read(p interface {
	Get(context.Context, r.Value) (r.Value, error)
}, ctx context.Context) {
	_, _ = p.Get(ctx, nil)
}

func BenchmarkForward(b *testing.B) {
	bg := context.Background()
	m, env := machine("RETURN 1")
	defer m.Close()
	authority := x.Begin(bg, x.Policy{Limit: 256})
	defer authority.End()
	for _, item := range []struct {
		name string
		ctx  context.Context
	}{{"plain", bg}, {"inert", &inert{bg}}, {"authority", authority}} {
		for _, what := range []string{"Err", "Done", "dispatch128", "vm"} {
			b.Run(what+"_"+item.name, func(b *testing.B) {
				h := &host{}
				for b.Loop() {
					switch what {
					case "Err":
						_ = item.ctx.Err()
					case "Done":
						_ = item.ctx.Done()
					case "dispatch128":
						for range 128 {
							read(h, item.ctx)
						}
					case "vm":
						res, e := m.Run(item.ctx, env)
						check(e)
						check(res.Close())
					}
				}
			})
		}
	}
}
