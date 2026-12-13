package qual

import (
	"context"
	"errors"
	"io"
	"testing"

	r "github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/sdk"
	"github.com/MontFerret/ferret/v2/pkg/stdlib/collections"
	"github.com/MontFerret/ferret/v2/pkg/x2e/fixture"
	"github.com/MontFerret/ferret/v2/pkg/x2e/harness"
)

type self struct {
	r.Value
	row, closed int
}

func (s *self) Iterate(context.Context) (r.Iterator, error) { return s, nil }
func (s *self) Close() error                                { s.closed++; return fixture.ErrBoom }
func (s *self) Next(context.Context) (r.Value, r.Value, error) {
	if s.closed != 0 {
		return nil, nil, fixture.ErrReleased
	}
	if s.row == 4 {
		return nil, nil, io.EOF
	}
	s.row++
	return r.Int(s.row), r.Int(s.row), nil
}

func TestSelf(t *testing.T) {
	ctx, end := sdk.Standalone(t.Context(), 1)
	w := fixture.NewWorld()
	if _, e := sdk.Acquire(ctx, w.Open("full")); e != nil {
		t.Fatal(e)
	}
	s := &self{Value: r.Int(1)}
	if e := r.ForEach(ctx, s, stop); e != nil || s.row != 1 {
		t.Fatal(e)
	}
	if n, e := collections.Count(ctx, s); e != nil || n != r.Int(3) {
		t.Fatal(e, n)
	}
	if e := end(); e != nil || s.closed != 0 {
		t.Fatal(e)
	}
	s.row = 0
	m, e := harness.Compile("RETURN (FOR x IN @s LIMIT 1 RETURN x)", map[string]r.Value{"s": s})
	if e != nil {
		t.Fatal(e)
	}
	res, e := m.Run(t.Context())
	if e != nil {
		t.Fatal(e)
	}
	if res.Close() != nil || m.VM.Close() != nil || s.closed != 0 || s.row < 1 || s.row > 2 {
		t.Fatal(s)
	}
	if _, _, e = s.Next(ctx); e != nil {
		t.Fatal(e)
	}
}

func TestBetweenReturnAndRead(t *testing.T) {
	ctx, end := sdk.Standalone(t.Context(), 2)
	w := fixture.NewWorld()
	s := &fixture.Table{W: w, Rows: 4, Lazy: true, Closer: true, Name: "lazy"}
	it, e := s.Iterate(ctx)
	if e != nil || w.Opens() != 0 {
		t.Fatal(e)
	}
	p, e := sdk.Acquire(ctx, w.Open("other"))
	if e != nil {
		t.Fatal(e)
	}
	e = r.ForEach(ctx, x2eSource(func(context.Context) (r.Iterator, error) { return it, nil }), stop)
	if e != nil || w.Active() != 1 || p.Use() != nil || w.Released("lazy") != 1 || !w.Before("open:other", "open:lazy") {
		t.Fatal(e, w.Events())
	}
	if end() != nil || w.Active() != 0 || w.Closes() != 2 {
		t.Fatal(w.Events())
	}
}

func TestPrivateReleaseFaults(t *testing.T) {
	ctx, end := sdk.Standalone(t.Context(), 3)
	w := fixture.NewWorld()
	e := sdk.Scope(ctx, func(op context.Context) error {
		for _, name := range []string{"ok", "panic", "fail"} {
			_, err := private(op, func(c context.Context) (*fixture.Handle, func() error, error) {
				h, release, err := w.Open(name)(c)
				return h, func() error {
					e := release()
					if name == "panic" {
						panic(fixture.ErrBoom)
					}
					if name == "fail" {
						return fixture.ErrCleanup
					}
					return e
				}, err
			})
			if err != nil {
				return err
			}
		}
		return fixture.ErrBoom
	})
	if !errors.Is(e, fixture.ErrBoom) || !errors.Is(e, fixture.ErrCleanup) || w.Active() != 0 || w.Closes() != 3 || len(w.Doubles()) != 0 || !w.Before("release:panic", "release:ok") {
		t.Fatal(e, w.Events())
	}
	t.Log(e, w.Events())
	if e = end(); e != nil || w.Closes() != 3 {
		t.Fatal(e, w.Events())
	}
}
