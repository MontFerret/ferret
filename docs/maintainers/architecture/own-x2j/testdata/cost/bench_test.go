// Common public harness adapted from OWN.X2i's fixed and scanning fixtures.
package measure

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/compiler"
	"github.com/MontFerret/ferret/v2/pkg/engine"
	r "github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/source"
	"github.com/MontFerret/ferret/v2/pkg/stdlib"
	"github.com/MontFerret/ferret/v2/pkg/vm"
)

const fixed = "RETURN @groups + 1"
const total = "RETURN FOR g IN @groups LET n = collections::count(g.items) COLLECT AGGREGATE t = SUM(n) RETURN t"

type row struct {
	name, query  string
	groups, size int
}

var rows = []row{
	{"fixedRaw", fixed, 0, 0}, {"fixed", fixed, 0, 0}, {"native1000", total, 1000, 10},
	{"scan1", total, 1, 10000}, {"scan100", total, 100, 100}, {"scan1000", total, 1000, 10},
}

type stream struct {
	r.Value
	data []r.Value
}
type cursor struct {
	data []r.Value
	i    int
}
type observed struct{ Iterations, Next, Reads int }

var seen observed

func (s *stream) Iterate(context.Context) (r.Iterator, error) {
	if audit {
		seen.Iterations++
	}
	return &cursor{data: s.data}, nil
}
func (c *cursor) Next(context.Context) (r.Value, r.Value, error) {
	if audit {
		seen.Next++
	}
	if c.i == len(c.data) {
		return r.None, r.None, io.EOF
	}
	if audit {
		seen.Reads++
	}
	i := c.i
	c.i++
	return c.data[i], r.Int(i), nil
}

func input(x row) (r.Value, string) {
	h := sha256.New()
	fmt.Fprintf(h, "%s\n%s\n%d %d\n", x.name, x.query, x.groups, x.size)
	if x.groups == 0 {
		fmt.Fprintln(h, "groups=17")
		return r.Int(17), fmt.Sprintf("%x", h.Sum(nil))
	}
	groups := make([]r.Value, x.groups)
	for g := range groups {
		part := make([]r.Value, x.size)
		fmt.Fprintf(h, "group %d items:", g)
		for i := range part {
			n := g*x.size + i
			part[i] = r.Int(n)
			fmt.Fprintf(h, " %d", n)
		}
		fmt.Fprintln(h)
		obj := r.NewObjectOf(3)
		var items r.Value = &stream{Value: r.Int(g), data: part}
		if x.name == "native1000" {
			items = r.NewArrayOf(part)
		}
		obj.SetString("items", items)
		groups[g] = obj
	}
	return r.NewArrayOf(groups), fmt.Sprintf("%x", h.Sum(nil))
}

type job struct {
	ctx      context.Context
	inputSHA string
	m        *vm.VM
	env      *vm.Environment
	eng      *engine.Engine
	plan     *engine.Plan
	session  *engine.Session
}

func must(err error) {
	if err != nil {
		panic(err)
	}
}
func prepare(x row) *job {
	v, hash := input(x)
	ctx := context.Background()
	q := &job{ctx: ctx, inputSHA: hash}
	src := source.NewAnonymous(x.query)
	var err error
	if x.name == "fixedRaw" {
		c, e := compiler.New()
		must(e)
		p, e := c.Compile(ctx, src)
		must(e)
		q.m, err = vm.New(p)
		must(err)
		q.env, err = vm.NewEnvironment([]vm.EnvironmentOption{vm.WithNamespace(stdlib.New()), vm.WithParam("groups", v)})
		must(err)
	} else {
		q.eng, err = engine.New(engine.WithRuntimeParam("groups", v))
		must(err)
		q.plan, err = q.eng.Compile(ctx, src)
		must(err)
		q.session, err = q.plan.NewSession(ctx)
		must(err)
	}
	return q
}
func (q *job) close() {
	if q.m != nil {
		must(q.m.Close())
		return
	}
	must(q.session.Close())
	must(q.plan.Close())
	must(q.eng.Close())
}

func (q *job) run() []byte {
	if q.m != nil {
		out, e := q.m.Run(q.ctx, q.env)
		must(e)
		root := out.Root()
		var raw []byte
		if audit {
			if root != r.Int(18) {
				panic("wrong raw value")
			}
			raw = []byte(root.String())
		}
		must(out.Close())
		return raw
	}
	out, e := q.session.Run(q.ctx)
	must(e)
	content, e := out.Collect(q.ctx)
	var raw []byte
	if audit && content != nil {
		raw = bytes.Clone(content.Data)
	}
	closeErr := out.Close()
	must(e)
	must(closeErr)
	if content == nil || len(content.Data) == 0 {
		panic("empty output")
	}
	return raw
}

func TestJAudit(t *testing.T) {
	if !audit {
		t.Skip("instrumented binary only")
	}
	for _, x := range rows {
		t.Run(x.name, func(t *testing.T) {
			q := prepare(x)
			seen = observed{}
			got := q.run()
			q.close()
			expected := "18"
			var want observed
			if x.groups > 0 {
				expected = "[10000]"
				if x.name != "native1000" {
					want = observed{x.groups, x.groups + 10000, 10000}
				}
			}
			if string(got) != expected || seen != want {
				t.Fatalf("got %q %+v expected %q %+v", got, seen, expected, want)
			}
			t.Logf("MATCH %s input=%s output=%x bytes=%s iterations=%d next=%d reads=%d owned=0 release=0", x.name, q.inputSHA, sha256.Sum256(got), got, seen.Iterations, seen.Next, seen.Reads)
		})
	}
}

func BenchmarkJ(b *testing.B) {
	if audit {
		b.Fatal("refusing to time audit build")
	}
	for _, x := range rows {
		b.Run(x.name, func(b *testing.B) {
			q := prepare(x)
			defer q.close()
			q.run()
			b.ReportAllocs()
			for b.Loop() {
				q.run()
			}
		})
	}
}
