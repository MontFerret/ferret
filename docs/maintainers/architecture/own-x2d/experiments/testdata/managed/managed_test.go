package measure

import (
	"context"
	"fmt"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/internal/lifetime"
	r "github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/sdk"
	"github.com/MontFerret/ferret/v2/pkg/stdlib/collections"
	"github.com/MontFerret/ferret/v2/pkg/vm"
)

type external struct{ *r.Array }

func noop() error                                     { return nil }
func open(context.Context) (int, func() error, error) { return 1, noop, nil }

func (e *external) New(ctx context.Context) (r.List, error) {
	v, _, err := sdk.AcquireGrant(ctx, sdk.Destination, func(context.Context) (*external, func() error, error) {
		return &external{r.NewArray(0)}, noop, nil
	})
	return v, err
}

func BenchmarkManaged(b *testing.B) {
	for _, n := range []int{0, 1, 16, 128} {
		b.Run(fmt.Sprintf("opens%d", n), func(b *testing.B) {
			raw(b, "FOR i IN 1..128 RETURN MAYBEX(i)", vm.WithFunction("MAYBEX", func(ctx context.Context, v ...r.Value) (r.Value, error) {
				if int(v[0].(r.Int)) <= n {
					_, e := sdk.Acquire(ctx, open)
					return v[0], e
				}
				return v[0], nil
			}))
		})
	}
	ctx := context.Background()
	h := &host{r.Int(0), 8}
	a := r.NewArrayWith(r.Int(1), r.Int(2))
	x := &external{a}
	for _, name := range []string{"scan", "map", "reverse", "external", "measured", "empty", "first", "action", "adapter", "transfer", "refusal"} {
		if !scoped && name == "external" {
			continue
		}
		b.Run(name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				s := lifetime.Begin(ctx, lifetime.Policy{Limit: 256})
				var err error
				switch name {
				case "scan":
					_, err = collections.Count(s, h)
				case "map":
					_, err = r.ToMap(s, h)
				case "reverse":
					_, err = collections.Reverse(s, a)
				case "external":
					_, err = collections.Reverse(s, x)
				case "measured":
					_, err = collections.Count(s, a)
				case "first":
					_, err = sdk.Acquire(s, open)
				case "action":
					_, err = sdk.Acquire(s, func(context.Context) (resource, func() error, error) { return resource{}, noop, nil })
				case "adapter":
					_, err = sdk.Acquire(s, func(context.Context) (resource, func() error, error) { v := resource{}; return v, v.Close, nil })
				case "transfer":
					err = sdk.Transfer(s, sdk.NewGrant(noop))
				case "refusal":
					s.Policy.Limit = 0
					g := sdk.NewGrant(noop)
					if sdk.Transfer(s, g) != sdk.ErrResourceLimit {
						b.Fatal("accepted")
					}
					err = g.Release(ctx)
				}
				check(err)
				check(s.End())
			}
		})
	}
	for _, mode := range []string{"conversion", "conversionFirst", "resultTransfer"} {
		b.Run(mode, func(b *testing.B) {
			m, env := machine("RETURN 1")
			defer m.Close()
			b.ReportAllocs()
			for b.Loop() {
				res, e := m.Run(ctx, env)
				check(e)
				if mode == "resultTransfer" {
					check(vm.TransferToResult(ctx, res, sdk.NewGrant(noop)))
				} else {
					_, e = vm.MaterializeContext(ctx, res, func(ctx context.Context, _ r.Value) (int, error) {
						if mode == "conversionFirst" {
							return sdk.Acquire(ctx, open)
						}
						return 1, nil
					})
					check(e)
				}
				check(res.Close())
			}
		})
	}
}

type resource struct{}

func (resource) Close() error { return nil }
