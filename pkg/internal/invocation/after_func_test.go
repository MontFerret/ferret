package invocation_test

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"testing/synctest"

	"github.com/MontFerret/ferret/v2/pkg/internal/invocation"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

// A distinct Done channel makes Go use the parent's AfterFunc hook for
// cancellation propagation. The embedded context supplies the cause.
type hookParent struct {
	context.Context
	done          chan struct{}
	registrations atomic.Int32
	stops         atomic.Int32
}

func (p *hookParent) Done() <-chan struct{} { return p.done }

func (p *hookParent) AfterFunc(f func()) func() bool {
	p.registrations.Add(1)
	stop := context.AfterFunc(p.Context, f)

	return func() bool {
		if !stop() {
			return false
		}

		p.stops.Add(1)

		return true
	}
}

func TestCallContextAfterFunc(t *testing.T) {
	for _, mode := range []string{"direct", "isolated", "direct from isolated"} {
		t.Run(mode, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				base, cancel := context.WithCancelCause(t.Context())
				defer cancel(nil)
				parent := &hookParent{Context: base, done: make(chan struct{})}
				var ctx runtime.CallContext
				var child context.Context
				deriveChild := func(c runtime.CallContext) {
					ctx = c
					derived, end := context.WithCancel(c)
					child = derived
					t.Cleanup(end)
				}
				if mode == "direct" {
					deriveChild(runtime.NewDirectCallContext(parent))
				} else {
					_, err := invocation.Invoke(parent, execution(t, 1), func(issued runtime.CallContext) (runtime.Value, error) {
						ticket, err := invocation.Reserve(issued)
						check(t, err, nil)
						check(t, ticket.Cancel(), nil)
						handle := runtime.NewAcquisition(func() error { return nil })
						check(t, issued.Adopt(handle), nil)
						check(t, handle.Close(), runtime.ErrAcquisitionOwned)
						if mode == "direct from isolated" {
							direct := runtime.NewDirectCallContext(issued)
							check(t, direct.Adopt(nil), runtime.ErrOwnershipUnavailable)
							_, err := invocation.Reserve(direct)
							check(t, err, runtime.ErrOwnershipUnavailable)
							deriveChild(direct)
						} else {
							deriveChild(issued)
						}

						return runtime.None, nil
					})
					check(t, err, nil)
				}
				check(t, child.Err(), nil)
				check(t, ctx.Adopt(nil), runtime.ErrOwnershipUnavailable)
				_, err := invocation.Reserve(ctx)
				check(t, err, runtime.ErrOwnershipUnavailable)
				if mode != "isolated" && runtime.NewDirectCallContext(ctx) != ctx {
					t.Fatal("rewrapping a direct context replaced it")
				}

				early, stopEarly := context.WithCancel(ctx)
				stopEarly()
				check(t, early.Err(), context.Canceled)
				calls := 0
				stop := context.AfterFunc(ctx, func() { calls++ })
				if !stop() || stop() {
					t.Fatal("expected exactly one successful stop")
				}

				stopOnCancel := context.AfterFunc(ctx, func() { calls++ })
				defer stopOnCancel()
				if got := parent.registrations.Load(); got != 4 || parent.stops.Load() != 2 {
					t.Errorf("parent registrations = %d, stops = %d, want 4 and 2", got, parent.stops.Load())
				}

				cause := errors.New("parent stopped")
				cancel(cause)
				close(parent.done)
				synctest.Wait()
				check(t, context.Cause(child), cause)
				if calls != 1 {
					t.Fatalf("callbacks after cancellation = %d, want 1", calls)
				}
			})
		})
	}
}

func TestCallContextWithoutAfterFunc(t *testing.T) {
	parent, cancel := context.WithCancel(t.Context())
	defer cancel()
	_, err := invocation.Invoke(parent, execution(t, 1), func(issued runtime.CallContext) (runtime.Value, error) {
		for _, ctx := range []runtime.CallContext{
			issued, runtime.NewDirectCallContext(issued),
			runtime.NewDirectCallContext(parent), runtime.NewDirectCallContext(context.Background()),
		} {
			if _, ok := ctx.(interface{ AfterFunc(func()) func() bool }); ok {
				t.Fatal("wrapper advertised a hook absent from its parent")
			}
		}

		return runtime.None, nil
	})
	check(t, err, nil)
}
