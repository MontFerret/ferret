package lab

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"testing/synctest"
)

// The control keeps the charge but disposes the parent before rollback.
// A blocked worker is deliberately outside the cooperative join contract.
func TestPendingDependent(t *testing.T) {
	for _, mode := range []string{"charge-only", "terminal", "handoff", "scope", "cancel"} {
		t.Run(mode, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				started, allow := make(chan struct{}), make(chan struct{})
				undoing, done := make(chan bool), make(chan struct{})
				worker, finished := make(chan error, 1), make(chan struct{})
				var expired context.Context
				var parentClosed atomic.Bool
				var result *Result
				var runErr error
				var book *ledger
				base, cancel := context.WithCancel(context.Background())
				defer cancel()
				go func() {
					defer close(finished)
					result, runErr = Run(base, 2, nil, func(ctx context.Context) error {
						parent := NewGrant(func() error { parentClosed.Store(true); return nil })
						if err := Transfer(ctx, parent); err != nil {
							return err
						}

						r, _ := find(ctx)
						book = r.root.book
						work := func(op context.Context) error {
							expired = op
							go func() {
								_, err := Acquire(op, func(context.Context) (int, func() error, error) {
									close(started)
									<-allow

									return 1, func() error {
										undoing <- parentClosed.Load()
										<-done

										return errCleanup
									}, nil
								})
								worker <- err
							}()
							<-started
							if err := Settle(ctx, parent); err != ErrBusy {
								t.Errorf("early settlement %v", err)
							}

							if mode == "charge-only" {
								// Negative control. Remove only the pending-work barrier.
								// The child's reservation stays charged while its parent drains.
								r.root.mu.Lock()
								release := claim(parent.d, book)
								r.root.mu.Unlock()
								if err := invoke(release); err != nil {
									t.Error(err)
								}

								r.root.mu.Lock()
								book.used--
								r.root.mu.Unlock()
							}

							if mode == "cancel" {
								cancel()

								return <-worker
							}

							return nil
						}
						if mode == "scope" {
							if err := WithScope(ctx, work); err != nil {
								return err
							}

							_, err := Acquire(ctx, fresh)

							return err
						}

						if err := work(ctx); err != nil {
							return err
						}

						if mode == "terminal" {
							return errWork
						}

						return nil
					})
				}()
				<-started
				synctest.Wait()
				wanted := ErrExpired
				if mode == "cancel" {
					wanted = context.Canceled
				}

				refused(t, expired, wanted)
				close(allow)
				invalid := <-undoing
				synctest.Wait()
				wantUsed := 2
				if mode == "charge-only" {
					wantUsed = 1
				}

				if invalid != (mode == "charge-only") || book.used != wantUsed || book.pending != 1 {
					t.Fatal(invalid, book)
				}

				select {
				case <-finished:
					t.Fatal("escaped before rollback")
				default:
				}

				close(done)
				<-finished
				if mode == "cancel" {
					expect(t, runErr, context.Canceled)
					expect(t, runErr, errCleanup)
				} else {
					err := <-worker
					expect(t, err, errCleanup)
					expect(t, err, ErrExpired)
					if mode == "terminal" {
						expect(t, runErr, errWork)
					} else {
						must(t, runErr)
						if result == nil || parentClosed.Load() != invalid {
							t.Fatal("bad handoff")
						}

						if mode == "scope" && result.book.used != 2 {
							t.Fatal("lost restored capacity")
						}

						must(t, result.Close())
					}
				}

				if !parentClosed.Load() || book.used != 0 || book.pending != 0 {
					t.Fatal("stranded")
				}
			})
		})
	}
}

func TestCrossRunIsolationAndWorkers(t *testing.T) {
	var old context.Context
	var bad atomic.Int32
	first, err := Run(t.Context(), 1, func(error) { bad.Add(1) }, func(ctx context.Context) error {
		old = ctx
		_, err := Acquire(ctx, func(context.Context) (int, func() error, error) {
			return 1, func() error { return errCleanup }, nil
		})

		return err
	})
	must(t, err)
	second, err := Run(t.Context(), 1, func(error) { bad.Add(1) }, func(ctx context.Context) error {
		refused(t, old, ErrExpired)
		if !errors.Is(first.Close(), errCleanup) {
			t.Fatal("misrouted")
		}

		_, err := Acquire(ctx, fresh)

		return err
	})
	must(t, err)
	must(t, second.Close())
	if bad.Load() != 0 {
		t.Fatal("duplicate delivery")
	}
}
