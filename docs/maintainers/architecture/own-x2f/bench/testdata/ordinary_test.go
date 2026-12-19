package measure

import (
	"context"
	"testing"

	r "github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/stdlib/collections"
)

type (
	measured struct{ *host }
	ordinary struct{ *r.Array }
)

func (h measured) Length(context.Context) (r.Int, error) {
	if audit {
		observed.Lengths++
	}
	return r.Int(h.n), nil
}

func (h ordinary) New(context.Context) (r.List, error) {
	if audit {
		observed.News++
	}
	return &ordinary{r.NewArray(2)}, nil
}

func (h ordinary) At(ctx context.Context, i r.Int) (r.Value, error) {
	if audit {
		observed.Reads++
	}
	return h.Array.At(ctx, i)
}

func (h ordinary) Append(ctx context.Context, v r.Value) error {
	if audit {
		observed.Mutations++
	}
	return h.Array.Append(ctx, v)
}

func BenchmarkCount(b *testing.B) {
	h := &host{Value: r.Int(0), n: 8}
	for _, item := range []struct {
		name  string
		input r.Value
		want  counts
	}{
		{"scan8", h, counts{Iterations: 1, Nexts: 9, Reads: 8}},
		{"measured8", &measured{h}, counts{Lengths: 1}},
		{"borrow8", &host{Value: r.Int(0), n: 8, loan: &rows{}}, counts{Iterations: 1, Nexts: 9, Reads: 8}},
	} {
		b.Run(item.name, func(b *testing.B) {
			ctx, end := standalone()
			defer func() { check(end()) }()
			b.ReportAllocs()
			for b.Loop() {
				if audit {
					observed = counts{}
				}
				v, err := collections.Count(ctx, item.input)
				check(err)
				if audit {
					if v != r.Int(8) {
						b.Fatalf("bad count %v", v)
					}
					verify(b, item.want)
				}
			}
		})
	}
}

func BenchmarkReverse(b *testing.B) {
	a := r.NewArrayWith(r.Int(1), r.Int(2))
	for _, item := range []struct {
		name  string
		input r.List
		want  counts
	}{
		{"host2", &ordinary{a}, counts{News: 1, Reads: 2, Mutations: 2}},
		{"native2", a, counts{}},
	} {
		b.Run(item.name, func(b *testing.B) {
			ctx, end := standalone()
			defer func() { check(end()) }()
			b.ReportAllocs()
			for b.Loop() {
				if audit {
					observed = counts{}
				}
				v, err := collections.Reverse(ctx, item.input)
				check(err)
				if audit {
					verify(b, item.want)
					checkPair(b, ctx, v)
				}
			}
		})
	}
}

func checkPair(b *testing.B, ctx context.Context, v r.Value) {
	l := v.(r.List)
	n, err := l.Length(ctx)
	check(err)
	first, err := l.At(ctx, 0)
	check(err)
	second, err := l.At(ctx, 1)
	check(err)
	if n != 2 || first != r.Int(2) || second != r.Int(1) {
		b.Fatal("bad reversal")
	}
}
