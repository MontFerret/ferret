package measure

import (
	"context"
	"reflect"
	"testing"

	r "github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/stdlib/collections"
	"github.com/MontFerret/ferret/v2/pkg/vm/internal/data"
)

type (
	ordinary struct{ *r.Array }
	loan     struct {
		r.Value
		it rows
	}
)

func (h *ordinary) New(context.Context) (r.List, error)     { return &ordinary{r.NewArray(0)}, nil }
func (l *loan) Iterate(context.Context) (r.Iterator, error) { l.it.i = 8; return &l.it, nil }

var programs = []struct{ name, q string }{
	{"constant", "RETURN 1"}, {"fixed1", "RETURN PROBEX(1)"}, {"fixed128", "FOR i IN 1..128 RETURN PROBEX(i)"},
	{"get1", "RETURN @src.app"}, {"get128", "FOR i IN 1..128 RETURN @src.app"},
	{"native", "FOR i IN 1..8 RETURN i"}, {"nested", "FOR a IN 1..16 FOR b IN @short RETURN b"},
}

func BenchmarkRun(b *testing.B) {
	for _, p := range programs {
		b.Run(p.name, func(b *testing.B) { raw(b, p.q) })
	}
}

func ordinaryCases() map[string]r.Value {
	return map[string]r.Value{
		"scan": &host{r.Int(1), 8}, "borrowed": &loan{Value: r.Int(1)}, "measured": r.NewArrayWith(r.Int(1), r.Int(2), r.Int(3), r.Int(4), r.Int(5), r.Int(6), r.Int(7), r.Int(8)),
		"hostList": &ordinary{r.NewArrayWith(r.Int(1), r.Int(2))}, "nativeList": r.NewArrayWith(r.Int(1), r.Int(2)),
	}
}
func BenchmarkOp(b *testing.B) {
	cases := ordinaryCases()
	for _, name := range []string{"scan", "measured", "borrowed", "hostList", "nativeList"} {
		b.Run(name, func(b *testing.B) {
			v := cases[name]
			c, end := begin()
			defer func() { check(end()) }()
			b.ReportAllocs()
			if name == "hostList" || name == "nativeList" {
				for b.Loop() {
					_, e := collections.Reverse(c, v)
					check(e)
				}
			} else {
				for b.Loop() {
					_, e := collections.Count(c, v)
					check(e)
				}
			}
		})
	}
}
func TestOrdinary(t *testing.T) {
	c, end := begin()
	defer func() { check(end()) }()
	for name, v := range ordinaryCases() {
		switch name {
		case "hostList", "nativeList":
			result, e := collections.Reverse(c, v)
			check(e)
			a, e := result.(r.List).At(c, 0)
			check(e)
			check(result.(r.List).SetAt(c, 0, r.Int(42)))
			old, e := v.(r.List).At(c, 0)
			check(e)
			if a != r.Int(2) || old != r.Int(1) || reflect.TypeOf(v) != reflect.TypeOf(result) {
				t.Fatal(name, a, old)
			}
		default:
			n, e := collections.Count(c, v)
			check(e)
			if n != r.Int(8) {
				t.Fatal(name, n)
			}
		}
	}
	t.Log("data.Iterator bytes", reflect.TypeFor[data.Iterator]().Size())
}
