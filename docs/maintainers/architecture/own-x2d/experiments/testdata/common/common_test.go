package measure

import (
	"context"
	"fmt"
	"io"
	"strings"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/compiler"
	"github.com/MontFerret/ferret/v2/pkg/engine"
	r "github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/sdk"
	"github.com/MontFerret/ferret/v2/pkg/source"
	"github.com/MontFerret/ferret/v2/pkg/stdlib"
	"github.com/MontFerret/ferret/v2/pkg/stdlib/collections"
	"github.com/MontFerret/ferret/v2/pkg/vm"
)

type (
	host struct {
		r.Value
		n int
	}
	rows struct{ i int }
)

func (h *host) Iterate(context.Context) (r.Iterator, error)   { return &rows{h.n}, nil }
func (h *host) Get(context.Context, r.Value) (r.Value, error) { return r.Int(7), nil }
func (i *rows) Next(context.Context) (r.Value, r.Value, error) {
	if i.i == 0 {
		return r.None, r.None, io.EOF
	}
	i.i--
	return r.Int(i.i), r.Int(i.i), nil
}

func install(f r.FunctionDefs) {
	f.A1().Add("PROBEX", sdk.Bind1(func(_ context.Context, x r.Int) (r.Int, error) { return x, nil }))
	f.Var().Add("VARGX", func(_ context.Context, a ...r.Value) (r.Value, error) { return a[0], nil })
}

func check(e error) {
	if e != nil {
		panic(e)
	}
}

func machine(q string, extra ...vm.EnvironmentOption) (*vm.VM, *vm.Environment) {
	c, e := compiler.New()
	check(e)
	p, e := c.Compile(context.Background(), source.NewAnonymous(q))
	check(e)
	m, e := vm.New(p)
	check(e)
	opts := []vm.EnvironmentOption{vm.WithNamespace(stdlib.New()), vm.WithFunctionsRegistrar(install), vm.WithParam("src", &host{r.Int(0), 128}), vm.WithParam("short", &host{r.Int(0), 8})}
	env, e := vm.NewEnvironment(append(opts, extra...))
	check(e)
	return m, env
}

func raw(b *testing.B, q string, extra ...vm.EnvironmentOption) {
	if strings.HasPrefix(q, "FOR ") {
		q = "RETURN (" + q + ")"
	}
	m, env := machine(q, extra...)
	defer m.Close()
	ctx := context.Background()
	// Warm once and verify a successful, nonempty answer before timing.
	res, e := m.Run(ctx, env)
	check(e)
	if res.Root() == nil || res.Root() == r.None {
		b.Fatal("missing answer")
	}
	check(res.Close())
	b.ReportAllocs()
	for b.Loop() {
		res, e := m.Run(ctx, env)
		check(e)
		check(res.Close())
	}
}

// Programs share the host traversal shapes from Fable and the short calls from Astra.
func BenchmarkVM(b *testing.B) {
	for _, item := range []struct{ name, q string }{
		{"constant", "RETURN 1"},
		{"fixed1", "RETURN PROBEX(1)"},
		{"fixed16", "FOR i IN 1..16 RETURN PROBEX(i)"},
		{"fixed128", "FOR i IN 1..128 RETURN PROBEX(i)"},
		{"variadic128", "FOR i IN 1..128 RETURN VARGX(i,1,2)"},
		{"get1", "RETURN @src.app"},
		{"get128", "FOR i IN 1..128 RETURN @src.app"},
		{"native", "FOR i IN 1..128 RETURN i"},
		{"lent", "FOR i IN @src RETURN i"},
		{"nested", "FOR a IN 1..16 FOR b IN @short RETURN b"},
		{"count", "RETURN COUNT(@src)"},
		{"length", "RETURN LENGTH([1,2,3])"},
		{"convert", "RETURN LENGTH(TO_ARRAY(@src))"},
		{"reverse", "RETURN REVERSE([1,2,3])"},
	} {
		b.Run(item.name, func(b *testing.B) { raw(b, item.q) })
	}
}

func BenchmarkEngine(b *testing.B) {
	ctx := context.Background()
	for _, reuse := range []bool{false, true} {
		for _, q := range []string{"RETURN 1", "RETURN LENGTH((FOR i IN 1..128 RETURN PROBEX(i)))"} {
			b.Run(fmt.Sprintf("reuse%t_n%d", reuse, len(q)), func(b *testing.B) {
				eng, e := engine.New(engine.WithFunctionsRegistrar(func(ns r.Namespace) { install(ns.Function()) }))
				check(e)
				defer eng.Close()
				p, e := eng.Compile(ctx, source.NewAnonymous(q))
				check(e)
				defer p.Close()
				var s *engine.Session
				if reuse {
					s, e = p.NewSession(ctx)
					check(e)
					defer s.Close()
				}
				b.ReportAllocs()
				for b.Loop() {
					if !reuse {
						s, e = p.NewSession(ctx)
						check(e)
					}
					o, e := s.Run(ctx)
					check(e)
					v, e := o.Collect(ctx)
					check(e)
					if v == nil || len(v.Data) == 0 {
						b.Fatal("empty")
					}
					check(o.Close())
					if !reuse {
						check(s.Close())
					}
				}
			})
		}
	}
}

func BenchmarkHelper(b *testing.B) {
	ctx := context.Background()
	h := &host{r.Int(1), 8}
	a := r.NewArrayWith(r.Int(1), r.Int(2))
	for _, id := range []string{"scan", "map", "reverse", "measured"} {
		b.Run(id, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				var e error
				switch id {
				case "scan":
					_, e = collections.Count(ctx, h)
				case "map":
					_, e = r.ToMap(ctx, h)
				case "reverse":
					_, e = collections.Reverse(ctx, a)
				case "measured":
					_, e = collections.Count(ctx, a)
				}
				check(e)
			}
		})
	}
}
