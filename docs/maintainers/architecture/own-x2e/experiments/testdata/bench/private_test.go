package measure

import (
	"context"
	"errors"
	"io"
	"testing"

	r "github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/stdlib/collections"
)

type (
	meter  struct{ opened, live, peak, attempts, reads, writes int }
	handle struct {
		m      *meter
		closed bool
	}
	cursorSource struct {
		r.Value
		m    *meter
		lazy bool
		n    int
	}
	cursor struct {
		src *cursorSource
		op  context.Context
		h   *handle
		i   int
	}
	forward struct{ *cursorSource }
	store   struct {
		*r.Array
		m    *meter
		fail bool
	}
	destination struct {
		*r.Array
		src     *store
		scratch scratch
	}
)

var fault = errors.New("population")

func (m *meter) open(context.Context) (*handle, func() error, error) {
	h := &handle{m: m}
	m.opened++
	m.live++
	m.peak = max(m.peak, m.live)
	return h, h.release, nil
}
func (h *handle) release() error {
	h.m.attempts++
	if h.closed {
		panic("duplicate physical release")
	}
	h.m.live--
	h.closed = true
	return nil
}
func (it *cursor) Next(ctx context.Context) (r.Value, r.Value, error) {
	if it.i == it.src.n {
		return r.None, r.None, io.EOF
	}
	if it.h == nil {
		h, e := lazy(ctx, it.op, it.src.m)
		if e != nil {
			return nil, nil, e
		}
		it.h = h
	}
	if it.h.closed {
		panic("early physical release")
	}
	it.i++
	it.src.m.reads++
	return r.NewInt(it.i), r.NewInt(it.i - 1), nil
}
func (s *cursorSource) makeCursor(op context.Context) (*cursor, error) {
	it := &cursor{src: s, op: op}
	if !s.lazy {
		h, e := openCursor(op, s.m)
		if e != nil {
			return nil, e
		}
		it.h = h
	}
	return it, nil
}
func (d *destination) Append(ctx context.Context, v r.Value) error {
	if err := d.Array.Append(ctx, v); err != nil {
		return err
	}
	d.src.m.writes++
	if d.src.m.writes == 2 {
		if d.src.fail {
			return fault
		}
		return finishScratch(d.scratch)
	}
	return nil
}
func (f *forward) Iterate(ctx context.Context) (r.Iterator, error) {
	it, e := f.cursorSource.Iterate(ctx)
	if e != nil {
		return nil, e
	}
	return delegate(ctx, it)
}

var scans = []struct {
	name          string
	n, stop       int
	lazy, forward bool
}{
	{"eager", 8, 2, false, false}, {"unopened", 0, 2, true, false}, {"lazy", 8, 2, true, false},
	{"reads8", 8, 8, true, false}, {"reads128", 128, 128, true, false}, {"forward", 8, 2, false, true},
}

func runScan(c context.Context, s r.Iterable, stop int) error {
	return r.ForEach(c, s, func(_ context.Context, v, _ r.Value) (r.Boolean, error) { return r.Boolean(int(v.(r.Int)) < stop), nil })
}
func BenchmarkPrivate(b *testing.B) {
	for _, p := range scans {
		b.Run(p.name, func(b *testing.B) {
			c, end := begin()
			defer func() { check(end()) }()
			m := new(meter)
			src := &cursorSource{r.Int(0), m, p.lazy, p.n}
			var s r.Iterable = src
			if p.forward {
				s = &forward{src}
			}
			b.ReportAllocs()
			for b.Loop() {
				check(runScan(c, s, p.stop))
			}
		})
	}
	for _, fail := range []bool{false, true} {
		name := "stage"
		if fail {
			name = "rollback"
		}
		b.Run(name, func(b *testing.B) {
			s := &store{r.NewArrayWith(r.Int(1), r.Int(2)), new(meter), fail}
			b.ReportAllocs()
			for b.Loop() {
				*s.m = meter{}
				c, end := begin()
				_, e := collections.Reverse(c, s)
				if e != nil && e != fault {
					b.Fatal(e)
				}
				check(end())
			}
		})
	}
}
func TestPhysical(t *testing.T) {
	for _, p := range scans {
		c, end := begin()
		m := new(meter)
		src := &cursorSource{r.Int(0), m, p.lazy, p.n}
		var s r.Iterable = src
		if p.forward {
			s = &forward{src}
		}
		check(runScan(c, s, p.stop))
		want := 1
		if p.n == 0 {
			want = 0
		}
		if m.opened != want || m.attempts != want || m.live != 0 || m.reads != min(p.n, p.stop) || m.peak != want {
			t.Fatal(p.name, *m)
		}
		check(end())
		if m.attempts != want {
			t.Fatal(*m)
		}
		t.Logf("%s %+v", p.name, *m)
	}
	for _, fail := range []bool{false, true} {
		s := &store{r.NewArrayWith(r.Int(1), r.Int(2)), new(meter), fail}
		c, end := begin()
		result, e := collections.Reverse(c, s)
		m := s.m
		t.Logf("stage fail=%t before disposal %+v", fail, *m)
		if fail {
			if !errors.Is(e, fault) || m.live != 0 || m.attempts != 2 {
				t.Fatal(e, *m)
			}
		} else {
			check(e)
			v, e := result.(r.List).At(c, 0)
			check(e)
			if v != r.Int(2) || m.live != 1 || m.attempts != 1 {
				t.Fatal(v, *m)
			}
		}
		check(end())
		if m.live != 0 || m.attempts != 2 || m.opened != 2 || m.writes != 2 || m.peak != 2 {
			t.Fatal(*m)
		}
	}
}
