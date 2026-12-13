package measure

import (
	"context"
	"fmt"
	"testing"

	x "github.com/MontFerret/ferret/v2/pkg/internal/lifetime"
	r "github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/sdk"
	"github.com/MontFerret/ferret/v2/pkg/vm"
)

type observed struct {
	r.Value
	calls int
}

func (h *observed) Get(context.Context, r.Value) (r.Value, error) { h.calls++; return r.Int(1), nil }
func TestCounters(t *testing.T) {
	for _, op := range []string{"fixed", "var", "get", "open"} {
		for _, n := range []int{1, 16, 128} {
			h := &observed{r.Int(0), 0}
			expr := map[string]string{"fixed": "FIXEDX(i)", "var": "VARX(i,1,2)", "get": "@observed.app", "open": "NEWX(i)"}[op]
			q := fmt.Sprintf("RETURN (FOR i IN 1..%d RETURN %s)", n, expr)
			m, env := machine(q, vm.WithParam("observed", h), vm.WithFunctionsRegistrar(func(f r.FunctionDefs) {
				f.A1().Add("FIXEDX", sdk.Bind1(func(_ context.Context, v r.Int) (r.Int, error) { h.calls++; return v, nil }))
				f.Var().Add("VARX", func(_ context.Context, a ...r.Value) (r.Value, error) { h.calls++; return a[0], nil })
				f.A1().Add("NEWX", func(ctx context.Context, v r.Value) (r.Value, error) {
					h.calls++
					return sdk.Acquire(ctx, func(context.Context) (r.Value, func() error, error) { return v, func() error { return nil }, nil })
				})
			}))
			x.Locks, x.Lookups, x.Claims = 0, 0, 0
			res, err := m.Run(context.Background(), env)
			check(err)
			check(res.Close())
			fmt.Println(op, h.calls, x.Lookups, x.Locks, x.Claims)
			if h.calls != n || x.Locks == 0 || op == "open" && (x.Lookups < n || x.Claims < n) {
				t.Fatal("invalid control")
			}
			check(m.Close())
		}
	}
}
