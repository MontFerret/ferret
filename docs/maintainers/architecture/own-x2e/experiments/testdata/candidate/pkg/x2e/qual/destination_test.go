package qual

import (
	"context"
	"errors"
	"testing"

	r "github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/sdk"
	"github.com/MontFerret/ferret/v2/pkg/stdlib/collections"
	"github.com/MontFerret/ferret/v2/pkg/x2e/fixture"
)

type (
	store struct {
		*r.Array
		w       *fixture.World
		mode    string
		cancel  context.CancelFunc
		op      context.Context
		visible *fixture.Handle
		writes  int
	}
	staged struct {
		*r.Array
		sdk.Offer
		src     *store
		backing *fixture.Handle
		grant   sdk.Grant
	}
)

func (s *store) New(ctx context.Context) (r.List, error) {
	return sdk.Declare(ctx, sdk.Destination, func(op context.Context, o sdk.Offer) (r.List, error) {
		s.op = op
		if _, e := private(op, s.w.Open("scratch")); e != nil {
			return nil, e
		}
		if s.mode == "partial" {
			return nil, fixture.ErrBoom
		}
		h, g, e := sdk.AcquireGrant(op, sdk.Destination, s.w.Open("backing"))
		if e != nil {
			return nil, e
		}
		if s.mode == "initialize" {
			return nil, fixture.ErrBoom
		}
		if s.mode == "duplicate" {
			_, _, e = sdk.AcquireGrant(op, sdk.Destination, s.w.Open("another"))
			return nil, e
		}
		return &staged{r.NewArray(0), o, s, h, g}, nil
	})
}

func (s *store) At(c context.Context, i r.Int) (r.Value, error) {
	if s.mode == "read" && i == 0 {
		return nil, fixture.ErrBoom
	}
	return s.Array.At(c, i)
}
func (d *staged) Append(c context.Context, v r.Value) error {
	s := d.src
	if s.mode == "visible" {
		if e := d.grant.Publish(s.op); e != nil {
			return e
		}
		s.visible = d.backing
	}
	if e := d.Array.Append(c, v); e != nil {
		return e
	}
	s.writes++
	switch s.mode {
	case "panic":
		panic(fixture.ErrBoom)
	case "append", "visible":
		return fixture.ErrBoom
	case "cancel":
		s.cancel()
	}
	return nil
}

func TestConstruction(t *testing.T) {
	for _, mode := range []string{"success", "partial", "initialize", "duplicate", "read", "append", "visible", "cancel", "panic"} {
		t.Run(mode, func(t *testing.T) {
			c, cancel := context.WithCancel(t.Context())
			defer cancel()
			ctx, end := sdk.Standalone(c, 3)
			defer end()
			w := fixture.NewWorld()
			s := &store{Array: r.NewArrayWith(r.Int(1), r.Int(2)), mode: mode, w: w, cancel: cancel}
			func() {
				defer func() {
					p := recover()
					if mode == "panic" && p != fixture.ErrBoom || mode != "panic" && p != nil {
						t.Fatalf("panic %v", p)
					}
				}()
				v, e := collections.Reverse(ctx, s)
				switch mode {
				case "success":
					if e != nil {
						t.Fatal(e)
					}
					dst := v.(*staged)
					first, err := dst.At(ctx, 0)
					if first != r.Int(2) || err != nil || dst.backing.Use() != nil || s.writes != 2 {
						t.Fatal(first, err, w.Events())
					}
				case "duplicate":
					if !errors.Is(e, sdk.ErrInvalidGrant) {
						t.Fatal(e)
					}
				case "cancel":
					if !errors.Is(e, context.Canceled) {
						t.Fatal(e)
					}
				case "visible":
					if !errors.Is(e, fixture.ErrBoom) || s.visible == nil || s.visible.Use() != nil {
						t.Fatal(e)
					}
				default:
					if !errors.Is(e, fixture.ErrBoom) {
						t.Fatal(e)
					}
				}
			}()
			if s.op == nil {
				t.Fatal("skipped New")
			}
			starts := 2
			if mode == "partial" {
				starts = 1
			}
			if mode == "duplicate" {
				starts = 3
			}
			if _, e := sdk.Acquire(s.op, w.Open("stale")); !errors.Is(e, sdk.ErrExpiredAuthority) {
				t.Fatal(e)
			}
			live := 0
			if mode == "visible" || mode == "success" {
				live = 1
			}
			if w.Active() != live || w.Released("scratch") != 1 || w.Starts() != starts || w.Peak() != starts || len(w.Doubles()) != 0 {
				t.Fatal(w.Events())
			}
			if (mode == "append" || mode == "read" || mode == "panic" || mode == "visible") && s.writes != 1 {
				t.Fatal(s.writes)
			}
			t.Log("before root end", w.Events())
			if err := end(); err != nil || w.Active() != 0 || len(w.Doubles()) != 0 {
				t.Fatal(err, w.Events())
			}
		})
	}
}
