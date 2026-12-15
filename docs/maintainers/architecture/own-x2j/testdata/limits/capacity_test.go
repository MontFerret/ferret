package xqualification

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/compiler"
	r "github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/sdk"
	src "github.com/MontFerret/ferret/v2/pkg/source"
	"github.com/MontFerret/ferret/v2/pkg/vm"
)

// Used sequentially. A physical resource exists iff its bytes remain readable.
type jStock struct {
	entries                                  [][]byte
	requests, starts, peak, releases, faults int
	order                                    []int
}

func (s *jStock) live() int {
	n := 0
	for _, v := range s.entries {
		if string(v) == "live" {
			n++
		}
	}
	return n
}
func (s *jStock) take(ctx context.Context, fault error) error {
	s.requests++
	_, err := sdk.Acquire(ctx, func(context.Context) (int, func() error, error) {
		id := s.starts
		s.starts++
		s.entries = append(s.entries, []byte("live"))
		s.peak = max(s.peak, s.live())
		return id, func() error {
			s.order = append(s.order, id)
			s.releases++
			if s.entries[id] == nil {
				return errors.New("duplicate release")
			}
			s.entries[id] = nil
			if fault != nil {
				s.faults++
			}
			return fault
		}, nil
	})
	return err
}
func (s *jStock) record(t *testing.T, n int) {
	t.Helper()
	t.Logf("requests=%d starts=%d refused=%d peak=%d attempts=%d faults=%d live=%d", s.requests, s.starts, s.requests-s.starts, s.peak, s.releases, s.faults, s.live())
	if s.starts != n || s.peak != n || s.releases != n || s.live() != 0 {
		t.Fatal("accounting")
	}
	for i, id := range s.order {
		if id != n-1-i {
			t.Fatal("order", i, id)
		}
	}
}
func TestJDefault(t *testing.T) {
	c, err := compiler.New()
	ok(t, err)
	p, err := c.Compile(t.Context(), src.NewAnonymous("RETURN FILLJ()?"))
	ok(t, err)
	for _, limit := range []int{-1, 0} {
		_, err := vm.NewWith(p, vm.WithResourceLimit(limit))
		want(t, err, sdk.ErrResourceLimit)
		root, end := sdk.Standalone(t.Context(), limit)
		refused(t, root, sdk.ErrResourceLimit)
		ok(t, end())
		t.Logf("limit=%d VM constructor=%v standalone refused at first request before factory", limit, err)
	}
	m, err := vm.New(p)
	ok(t, err)
	defer func() { ok(t, m.Close()) }()
	for _, n := range []int{255, 256, 257} {
		t.Run(fmt.Sprint(n), func(t *testing.T) {
			var stock jStock
			var last error
			env, err := vm.NewEnvironment([]vm.EnvironmentOption{vm.WithFunction("FILLJ", func(ctx context.Context, _ ...r.Value) (r.Value, error) {
				for range n {
					last = stock.take(ctx, nil)
					if last != nil {
						return r.None, last
					}
				}
				return r.Int(stock.live()), nil
			})})
			ok(t, err)
			result, err := m.Run(t.Context(), env)
			ok(t, err)
			t.Logf("request=%d host=%v live at handoff=%d root=%v", n, last, stock.live(), result.Root())
			if n == 257 {
				want(t, last, sdk.ErrResourceLimit)
				if result.Root() != r.None {
					t.Error("expected protected NONE")
				}
			} else {
				ok(t, last)
				if result.Root() != r.Int(n) {
					t.Error(result.Root())
				}
			}
			if stock.live() != min(n, 256) || stock.requests != n {
				t.Error("lost physical custody")
			}
			ok(t, result.Close())
			stock.record(t, min(n, 256))
		})
	}
}

func TestJTwoResults(t *testing.T) {
	var stocks [2]jStock
	var runs, conversions [2]context.Context
	var next int
	m, env := program(t, compiler.Full, "RETURN KEEPJ()", 2, vm.WithFunction("KEEPJ", func(c context.Context, _ ...r.Value) (r.Value, error) {
		i := next
		next++
		runs[i] = c
		if i == 0 {
			return r.Int(0), stocks[0].take(c, nil)
		}
		refused(t, runs[0], sdk.ErrExpiredAuthority)
		return r.Int(1), nil
	}))
	var results [2]*vm.Result
	for i := range results {
		out, err := m.Run(t.Context(), env)
		ok(t, err)
		results[i] = out
	}
	ok(t, m.Close())
	t.Logf("after VM close A=%d B=%d", stocks[0].live(), stocks[1].live())
	fault := errors.New("B release")
	if stocks[0].live() != 1 || stocks[1].live() != 0 {
		t.Fatal("handoff")
	}
	for i, res := range results {
		s := &stocks[i]
		refused(t, runs[i], sdk.ErrExpiredAuthority)
		_, err := vm.MaterializeContext(t.Context(), res, func(ctx context.Context, v r.Value) (int, error) {
			conversions[i] = ctx
			if v != r.Int(i) {
				t.Fatal(v)
			}
			if i > 0 {
				refused(t, conversions[0], sdk.ErrExpiredAuthority)
			}
			want(t, res.Close(), sdk.ErrResourceBusy)
			for j := s.live(); j < 2; j++ {
				var e error
				if i == 1 && j == 1 {
					e = fault
				}
				ok(t, s.take(ctx, e))
			}
			e := s.take(ctx, nil)
			t.Logf("conversion %d refuses next=%v live A=%d B=%d", i, e, stocks[0].live(), stocks[1].live())
			return 9, e
		})
		want(t, err, sdk.ErrResourceLimit)
		if s.live() != 2 || s.releases != 0 {
			t.Fatal("released on failed conversion")
		}
	}
	for _, i := range []int{1, 0} {
		refused(t, conversions[i], sdk.ErrExpiredAuthority)
		err := results[i].Close()
		if i == 1 {
			want(t, err, fault)
		} else {
			ok(t, err)
		}
		ok(t, results[i].Close())
		t.Logf("close %d first=%v repeated=nil order=%v live A=%d B=%d", i, err, stocks[i].order, stocks[0].live(), stocks[1].live())
		stocks[i].record(t, 2)
		if i == 1 && stocks[0].live() != 2 {
			t.Fatal("coupled results")
		}
		refused(t, runs[i], sdk.ErrExpiredAuthority)
		refused(t, conversions[i], sdk.ErrExpiredAuthority)
	}
}

func TestJDependents(t *testing.T) {
	for _, shared := range []bool{true, false} {
		t.Run(fmt.Sprint("shared=", shared), func(t *testing.T) {
			var s jStock
			root, end := sdk.Standalone(t.Context(), 2)
			var reads []func() string
			for i := range 8 {
				if !shared || i == 0 {
					e := s.take(root, nil)
					if i == 2 {
						want(t, e, sdk.ErrResourceLimit)
						break
					}
					ok(t, e)
				}
				idx := s.starts - 1
				reads = append(reads, func() string { return string(s.entries[idx]) })
			}
			for _, read := range reads {
				if read() != "live" {
					t.Fatal("early")
				}
			}
			ok(t, end())
			for _, read := range reads {
				if read() != "" {
					t.Fatal("late")
				}
			}
			t.Logf("dependents read before and invalidated after close=%d", len(reads))
			if shared {
				s.record(t, 1)
			} else {
				s.record(t, 2)
			}
		})
	}
}
