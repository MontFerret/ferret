// Adapted from #1197 testdata/common. This file is identical across all arms.
package measure

import (
	"context"
	"io"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/compiler"
	"github.com/MontFerret/ferret/v2/pkg/engine"
	r "github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/sdk"
	"github.com/MontFerret/ferret/v2/pkg/source"
	"github.com/MontFerret/ferret/v2/pkg/stdlib"
	"github.com/MontFerret/ferret/v2/pkg/vm"
)

type (
	counts struct {
		Natives, Gets, Iterations, Nexts, Reads, Lengths, News, Mutations int
		Starts, Opens, Peak, Live, Releases                               int
	}
	host struct {
		r.Value
		n    int
		loan *rows
	}
	rows struct{ left int }
)

// Single-threaded physical observations, compiled out in timing builds.
var observed counts

func (h *host) Iterate(context.Context) (r.Iterator, error) {
	if audit {
		observed.Iterations++
	}
	if h.loan != nil {
		h.loan.left = h.n
		return h.loan, nil
	}
	return &rows{h.n}, nil
}

func (h *host) Get(context.Context, r.Value) (r.Value, error) {
	if audit {
		observed.Gets++
	}
	return r.Int(7), nil
}

func (i *rows) Next(context.Context) (r.Value, r.Value, error) {
	if audit {
		observed.Nexts++
	}
	if i.left == 0 {
		return r.None, r.None, io.EOF
	}
	if audit {
		observed.Reads++
	}
	i.left--
	return r.Int(i.left), r.Int(i.left), nil
}

func BenchmarkVM(b *testing.B) {
	for _, item := range []struct {
		name, q string
		want    counts
		answer  r.Int
		length  int
	}{
		{"constant", "RETURN 1", counts{}, 1, 0},
		{"fixed1", "RETURN PROBEX(1)", counts{Natives: 1}, 1, 0},
		{"fixed128", "RETURN (FOR i IN 1..128 RETURN PROBEX(i))", counts{Natives: 128}, 0, 128},
		{"get1", "RETURN @src.app", counts{Gets: 1}, 7, 0},
		{"get128", "RETURN (FOR i IN 1..128 RETURN @src.app)", counts{Gets: 128}, 0, 128},
		{"native8", "RETURN (FOR i IN 1..8 RETURN i)", counts{}, 0, 8},
		{"nested17", "RETURN (FOR a IN 1..16 FOR b IN @short RETURN b)", counts{Iterations: 16, Nexts: 144, Reads: 128}, 0, 128},
	} {
		b.Run(item.name, func(b *testing.B) {
			ctx := context.Background()
			c, err := compiler.New()
			check(err)
			p, err := c.Compile(ctx, source.NewAnonymous(item.q))
			check(err)
			m, err := vm.New(p)
			check(err)
			defer func() { check(m.Close()) }()
			env, err := vm.NewEnvironment([]vm.EnvironmentOption{vm.WithNamespace(stdlib.New()), vm.WithFunctionsRegistrar(install),
				vm.WithParam("src", &host{Value: r.Int(0), n: 128}), vm.WithParam("short", &host{Value: r.Int(0), n: 8})})
			check(err)
			// Keep compilation, initial resolver work and teardown outside the loop.
			warm, err := m.Run(ctx, env)
			check(err)
			check(warm.Close())
			b.ReportAllocs()
			for b.Loop() {
				if audit {
					observed = counts{}
				}
				res, err := m.Run(ctx, env)
				check(err)
				if audit {
					if item.length == 0 {
						if res.Root() != item.answer {
							b.Fatalf("wrong root %v", res.Root())
						}
					} else {
						l := res.Root().(r.List)
						n, err := l.Length(ctx)
						check(err)
						if int(n) != item.length {
							b.Fatalf("length %d", n)
						}
						for i := 0; i < item.length; i++ {
							v, err := l.At(ctx, r.Int(i))
							check(err)
							want := i + 1
							switch item.name {
							case "get128":
								want = 7
							case "nested17":
								want = 7 - i%8
							}
							if v != r.Int(want) {
								b.Fatalf("row %d got %v want %d", i, v, want)
							}
						}
					}
				}
				check(res.Close())
				if audit {
					verify(b, item.want)
				}
			}
		})
	}
}

func BenchmarkEngine(b *testing.B) {
	ctx := context.Background()
	for _, name := range []string{"reuse", "fresh"} {
		b.Run(name, func(b *testing.B) {
			eng, err := engine.New()
			check(err)
			defer func() { check(eng.Close()) }()
			plan, err := eng.Compile(ctx, source.NewAnonymous("RETURN 1"))
			check(err)
			defer func() { check(plan.Close()) }()
			var s *engine.Session
			if name == "reuse" {
				s, err = plan.NewSession(ctx)
				check(err)
				defer func() { check(s.Close()) }()
			}
			b.ReportAllocs()
			for b.Loop() {
				if name == "fresh" {
					s, err = plan.NewSession(ctx)
					check(err)
				}
				out, err := s.Run(ctx)
				check(err)
				data, err := out.Collect(ctx)
				check(err)
				if data == nil || string(data.Data) != "1" {
					b.Fatal("expected JSON 1")
				}
				check(out.Close())
				if name == "fresh" {
					check(s.Close())
				}
			}
		})
	}
}

func install(f r.FunctionDefs) {
	f.A1().Add("PROBEX", sdk.Bind1(func(_ context.Context, x r.Int) (r.Int, error) {
		if audit {
			observed.Natives++
		}
		return x, nil
	}))
}

func verify(b *testing.B, want counts) {
	if observed != want {
		b.Fatalf("got %+v want %+v", observed, want)
	}
	b.Logf("physical per operation %+v", observed)
}

func check(err error) {
	if err != nil {
		panic(err)
	}
}
