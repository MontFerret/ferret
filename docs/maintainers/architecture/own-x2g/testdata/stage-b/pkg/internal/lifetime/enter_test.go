package lifetime

import (
	"context"
	"slices"
	"testing"
)

// Storage that was never entered is inert, as it was before the split.
func TestUnenteredScope(t *testing.T) {
	var s Boundary
	if s.Entered() || s.Enter(context.Background(), nil, false) || s.Entered() {
		t.Fatal("entered without authority")
	}
	if e := s.Complete(); e != nil {
		t.Fatal(e)
	}
	if s.End() != nil || s.End() != nil {
		t.Fatal("end")
	}
	if e := s.Complete(); e != ErrExpired {
		t.Fatal(e)
	}
}

// Enter makes embedded storage a scope. Its parent is the structurally
// enclosing scope when one is given, whatever the context carries, and the
// scope found in the context otherwise.
func TestEnterNestsUnderEnclosing(t *testing.T) {
	for name, structural := range map[string]bool{"enclosing": true, "context": false} {
		r := Begin(context.Background(), Policy{Limit: 2})
		var outer, inner Boundary
		if !outer.Enter(r, nil, false) || !outer.Entered() {
			t.Fatal(name, "outer")
		}
		entered := structural && inner.Enter(r, &outer, false) || !structural && inner.Enter(&outer, nil, false)
		if !entered || inner.up != &outer || inner.r != r || outer.up != nil || outer.r != r {
			t.Fatal(name, "inner")
		}
		var order []string
		for _, v := range []struct {
			ctx  context.Context
			name string
		}{{&outer, "outer"}, {&inner, "inner"}} {
			if _, _, e := Acquire(v.ctx, Private, func(context.Context) (int, func() error, error) {
				return 1, func() error { order = append(order, v.name); return nil }, nil
			}); e != nil {
				t.Fatal(name, e)
			}
		}
		// The enclosing scope drains the nested one first.
		if e := outer.End(); e != nil || !slices.Equal(order, []string{"inner", "outer"}) {
			t.Fatal(name, e, order)
		}
		if e := inner.End(); e != nil || len(order) != 2 || inner.live() {
			t.Fatal(name, e, order)
		}
		if p, e := r.Detach(); e != nil || p.Limit != 2 || p.Count() != 0 {
			t.Fatal(name, p, e)
		}
	}
}

// Only storage entered as a destination accepts destination work.
func TestEnterKeepsDestinationRule(t *testing.T) {
	r := Begin(context.Background(), Policy{Limit: 2})
	var plain, build Boundary
	if !plain.Enter(r, nil, false) || !build.Enter(r, nil, true) {
		t.Fatal("enter")
	}
	w := new(physical)
	_, _, refused := Acquire(&plain, Destination, w.open)
	if _, opened := Open(r, false); opened == nil {
		t.Fatal("open")
	} else {
		ctx := context.Context(opened)
		_, _, want := Acquire(ctx, Destination, w.open)
		if refused == nil || refused != want {
			t.Fatal("entered and opened scopes disagree", refused, want)
		}
	}
	w.want(t, 0, 0)
	if _, _, e := Acquire(&build, Destination, w.open); e != nil {
		t.Fatal(e)
	}
	w.want(t, 1, 0)
	if plain.End() != nil || build.End() != nil || r.End() != nil {
		t.Fatal("end")
	}
	w.want(t, 1, 1)
}
