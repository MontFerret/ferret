package xqualification

import (
	"context"
	"errors"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/compiler"
	"github.com/MontFerret/ferret/v2/pkg/internal/lifetime"
	r "github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/sdk"
	"github.com/MontFerret/ferret/v2/pkg/vm"
)

type indirect struct {
	r.Value
	loan     *view
	denied   witness
	sawLimit bool
}

func (p *indirect) Get(ctx context.Context, key r.Value) (r.Value, error) {
	if key == r.String("loan") {
		return p.loan, nil
	}
	_, err := sdk.Acquire(ctx, p.denied.open)
	p.sawLimit = errors.Is(err, sdk.ErrResourceLimit)
	return r.None, err
}

func TestCX04CX05Getter(t *testing.T) {
	for _, level := range []compiler.OptimizationLevel{compiler.None, compiler.Basic, compiler.Full} {
		t.Run(level.String(), func(t *testing.T) {
			held := new(witness)
			app := &indirect{Value: r.Int(0), loan: &view{r.Int(1), new(witness)}}
			_, release, _ := app.loan.w.open(t.Context())
			m, env := program(t, level, "LET ignored = TRYGETX()? RETURN @obj.loan", 1, vm.WithParam("obj", app), vm.WithFunction("TRYGETX", func(ctx context.Context, _ ...r.Value) (r.Value, error) {
				if _, e := sdk.Acquire(ctx, held.open); e != nil {
					return nil, e
				}
				var v r.KeyReadable = app
				return v.Get(ctx, r.String("extra"))
			}))
			result, err := m.Run(t.Context(), env)
			ok(t, err)
			if !app.sawLimit || result.Root() != app.loan {
				t.Fatal("getter or catch bypassed")
			}
			app.denied.check(t, 0, 0)
			held.check(t, 1, 0)
			ok(t, result.Close())
			ok(t, m.Close())
			held.check(t, 1, 1)
			if !app.loan.use() {
				t.Fatal("application loan revoked")
			}
			ok(t, release())
		})
	}
}

func TestPhysicalPeak(t *testing.T) {
	for _, n := range []int{0, 1, 16, 128} {
		live, peak, opens := 0, 0, 0
		s := lifetime.Begin(context.Background(), lifetime.Policy{Limit: 128})
		for i := range 128 {
			if i >= n {
				continue
			}
			_, err := sdk.Acquire(s, func(context.Context) (int, func() error, error) {
				opens++
				live++
				peak = max(live, peak)
				closed := false
				return i, func() error {
					if closed {
						return errors.New("duplicate")
					}
					closed = true
					live--
					return nil
				}, nil
			})
			ok(t, err)
		}
		used, high, busy := s.Stats()
		if used != n || high != n || opens != n || peak != n || live != n || busy != 0 {
			t.Fatal("bad peak", used, high, opens, peak, live, busy)
		}
		ok(t, s.End())
		if live != 0 {
			t.Fatal("leak", live)
		}
		t.Logf("opens=%d peak=%d ledger_peak=%d remaining=%d", opens, peak, high, live)
	}
}
