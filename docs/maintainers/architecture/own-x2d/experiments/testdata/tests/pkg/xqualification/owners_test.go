package xqualification

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"weak"

	"github.com/MontFerret/ferret/v2/pkg/internal/lifetime"
	"github.com/MontFerret/ferret/v2/pkg/sdk"
)

type witness struct{ opens, closes atomic.Int32 }

func (w *witness) close() error {
	if w.closes.Add(1) != 1 {
		return errors.New("duplicate close")
	}
	return nil
}
func (w *witness) open(context.Context) (*witness, func() error, error) {
	w.opens.Add(1)
	return w, w.close, nil
}
func (w *witness) check(t *testing.T, opens, closes int32) {
	t.Helper()
	if w.opens.Load() != opens || w.closes.Load() != closes {
		t.Fatalf("physical opens/closes %d/%d want %d/%d", w.opens.Load(), w.closes.Load(), opens, closes)
	}
}
func want(t *testing.T, got, expected error) {
	t.Helper()
	if !errors.Is(got, expected) {
		t.Fatalf("got %v want %v", got, expected)
	}
}
func ok(t *testing.T, e error) { t.Helper(); want(t, e, nil) }
func refused(t *testing.T, c context.Context, e error) {
	t.Helper()
	w := new(witness)
	_, err := sdk.Acquire(c, w.open)
	want(t, err, e)
	w.check(t, 0, 0)
}
func caught(t *testing.T, f func()) {
	t.Helper()
	defer func() {
		if recover() != "boom" {
			t.Fatal("lost panic")
		}
	}()
	f()
}

func TestCX03NestedCancellation(t *testing.T) {
	refused(t, context.Background(), sdk.ErrMissingAuthority)
	parent, cancel := context.WithCancelCause(context.WithValue(t.Context(), "x", 7))
	c, end := sdk.Standalone(parent, 2)
	middle, stop := context.WithCancel(c)
	var stale context.Context
	ok(t, sdk.Scope(middle, func(outer context.Context) error {
		return sdk.Scope(context.WithoutCancel(outer), func(inner context.Context) error {
			stale = inner
			stop()
			if inner.Err() != nil || inner.Value("x") != 7 || inner.Done() != nil {
				t.Fatal("Go context semantics")
			}
			refused(t, context.WithoutCancel(inner), context.Canceled)
			return nil
		})
	}))
	refused(t, stale, sdk.ErrExpiredAuthority)
	w := new(witness)
	_, err := sdk.Acquire(c, w.open)
	ok(t, err)
	cause := errors.New("cause")
	cancel(cause)
	want(t, context.Cause(c), cause)
	refused(t, context.WithoutCancel(c), context.Canceled)
	ok(t, end())
	w.check(t, 1, 1)
	refused(t, c, sdk.ErrExpiredAuthority)
}

func TestCX04AdmissionAndClaims(t *testing.T) {
	c, end := sdk.Standalone(t.Context(), 1)
	first, second := new(witness), new(witness)
	g := sdk.NewGrant(second.close)
	_, e := sdk.Acquire(c, func(ctx context.Context) (int, func() error, error) {
		refused(t, ctx, sdk.ErrResourceLimit)
		return 42, first.close, nil
	})
	ok(t, e)
	want(t, sdk.Transfer(c, g), sdk.ErrResourceLimit)
	ok(t, end())
	first.check(t, 0, 1)
	second.check(t, 0, 0)
	ok(t, g.Release(c))
	second.check(t, 0, 1)
	for range 100 {
		c1, d1 := sdk.Standalone(t.Context(), 1)
		c2, d2 := sdk.Standalone(t.Context(), 1)
		w := new(witness)
		offer := sdk.NewGrant(w.close)
		ready := make(chan struct{})
		done := make(chan error, 2)
		for _, target := range []context.Context{c1, c2} {
			go func() { <-ready; done <- sdk.Transfer(target, offer) }()
		}
		close(ready)
		a, b := <-done, <-done
		if a == nil && b != sdk.ErrInvalidGrant || b == nil && a != sdk.ErrInvalidGrant || a != nil && b != nil {
			t.Fatal(a, b)
		}
		ok(t, d1())
		ok(t, d2())
		w.check(t, 0, 1)
	}
}

func TestCX10PendingSettlement(t *testing.T) {
	for _, terminal := range []string{"handoff", "dispose"} {
		for _, mode := range []string{"factory-rollback", "release", "scope"} {
			t.Run(terminal+"/"+mode, func(t *testing.T) {
				synctest.Test(t, func(t *testing.T) {
					bg := context.Background()
					root := lifetime.Begin(bg, lifetime.Policy{Limit: 2})
					parent, child := new(witness), new(witness)
					_, err := sdk.Acquire(root, parent.open)
					ok(t, err)
					start, unblock, returned := make(chan struct{}), make(chan struct{}), make(chan struct{})
					rollback, finish := make(chan struct{}), make(chan struct{})
					work := make(chan error, 1)
					release := func() error {
						if parent.closes.Load() != 0 {
							t.Error("parent invalid before dependent cleanup")
						}
						close(rollback)
						<-finish
						if parent.closes.Load() != 0 {
							t.Error("parent invalid during dependent cleanup")
						}
						return child.close()
					}
					go func() {
						switch mode {
						case "release":
							_, g, err := sdk.AcquireGrant(root, sdk.Published, func(context.Context) (int, func() error, error) { return 1, release, nil })
							if err != nil {
								t.Error(err)
							}
							close(start)
							work <- g.Release(root)
						case "scope":
							work <- sdk.Scope(root, func(ctx context.Context) error {
								_, _, e := sdk.AcquireGrant(ctx, sdk.Private, func(context.Context) (int, func() error, error) { return 2, release, nil })
								close(start)
								return e
							})
						default:
							_, e := sdk.Acquire(root, func(context.Context) (int, func() error, error) {
								close(start)
								<-unblock
								return 1, release, nil
							})
							work <- e
						}
					}()
					<-start
					synctest.Wait()
					if mode == "release" || mode == "scope" {
						refused(t, root, sdk.ErrResourceLimit)
					}
					go func() {
						if terminal == "dispose" {
							if e := root.End(); e != nil {
								t.Error(e)
							}
						} else {
							out := root.Handoff()
							if parent.closes.Load() != 0 {
								t.Error("premature result disposal")
							}
							if e := out.Close(); e != nil {
								t.Error(e)
							}
						}
						close(returned)
					}()
					synctest.Wait()
					refused(t, root, sdk.ErrExpiredAuthority)
					check := func() {
						select {
						case <-returned:
							t.Fatal("terminal escaped barrier")
						default:
						}
						parent.check(t, 1, 0)
						child.check(t, 0, 0)
					}
					check()
					close(unblock)
					<-rollback
					synctest.Wait()
					check()
					close(finish)
					<-returned
					e := <-work
					if mode == "release" || mode == "scope" {
						ok(t, e)
					} else {
						want(t, e, sdk.ErrExpiredAuthority)
					}
					parent.check(t, 1, 1)
					child.check(t, 0, 1)
				})
			})
		}
	}

}
func TestRollbackAndFaultOrder(t *testing.T) {
	c, end := sdk.Standalone(t.Context(), 4)
	var trace []int
	fault := errors.New("partial")
	rollbackErr := errors.New("rollback")
	_, e := sdk.Acquire(c, func(context.Context) (int, func() error, error) {
		return 0, func() error { trace = append(trace, 0); return rollbackErr }, fault
	})
	want(t, e, fault)
	want(t, e, rollbackErr)
	caught(t, func() {
		_, _ = sdk.Acquire(c, func(context.Context) (int, func() error, error) {
			defer func() { trace = append(trace, 1) }()
			panic("boom")
		})
	})
	for i := 2; i < 5; i++ {
		ok(t, sdk.Transfer(c, sdk.NewGrant(func() error {
			trace = append(trace, i)
			if i == 3 {
				panic("close")
			}
			if i == 4 {
				return fault
			}
			return nil
		})))
	}
	cleanup := end()
	want(t, cleanup, fault)
	if !strings.Contains(cleanup.Error(), "release panic: close") {
		t.Fatal(cleanup)
	}
	if fmt.Sprint(trace) != "[0 1 4 3 2]" {
		t.Fatal(trace)
	}
}

type payload [8 << 20]byte
type key struct{}

func live() int64 {
	runtime.GC()
	runtime.GC()
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	return int64(m.HeapAlloc)
}

//go:noinline
func retain(kind string) (any, weak.Pointer[payload]) {
	p := new(payload)
	p[0] = 9
	ref := weak.Make(p)
	ctx := context.Background()
	if kind == "parent" {
		ctx = context.WithValue(ctx, key{}, p)
	}
	s, end := sdk.Standalone(ctx, 2)
	var held any = s
	if kind == "scope" {
		_ = sdk.Scope(s, func(c context.Context) error { held = c; return nil })
	}
	g := sdk.NewGrant(func() error { runtime.KeepAlive(p); return nil })
	if e := sdk.Transfer(s, g); e != nil {
		panic(e)
	}
	if kind == "grant" {
		held = g
	}
	if kind == "positive" {
		return s, ref
	}
	if e := end(); e != nil {
		panic(e)
	}
	return held, ref
}

func TestCX11Retention(t *testing.T) {
	for _, id := range []string{"positive", "parent", "execution", "scope", "grant"} {
		start := live()
		held, ref := retain(id)
		bytes := live() - start
		alive := ref.Value() != nil
		runtime.KeepAlive(held)
		if alive != (id == "positive" || id == "parent") {
			t.Fatal(id, alive)
		}
		held = nil
		after := live() - start
		if ref.Value() != nil {
			t.Fatal("retained after drop")
		}
		t.Logf("%s held=%d dropped=%d live=%t", id, bytes, after, alive)
	}
}

func TestLiveChurn(t *testing.T) {
	for _, n := range []int{1, 8} {
		s := lifetime.Begin(context.Background(), lifetime.Policy{Limit: n})
		grants := make([]sdk.Grant, n)
		var closes int
		for i := 0; i < 1_000_000; i++ {
			if i >= n {
				if err := grants[i%n].Release(s); err != nil {
					t.Fatal(err)
				}
			}
			g := sdk.NewGrant(func() error { closes++; return nil })
			if e := sdk.Transfer(s, g); e != nil {
				t.Fatal(e)
			}
			grants[i%n] = g
		}
		used, peak, busy := s.Stats()
		if used != n || peak != n || busy != 0 || closes != 1_000_000-n {
			t.Fatal(used, peak, busy, closes)
		}
		ok(t, s.End())
		if closes != 1_000_000 {
			t.Fatal(closes)
		}
		t.Logf("live=%d peak=%d pending=%d releases=%d", used, peak, busy, closes)
	}
}
