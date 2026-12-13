package xqualification

import (
	"context"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/compiler"
	r "github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/sdk"
	"github.com/MontFerret/ferret/v2/pkg/vm"
)

func TestTailCustody(t *testing.T) {
	const query = `func leaf(a,b,borrowed) {
 CHECKX(a,b,borrowed)
 return b
 }
 func forward(borrowed) {
 let resource = OPENX()
 let discarded = OPENX()
 return leaf(resource,resource,borrowed)
 }
 return forward(@borrowed)`
	for _, level := range []compiler.OptimizationLevel{compiler.None, compiler.Basic, compiler.Full} {
		t.Run(level.String(), func(t *testing.T) {
			loan := &view{r.Int(3), new(witness)}
			_, release, _ := loan.w.open(t.Context())
			var opened []*view
			seen := false
			m, env := program(t, level, query, 2, vm.WithParam("borrowed", loan),
				vm.WithFunction("OPENX", func(ctx context.Context, _ ...r.Value) (r.Value, error) {
					w := new(witness)
					if _, err := sdk.Acquire(ctx, w.open); err != nil {
						return nil, err
					}
					v := &view{r.Int(7), w}
					opened = append(opened, v)
					return v, nil
				}), vm.WithFunction("CHECKX", func(ctx context.Context, args ...r.Value) (r.Value, error) {
					if len(opened) != 2 || len(args) != 3 || args[0] != opened[0] || args[1] != opened[0] || args[2] != loan || !opened[0].use() || !opened[1].use() || !loan.use() {
						t.Fatal("wrong live arguments")
					}
					seen = true
					return r.None, nil
				}))
			res, err := m.Run(t.Context(), env)
			ok(t, err)
			ok(t, m.Close())
			if !seen || res.Root() != opened[0] || !opened[0].use() || !opened[1].use() || !loan.use() {
				t.Fatal("invalid handoff")
			}
			ok(t, res.Close())
			ok(t, res.Close())
			for _, v := range opened {
				v.w.check(t, 1, 1)
			}
			loan.w.check(t, 1, 0)
			ok(t, release())
		})
	}
}
