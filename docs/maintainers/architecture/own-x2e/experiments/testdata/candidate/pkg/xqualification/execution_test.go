package xqualification

import (
	"context"
	"errors"
	"fmt"
	"github.com/MontFerret/ferret/v2/pkg/compiler"
	r "github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/sdk"
	"github.com/MontFerret/ferret/v2/pkg/vm"
	"github.com/MontFerret/ferret/v2/pkg/x2e/fixture"
	"testing"
)

var injected = errors.New("injected")

func TestStructuralExit(t *testing.T) {
	for _, level := range []compiler.OptimizationLevel{compiler.None, compiler.Basic, compiler.Full} {
		for _, mode := range []string{"normal", "limit", "caught", "nested", "error", "cancel", "panic", "lazy"} {
			t.Run(fmt.Sprint(level, "/", mode), func(t *testing.T) {
				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()
				w := fixture.NewWorld()
				var stale context.Context
				src := &fixture.Table{W: w, Rows: 4, Name: "inner", Lazy: mode == "lazy", Closer: true, OnIterate: func(c context.Context) { stale = c }}
				outer := &fixture.Table{W: w, Rows: 2, Name: "outer", Closer: true}
				q := "RETURN (FOR x IN @src RETURN STEPX(x))"
				switch mode {
				case "limit", "lazy":
					q = "LET a = (FOR x IN @src LIMIT 1 RETURN STEPX(x)) RETURN CHECKX(a)"
				case "caught", "nested":
					q = "LET a = (FOR x IN @src LIMIT 1 RETURN STEPX(x))? RETURN CHECKX(a)"
					if mode == "nested" {
						q = "RETURN (FOR y IN @outer " + q + ")"
					}
				}
				calls, checks := 0, 0
				m, env := program(t, level, q, 3, vm.WithParam("src", src), vm.WithParam("outer", outer),
					vm.WithFunction("STEPX", func(_ context.Context, a ...r.Value) (r.Value, error) {
						calls++
						if w.Active() != 1 && mode != "nested" || mode == "nested" && w.Active() != 2 {
							t.Fatal(w.Events())
						}
						switch mode {
						case "caught", "nested", "error":
							return nil, injected
						case "cancel":
							cancel()
						case "panic":
							panic("boom")
						}
						return a[0], nil
					}), vm.WithFunction("CHECKX", func(c context.Context, a ...r.Value) (r.Value, error) {
						checks++
						if w.Released("inner") != checks || w.Released("outer") != 0 {
							t.Fatal(w.Events())
						}
						if mode == "nested" && w.Active() != 1 {
							t.Fatal(w.Events())
						}
						n, e := a[0].(r.List).Length(c)
						if (mode == "nested" || mode == "caught") && n != 0 {
							t.Fatal(n)
						}
						return n, e
					}))
				res, e := m.Run(ctx, env)
				expected := 1
				switch mode {
				case "error", "panic", "cancel":
					if e == nil || res != nil {
						t.Fatal("missing failure")
					}
					if mode == "cancel" {
						want(t, e, context.Canceled)
					}
				case "nested":
					ok(t, e)
					expected = 2
					if checks != 2 || w.Released("outer") != 1 || w.Peak() != 2 {
						t.Fatal(checks, w.Events())
					}
				case "normal":
					ok(t, e)
					expected = 4
				default:
					ok(t, e)
					if checks != 1 || mode == "caught" && res.Root() != r.ZeroInt || mode != "caught" && res.Root() != r.Int(1) {
						t.Fatal(checks, res.Root())
					}
				}
				if (mode == "limit" || mode == "lazy") && (src.Reads < 1 || src.Reads > 2) {
					t.Fatal("LIMIT reads", src.Reads)
				}
				if calls != expected || w.Active() != 0 || w.Opens() == 0 || len(w.Doubles()) != 0 {
					t.Fatal(calls, w.Events())
				}
				refused(t, stale, sdk.ErrExpiredAuthority)
				if res != nil {
					ok(t, res.Close())
				}
				ok(t, m.Close())
				if w.Closes() != w.Opens() {
					t.Fatal(w.Events())
				}
			})
		}
	}
}
