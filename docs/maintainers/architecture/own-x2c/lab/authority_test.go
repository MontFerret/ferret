package lab

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

var (
	errWork    = errors.New("work")
	errCleanup = errors.New("cleanup")
)

func TestRetainedDuringNextCall(t *testing.T) {
	for _, mode := range []string{"A", "B", "C"} {
		t.Run(mode, func(t *testing.T) {
			var saved context.Context
			result, err := Run(t.Context(), 1, nil, func(run context.Context) error {
				invoke := func(fn func(context.Context) error) error {
					if mode == "C" {
						return WithScope(run, fn)
					}

					return fn(run)
				}
				must(t, invoke(func(a context.Context) error { saved = a; return nil }))

				return invoke(func(b context.Context) error {
					if mode == "C" {
						refused(t, saved, ErrExpired)
						_, err := Acquire(b, fresh)

						return err
					}

					_, err := Acquire(saved, fresh)
					must(t, err)
					refused(t, b, ErrFull)

					return nil
				})
			})
			must(t, err)
			refused(t, saved, ErrExpired)
			must(t, result.Close())
		})
	}
}

func TestPropagation(t *testing.T) {
	type marker struct{}
	cause := errors.New("original cause")
	parent, stop := context.WithCancelCause(context.WithValue(t.Context(), marker{}, 17))
	defer stop(nil)
	ctx, r := begin(parent, 4, nil, nil)
	derived, cancel := context.WithCancel(ctx)
	defer cancel()
	deadline := time.Now().Add(time.Hour)
	timed, done := context.WithDeadline(derived, deadline)
	defer done()
	shorter, end := context.WithTimeout(timed, time.Minute)
	defer end()
	child, fail := context.WithCancelCause(shorter)
	defer fail(nil)
	if d, ok := timed.Deadline(); !ok || !d.Equal(deadline) || ctx.Done() != parent.Done() || child.Value(marker{}) != 17 {
		t.Fatal("context forwarding")
	}

	_, err := Acquire(child, fresh)
	must(t, err)
	fired := make(chan struct{})
	context.AfterFunc(child, func() { close(fired) })
	fail(errWork)
	select {
	case <-fired:
	case <-time.After(time.Second):
		t.Fatal("AfterFunc")
	}

	refused(t, child, errWork)
	refused(t, child, context.Canceled)
	expired, clear := context.WithDeadline(ctx, time.Now().Add(-time.Hour))
	defer clear()
	refused(t, expired, context.DeadlineExceeded)
	lost, cancelLost := context.WithTimeout(ctx, 0)
	defer cancelLost()
	refused(t, lost, context.DeadlineExceeded)
	// A canceled intermediate, deliberately stripped, is unobservable.
	_, err = Acquire(context.WithoutCancel(child), fresh)
	must(t, err)
	must(t, WithScope(derived, func(op context.Context) error {
		cancel()
		refused(t, context.WithoutCancel(op), context.Canceled)

		return nil
	}))
	detached := context.WithoutCancel(ctx)
	stop(cause)
	if detached.Done() != nil || detached.Err() != nil || context.Cause(detached) != nil || detached.Value(marker{}) != 17 {
		t.Fatal("changed WithoutCancel")
	}

	refused(t, detached, cause)
	refused(t, context.WithValue(detached, marker{}, 18), context.Canceled)
	must(t, finish(ctx, r))
	refused(t, detached, ErrExpired)
	must(t, drain(r.root, &r.root.book.live))
	refused(t, context.Background(), ErrMissing)
	refused(t, nil, ErrMissing)
}

func TestCanonicalAndReentrant(t *testing.T) {
	closes := 0
	g := NewGrant(func() error { closes++; return nil })
	alias := g
	other := NewGrant(func() error { closes++; return nil })
	result, err := Run(t.Context(), 1, nil, func(ctx context.Context) error {
		expect(t, Transfer(ctx, Grant{}), ErrInvalid)
		must(t, Transfer(ctx, g))
		must(t, Transfer(ctx, alias))
		expect(t, Transfer(ctx, other), ErrFull)
		nested, err := Run(ctx, 1, nil, func(inner context.Context) error {
			expect(t, Transfer(inner, g), ErrForeign)
			expect(t, Settle(inner, g), ErrForeign)

			return Transfer(inner, other)
		})
		must(t, err)
		must(t, nested.Close())
		must(t, Settle(ctx, alias))
		expect(t, Settle(ctx, g), ErrSettled)
		expect(t, Transfer(ctx, g), ErrSettled)

		return WithScope(ctx, func(op context.Context) error {
			_, private, err := Private(op, fresh)
			must(t, err)
			expect(t, Transfer(ctx, private), ErrForeign)
			expect(t, Publish(ctx, private), ErrForeign)
			must(t, Publish(op, private))

			return Transfer(ctx, private)
		})
	})
	must(t, err)
	must(t, result.Close())
	if closes != 2 {
		t.Fatal(closes)
	}
}

func TestFailureRefundAndDiagnostics(t *testing.T) {
	var reports []error
	report := func(err error) { reports = append(reports, err) }
	panics(t, func() {
		_, _ = Run(t.Context(), 1, report, func(ctx context.Context) error {
			_, err := Acquire(ctx, func(context.Context) (*int, func() error, error) {
				return nil, func() error { return errCleanup }, errWork
			})
			expect(t, err, errWork)
			expect(t, err, errCleanup)
			_, err = Acquire(ctx, func(context.Context) (*int, func() error, error) {
				return nil, noCost, nil
			})
			expect(t, err, ErrInvalid)
			panics(t, func() {
				_, _ = Acquire(ctx, func(context.Context) (int, func() error, error) { panic(errWork) })
			})
			panics(t, func() {
				_ = WithScope(ctx, func(s context.Context) error {
					_, _, err := Private(s, func(context.Context) (int, func() error, error) {
						return 1, func() error { panic(errCleanup) }, nil
					})
					must(t, err)
					panic(errWork)
				})
			})
			_, err = Acquire(ctx, func(context.Context) (int, func() error, error) { return 1, func() error { return errCleanup }, nil })
			must(t, err)
			panic(errWork)
		})
	})
	if len(reports) != 2 {
		t.Fatal(reports)
	}

	for _, err := range reports {
		expect(t, err, errCleanup)
	}
}

func TestChurn(t *testing.T) {
	for _, peak := range []int{1, 8} {
		t.Run(fmt.Sprint(peak), func(t *testing.T) {
			out, err := Run(t.Context(), peak, nil, func(ctx context.Context) error {
				var slots []Grant
				for i := range 100000 {
					if i >= peak {
						must(t, Settle(ctx, slots[i%peak]))
					}

					g := NewGrant(noCost)
					must(t, Transfer(ctx, g))
					if i < peak {
						slots = append(slots, g)
					} else {
						slots[i%peak] = g
					}
				}

				return nil
			})
			must(t, err)
			b := out.book
			if b.used != peak || b.live.Len() != peak || b.peak != peak {
				t.Fatal(b)
			}

			must(t, out.Close())
			if b.used != 0 || b.live.Len() != 0 || b.pending != 0 {
				t.Fatal(b)
			}
		})
	}
}

func TestConcurrentTransfer(t *testing.T) {
	var releases atomic.Int32
	for range 100 {
		g := NewGrant(func() error { releases.Add(1); return nil })
		var wg sync.WaitGroup
		var wins atomic.Int32
		for range 2 {
			wg.Go(func() {
				out, err := Run(t.Context(), 1, nil, func(ctx context.Context) error { return Transfer(ctx, g) })
				if err == nil {
					wins.Add(1)
					if out.Close() != nil {
						t.Error("close")
					}
				} else if err != ErrForeign && err != ErrSettled {
					t.Error(err)
				}
			})
		}

		wg.Wait()
		if wins.Load() != 1 {
			t.Fatal("duplicate")
		}
	}

	if releases.Load() != 100 {
		t.Fatal(releases.Load())
	}
}

func expect(t *testing.T, err, want error) {
	t.Helper()
	if !errors.Is(err, want) {
		t.Fatalf("got %v want %v", err, want)
	}
}

func panics(t *testing.T, fn func()) {
	t.Helper()
	defer func() {
		if v := recover(); v != errWork {
			t.Fatalf("panic = %v", v)
		}
	}()
	fn()
}

func refused(t *testing.T, ctx context.Context, want error) {
	t.Helper()
	_, err := Acquire(ctx, func(context.Context) (int, func() error, error) {
		t.Fatal("factory entered")

		return 0, nil, nil
	})
	expect(t, err, want)
}
