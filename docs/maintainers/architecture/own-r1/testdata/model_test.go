// Isolated Go mechanism experiments. These callbacks are not Ferret APIs.
package experiment

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
)

type entry struct {
	retired atomic.Bool
	release func() error
}

func (e *entry) close() error {
	if e.retired.Swap(true) {
		return nil
	}
	return e.release()
}

type account struct {
	entries    []*entry
	diagnostic error
}

func (a *account) drain() error {
	entries := a.entries
	a.entries = nil
	err := a.diagnostic
	a.diagnostic = nil
	for i := len(entries) - 1; i >= 0; i-- {
		if e := entries[i].close(); e != nil {
			err = errors.Join(err, e)
		}
	}
	return err
}

type reply struct {
	value int
	grant *entry
}
type key struct{}

// Keep dispatch indirect so the compiler cannot remove calls with a known target.
type scalar func(context.Context, int) int
type callback func(context.Context, int) reply

var scalarCall scalar = func(ctx context.Context, i int) int { return i + ctx.Value(key{}).(int) }
var resourceCall callback = func(ctx context.Context, i int) reply {
	result := reply{value: i + ctx.Value(key{}).(int)}
	if i < 0 {
		result.grant = &entry{release: func() error { return nil }}
	}
	return result
}
var last int

func BenchmarkDispatch(b *testing.B) {
	ctx := context.WithValue(context.Background(), key{}, 1)
	for _, n := range []int{1, 64, 512} {
		b.Run(fmt.Sprintf("scalar/%d", n), func(b *testing.B) {
			for b.Loop() {
				v := 0
				for i := range n {
					v += scalarCall(ctx, i)
				}
				last = v
			}
		})
		b.Run(fmt.Sprintf("optional-grant/%d", n), func(b *testing.B) {
			for b.Loop() {
				var owner account
				v := 0
				for i := range n {
					r := resourceCall(ctx, i)
					v += r.value
					if r.grant != nil {
						owner.entries = append(owner.entries, r.grant)
					}
				}
				last = v
				if err := owner.drain(); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func TestConditionalReply(t *testing.T) {
	ctx := context.WithValue(t.Context(), key{}, 7)
	for _, input := range []int{1, -1, 2} {
		reply := resourceCall(ctx, input)
		if reply.value != 7+input || (reply.grant != nil) != (input < 0) {
			t.Fatal(input, reply)
		}
		if reply.grant != nil {
			if err := reply.grant.close(); err != nil || !reply.grant.retired.Load() {
				t.Fatal("grant did not retire", err)
			}
		}
	}
}

func TestReentrantAndConcurrentDisposal(t *testing.T) {
	var attempts atomic.Int64
	entered := make(chan struct{})
	leave := make(chan struct{})
	var e *entry
	e = &entry{release: func() error {
		attempts.Add(1)
		close(entered)
		if err := e.close(); err != nil {
			return err
		}
		<-leave
		return errors.New("physical close failed")
	}}
	done := make(chan error, 1)
	go func() { done <- e.close() }()
	<-entered
	var workers sync.WaitGroup
	for range 8 {
		workers.Go(func() {
			if e.close() != nil {
				t.Error("repeated close must return nil in this model")
			}
		})
	}
	workers.Wait()
	close(leave)
	if <-done == nil || attempts.Load() != 1 {
		t.Fatal("lost first failure or repeated release")
	}
}

func TestDetachedAndRecovered(t *testing.T) {
	var trace []int
	cleanup := errors.New("release")
	makeEntry := func(i int, err error) *entry {
		return &entry{release: func() error { trace = append(trace, i); return err }}
	}
	// An operation with a successful value rolls back scratch before publishing.
	// An unrelated operation recovers later. Its own error must not consume this pending fault.
	private := makeEntry(0, cleanup)
	pending := private.close()
	recovered := errors.New("unrelated recovered fault")
	first := account{entries: []*entry{makeEntry(1, nil), makeEntry(2, nil)}, diagnostic: pending}
	second := account{entries: []*entry{makeEntry(3, nil)}}
	if err := second.drain(); err != nil {
		t.Fatal(err)
	}
	if err := first.drain(); !errors.Is(err, cleanup) || errors.Is(err, recovered) {
		t.Fatal(err)
	}
	if fmt.Sprint(trace) != "[0 3 2 1]" || first.entries != nil || second.entries != nil {
		t.Fatal(trace)
	}
}

func TestCancellationDuringOpen(t *testing.T) {
	ctx, cancel := context.WithCancelCause(context.Background())
	cause := errors.New("cancel acquisition")
	rollback := errors.New("rollback failed")
	opened := make(chan *entry)
	releaseFactory := make(chan struct{})
	finished := make(chan error)
	var attempts atomic.Int64
	go func() {
		handle := &entry{release: func() error { attempts.Add(1); return rollback }}
		opened <- handle
		<-releaseFactory
		if ctx.Err() != nil {
			finished <- errors.Join(ctx.Err(), context.Cause(ctx), handle.close())
			return
		}
		finished <- nil
	}()
	<-opened
	cancel(cause)
	close(releaseFactory)
	err := <-finished
	if !errors.Is(err, context.Canceled) || !errors.Is(err, cause) || !errors.Is(err, rollback) || attempts.Load() != 1 {
		t.Fatal(err, attempts.Load())
	}
}

// Reuse a mutable call view over two sequential callbacks. Neither concurrency
// nor an unsafe pointer is needed for a retained reference to spend a later call's authority.
type callView struct {
	active   bool
	accepted []int
}

func (view *callView) offer(id int) bool {
	if !view.active {
		return false
	}
	view.accepted = append(view.accepted, id)
	return true
}
func (view *callView) invoke(callback func(*callView)) {
	view.active = true
	defer func() { view.active = false }()
	callback(view)
}
func TestReusedAuthority(t *testing.T) {
	var reused callView
	var retained *callView
	reused.invoke(func(call *callView) { retained = call })
	if retained.offer(1) {
		t.Fatal("accepted after return")
	}
	reused.invoke(func(current *callView) {
		if !current.offer(2) || !retained.offer(3) {
			t.Fatal("expected the stale view to spend the next call's authority")
		}
	})
	if fmt.Sprint(reused.accepted) != "[2 3]" {
		t.Fatal(reused.accepted)
	}
	var separate callView
	separate.invoke(func(current *callView) {
		if !current.offer(4) || retained.offer(5) {
			t.Fatal("independent call identity control failed")
		}
	})
}
