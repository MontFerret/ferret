package measure

import (
	"context"
	l "github.com/MontFerret/ferret/v2/pkg/internal/lifetime"
	"github.com/MontFerret/ferret/v2/pkg/stdlib/collections"
	"reflect"
	"testing"
)

func reset() { l.Lookups, l.Locks, l.Children, l.Checks, l.Starts = 0, 0, 0, 0, 0 }
func TestCounters(t *testing.T) {
	c, end := begin()
	for k, v := range ordinaryCases() {
		reset()
		for range 128 {
			if k == "hostList" || k == "nativeList" {
				_, e := collections.Reverse(c, v)
				check(e)
			} else {
				_, e := collections.Count(c, v)
				check(e)
			}
		}
		t.Log(k, l.Starts, l.Lookups, l.Locks, l.Children, l.Checks)
		checks := 128
		if k == "measured" {
			checks = 0
		}
		if l.Lookups+l.Locks+l.Children+l.Starts != 0 || l.Checks != checks {
			t.Fatal(k)
		}
	}
	check(end())
	for _, p := range programs {
		q := p.q
		if q[:3] == "FOR" {
			q = "RETURN (" + q + ")"
		}
		m, env := machine(q)
		reset()
		r, e := m.Run(context.Background(), env)
		check(e)
		check(r.Close())
		t.Log(p.name, "roots lookups locks children checks", l.Starts, l.Lookups, l.Locks, l.Children, l.Checks)
		if l.Starts != 1 || l.Lookups != 0 || l.Children != 0 || l.Locks != 2 {
			t.Fatal(p.name)
		}
		if p.name == "nested" && l.Checks != 17 {
			t.Fatal("traversal count")
		}
		check(m.Close())
	}
	t.Log("boundary", reflect.TypeFor[l.Boundary]().Size(), "offer", reflect.TypeFor[l.Offer]().Size())
}
