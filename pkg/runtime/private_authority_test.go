package runtime_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/MontFerret/ferret/v2/pkg/internal/invocation"
	"github.com/MontFerret/ferret/v2/pkg/internal/ownership"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

type (
	// openOutcome carries a worker's open result back to the test.
	openOutcome struct {
		handle privateHandle
		err    error
	}

	derivation struct {
		derive func(context.Context) (context.Context, context.CancelFunc)
		name   string
	}

	presentationKey struct{}

	// wrappedCall is a third-party call context that forwards to an issued
	// one. It satisfies runtime.CallContext without holding the capability.
	wrappedCall struct {
		runtime.CallContext
	}
)

// derivations are the standard ways a callback turns its call context into an
// I/O context. None of them carries the issued capability.
var derivations = []derivation{
	{name: "WithValue", derive: func(ctx context.Context) (context.Context, context.CancelFunc) {
		return context.WithValue(ctx, presentationKey{}, "value"), func() {}
	}},
	{name: "WithCancel", derive: func(ctx context.Context) (context.Context, context.CancelFunc) {
		return context.WithCancel(ctx)
	}},
	{name: "WithTimeout", derive: func(ctx context.Context) (context.Context, context.CancelFunc) {
		return context.WithTimeout(ctx, time.Hour)
	}},
	{name: "WithDeadline", derive: func(ctx context.Context) (context.Context, context.CancelFunc) {
		return context.WithDeadline(ctx, time.Now().Add(time.Hour))
	}},
	{name: "WithoutCancel", derive: func(ctx context.Context) (context.Context, context.CancelFunc) {
		return context.WithoutCancel(ctx), func() {}
	}},
	{name: "nested", derive: func(ctx context.Context) (context.Context, context.CancelFunc) {
		inner, cancel := context.WithCancel(context.WithoutCancel(ctx))

		return context.WithValue(inner, presentationKey{}, "value"), cancel
	}},
	{name: "wrapper", derive: func(ctx context.Context) (context.Context, context.CancelFunc) {
		if call, ok := ctx.(runtime.CallContext); ok {
			return wrappedCall{call}, func() {}
		}

		return context.WithValue(ctx, presentationKey{}, "value"), func() {}
	}},
}

func newExecution(t *testing.T, capacity int) ownership.Owner {
	t.Helper()

	owner, err := ownership.NewExecution(capacity)
	if err != nil {
		t.Fatal(err)
	}

	return owner
}

func invoke(t *testing.T, parent context.Context, owner ownership.Owner, callback func(call runtime.CallContext)) {
	t.Helper()

	_, err := invocation.Invoke(parent, owner, func(call runtime.CallContext) (runtime.Value, error) {
		callback(call)

		return runtime.None, nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// expectCharged proves through a new invocation that owner has no free slot:
// a fresh operation is refused before its factory starts.
func expectCharged(t *testing.T, op privateOperation, owner ownership.Owner, when string) {
	t.Helper()

	probe := &gatedSource{}
	invoke(t, t.Context(), owner, func(call runtime.CallContext) {
		if _, err := op.open(call, call, probe); !errors.Is(err, runtime.ErrAcquisitionLimit) || probe.starts.Load() != 0 {
			t.Fatalf("%s: probe = %v, factory starts = %d, want the slot still charged", when, err, probe.starts.Load())
		}
	})
}

// Returning from the callback revokes the invocation. A private operation it
// opened can no longer publish into the execution, not even from a later
// invocation, but its owner still settles it locally with one release.
func TestPrivateOperationCannotPublishAfterInvocationReturn(t *testing.T) {
	for _, op := range privateOperations {
		t.Run(op.name, func(t *testing.T) {
			owner := newExecution(t, 1)
			src := &gatedSource{}
			var handle privateHandle
			invoke(t, t.Context(), owner, func(call runtime.CallContext) {
				var err error
				if handle, err = op.open(call, call, src); err != nil {
					t.Fatal(err)
				}
			})

			if err := handle.Publish(); !errors.Is(err, runtime.ErrOwnershipUnavailable) {
				t.Fatalf("publish after return = %v", err)
			}

			if src.releases.Load() != 0 {
				t.Fatalf("rejected publication released the resource %d times", src.releases.Load())
			}

			// The private acquisition keeps its charge and a later invocation
			// cannot revive the earlier capability.
			expectCharged(t, op, owner, "retained private acquisition")
			invoke(t, t.Context(), owner, func(runtime.CallContext) {
				if err := handle.Publish(); !errors.Is(err, runtime.ErrOwnershipUnavailable) {
					t.Fatalf("publish under a later invocation = %v", err)
				}
			})

			for range 2 {
				if err := handle.Close(); err != nil || src.releases.Load() != 1 {
					t.Fatalf("local cleanup = %v, releases = %d", err, src.releases.Load())
				}
			}

			if err := owner.Drain(); err != nil || src.releases.Load() != 1 {
				t.Fatalf("drain = %v, releases = %d", err, src.releases.Load())
			}
		})
	}
}

// An unjoined worker whose factory finishes after its invocation returned
// cannot commit or publish. Its fresh output is rolled back once and the
// reservation stays charged until that release has finished.
func TestFreshFactoryCompletingAfterRevocationIsRolledBack(t *testing.T) {
	for _, op := range privateOperations {
		t.Run(op.name, func(t *testing.T) {
			owner := newExecution(t, 1)
			src := newBlockedSource()
			done := make(chan openOutcome, 1)
			invoke(t, t.Context(), owner, func(call runtime.CallContext) {
				go func() {
					handle, err := op.open(call, call, src)
					done <- openOutcome{handle, err}
				}()

				<-src.entered
			})

			expectCharged(t, op, owner, "factory running after revocation")
			close(src.resume)

			select {
			case <-src.releasing:
			case result := <-done:
				t.Fatalf("revoked factory output was not rolled back: err = %v, releases = %d", result.err, src.releases.Load())
			}

			expectCharged(t, op, owner, "rollback in progress")
			close(src.release)

			result := <-done
			if !errors.Is(result.err, runtime.ErrOwnershipUnavailable) {
				t.Fatalf("late factory completion = %v", result.err)
			}

			if src.starts.Load() != 1 || src.releases.Load() != 1 {
				t.Fatalf("starts = %d, releases = %d", src.starts.Load(), src.releases.Load())
			}

			// The completed rollback returned the slot to a new operation.
			next := &gatedSource{}
			invoke(t, t.Context(), owner, func(call runtime.CallContext) {
				handle, err := op.open(call, call, next)
				if err != nil {
					t.Fatalf("open after rollback = %v", err)
				}

				if err := handle.Publish(); err != nil {
					t.Fatal(err)
				}
			})

			if err := owner.Drain(); err != nil || next.releases.Load() != 1 || src.releases.Load() != 1 {
				t.Fatalf("drain = %v, releases = %d and %d", err, next.releases.Load(), src.releases.Load())
			}
		})
	}
}

// The scope that authorizes admission decides cancellation. A visitor context
// that is not canceled, or that suppresses cancellation, cannot hide it.
func TestCanceledAuthorityRejectsBeforeTheFactoryRuns(t *testing.T) {
	cause := errors.New("authority canceled")
	for _, op := range privateOperations {
		for _, tc := range []struct {
			parent  func(*testing.T) (context.Context, func())
			visitor func(runtime.CallContext) context.Context
			want    error
			name    string
		}{
			{name: "canceled parent with a background visitor", want: context.Canceled, parent: canceledParent(cause), visitor: func(runtime.CallContext) context.Context { return context.Background() }},
			{name: "canceled parent with cancellation suppressed", want: context.Canceled, parent: canceledParent(cause), visitor: func(call runtime.CallContext) context.Context { return context.WithoutCancel(call) }},
			{name: "expired parent with a background visitor", want: context.DeadlineExceeded, parent: expiredParent(cause), visitor: func(runtime.CallContext) context.Context { return context.Background() }},
		} {
			t.Run(op.name+"/"+tc.name, func(t *testing.T) {
				owner := newExecution(t, 1)
				src := &gatedSource{}
				parent, cancel := tc.parent(t)
				invoke(t, parent, owner, func(call runtime.CallContext) {
					cancel()

					_, err := op.open(call, tc.visitor(call), src)
					if !errors.Is(err, tc.want) || !errors.Is(err, cause) {
						t.Fatalf("open = %v, want %v with its cause", err, tc.want)
					}
				})

				if src.starts.Load() != 0 || src.releases.Load() != 0 {
					t.Fatalf("factory starts = %d, releases = %d", src.starts.Load(), src.releases.Load())
				}

				if err := owner.Drain(); err != nil {
					t.Fatal(err)
				}
			})
		}
	}
}

// Cancellation that arrives while the factory runs is observed at commitment:
// the fresh output is rolled back once and the slot returns.
func TestAuthorityCanceledDuringFactoryRollsBack(t *testing.T) {
	cause := errors.New("authority canceled")
	for _, op := range privateOperations {
		t.Run(op.name, func(t *testing.T) {
			owner := newExecution(t, 1)
			src := &gatedSource{entered: make(chan struct{}, 1), resume: make(chan struct{})}
			parent, cancel := context.WithCancelCause(t.Context())
			defer cancel(nil)

			invoke(t, parent, owner, func(call runtime.CallContext) {
				done := make(chan openOutcome, 1)
				go func() {
					handle, err := op.open(call, context.Background(), src)
					done <- openOutcome{handle, err}
				}()

				<-src.entered
				cancel(cause)
				close(src.resume)

				result := <-done
				if !errors.Is(result.err, context.Canceled) || !errors.Is(result.err, cause) {
					t.Fatalf("commit after cancellation = %v", result.err)
				}
			})

			if src.starts.Load() != 1 || src.releases.Load() != 1 {
				t.Fatalf("starts = %d, releases = %d", src.starts.Load(), src.releases.Load())
			}

			next := &gatedSource{}
			invoke(t, t.Context(), owner, func(call runtime.CallContext) {
				handle, err := op.open(call, call, next)
				if err != nil {
					t.Fatalf("open after rollback = %v", err)
				}

				if err := handle.Close(); err != nil {
					t.Fatal(err)
				}
			})

			if err := owner.Drain(); err != nil || next.releases.Load() != 1 {
				t.Fatalf("drain = %v, releases = %d", err, next.releases.Load())
			}
		})
	}
}

// A canceled authority no longer publishes. The acquisition stays private and
// its owner releases it once.
func TestCanceledAuthorityCannotPublish(t *testing.T) {
	cause := errors.New("authority canceled")
	for _, op := range privateOperations {
		t.Run(op.name, func(t *testing.T) {
			owner := newExecution(t, 1)
			src := &gatedSource{}
			parent, cancel := context.WithCancelCause(t.Context())
			defer cancel(nil)

			invoke(t, parent, owner, func(call runtime.CallContext) {
				handle, err := op.open(call, context.Background(), src)
				if err != nil {
					t.Fatal(err)
				}

				cancel(cause)
				if err := handle.Publish(); !errors.Is(err, context.Canceled) || !errors.Is(err, cause) {
					t.Fatalf("publish after cancellation = %v", err)
				}

				if src.releases.Load() != 0 {
					t.Fatal("rejected publication released the resource")
				}

				if err := handle.Close(); err != nil || src.releases.Load() != 1 {
					t.Fatalf("local cleanup = %v, releases = %d", err, src.releases.Load())
				}
			})

			if err := owner.Drain(); err != nil || src.releases.Load() != 1 {
				t.Fatalf("drain = %v, releases = %d", err, src.releases.Load())
			}
		})
	}
}

// The producer's own context still stops a fresh operation before its factory,
// with that context's cause, while the authority stays usable.
func TestCanceledVisitorContextRejectsWithItsOwnCause(t *testing.T) {
	cause := errors.New("visitor canceled")
	for _, op := range privateOperations {
		t.Run(op.name, func(t *testing.T) {
			owner := newExecution(t, 1)
			src, next := &gatedSource{}, &gatedSource{}
			invoke(t, t.Context(), owner, func(call runtime.CallContext) {
				visitor, cancel := context.WithCancelCause(context.Background())
				cancel(cause)

				if _, err := op.open(call, visitor, src); !errors.Is(err, context.Canceled) || !errors.Is(err, cause) || src.starts.Load() != 0 {
					t.Fatalf("open = %v, factory starts = %d", err, src.starts.Load())
				}

				handle, err := op.open(call, context.Background(), next)
				if err != nil {
					t.Fatalf("authority unusable after a canceled visitor: %v", err)
				}

				if err := handle.Close(); err != nil {
					t.Fatal(err)
				}
			})

			if err := owner.Drain(); err != nil || next.releases.Load() != 1 {
				t.Fatalf("drain = %v, releases = %d", err, next.releases.Load())
			}
		})
	}
}

// Deriving a Go context from a call context loses the issued capability. A
// fresh operation under the derived context is refused instead of opening a
// standalone account beside the managed one, at capacity and after revocation.
func TestDerivedManagedContextCannotOpenStandalone(t *testing.T) {
	for _, op := range privateOperations {
		for _, d := range derivations {
			t.Run(op.name+"/"+d.name, func(t *testing.T) {
				owner := newExecution(t, 1)
				releases := 0
				held := runtime.NewAcquisition(func() error { releases++; return nil })
				atCapacity, withCapacity, explicit, afterReturn := &gatedSource{}, &gatedSource{}, &gatedSource{}, &gatedSource{}
				var retained context.Context
				invoke(t, t.Context(), owner, func(call runtime.CallContext) {
					derived, cancel := d.derive(call)
					defer cancel()

					retained = derived
					if err := call.Adopt(held); err != nil {
						t.Fatal(err)
					}

					if _, err := op.open(derived, derived, atCapacity); !errors.Is(err, runtime.ErrOwnershipUnavailable) {
						t.Fatalf("derived context at capacity = %v", err)
					}

					// The original capability with the derived I/O context
					// answers from the managed account.
					if _, err := op.open(call, derived, atCapacity); !errors.Is(err, runtime.ErrAcquisitionLimit) {
						t.Fatalf("original scope at capacity = %v", err)
					}
				})

				if atCapacity.starts.Load() != 0 {
					t.Fatalf("factory ran %d times at capacity", atCapacity.starts.Load())
				}

				if _, err := op.open(retained, retained, afterReturn); !errors.Is(err, runtime.ErrOwnershipUnavailable) || afterReturn.starts.Load() != 0 {
					t.Fatalf("derived context after revocation = %v, factory starts = %d", err, afterReturn.starts.Load())
				}

				if err := owner.Drain(); err != nil || releases != 1 {
					t.Fatalf("drain = %v, releases = %d", err, releases)
				}

				// With capacity the explicit form reserves against the
				// original account and hands the derived context to the producer.
				owner = newExecution(t, 1)
				invoke(t, t.Context(), owner, func(call runtime.CallContext) {
					derived, cancel := d.derive(call)
					defer cancel()

					// Free capacity does not restore the capability, whichever
					// context the producer would have received.
					for _, producer := range []context.Context{derived, call} {
						if _, err := op.open(derived, producer, withCapacity); !errors.Is(err, runtime.ErrOwnershipUnavailable) {
							t.Fatalf("derived scope with capacity = %v", err)
						}
					}

					handle, err := op.open(call, derived, explicit)
					if err != nil {
						t.Fatalf("original scope with a derived I/O context = %v", err)
					}

					if explicit.seen != derived {
						t.Fatal("producer lost the derived I/O context")
					}

					if _, err := op.open(call, derived, atCapacity); !errors.Is(err, runtime.ErrAcquisitionLimit) {
						t.Fatalf("second operation = %v, want the shared account full", err)
					}

					if err := handle.Publish(); err != nil {
						t.Fatal(err)
					}
				})

				rejected := atCapacity.starts.Load() + withCapacity.starts.Load()
				if err := owner.Drain(); err != nil || explicit.releases.Load() != 1 || rejected != 0 {
					t.Fatalf("drain = %v, releases = %d, rejected starts = %d", err, explicit.releases.Load(), rejected)
				}
			})
		}
	}
}

// The unscoped entry points take authority from their only context, so they
// refuse a derived managed context the same way.
func TestUnscopedOpenRejectsDerivedManagedContext(t *testing.T) {
	owner := newExecution(t, 1)
	releases := 0
	held := runtime.NewAcquisition(func() error { releases++; return nil })
	src := &gatedSource{}
	invoke(t, t.Context(), owner, func(call runtime.CallContext) {
		if err := call.Adopt(held); err != nil {
			t.Fatal(err)
		}

		derived := context.WithValue(call, presentationKey{}, "value")
		if _, err := runtime.OpenCursor(derived, src); !errors.Is(err, runtime.ErrOwnershipUnavailable) {
			t.Fatalf("OpenCursor = %v", err)
		}

		if _, err := runtime.OpenStream(derived, src, tick); !errors.Is(err, runtime.ErrOwnershipUnavailable) {
			t.Fatalf("OpenStream = %v", err)
		}

		if err := runtime.ForEach(derived, src, visitAll); !errors.Is(err, runtime.ErrOwnershipUnavailable) {
			t.Fatalf("ForEach = %v", err)
		}
	})

	if src.starts.Load() != 0 {
		t.Fatalf("factory ran %d times", src.starts.Load())
	}

	if err := owner.Drain(); err != nil || releases != 1 {
		t.Fatalf("drain = %v, releases = %d", err, releases)
	}
}

// Borrowed grants never reach admission: they work at a full budget, under a
// derived context and after the invocation returned, without a charge or a
// release obligation.
func TestBorrowedGrantsIgnoreAdmission(t *testing.T) {
	owner := newExecution(t, 1)
	releases := 0
	held := runtime.NewAcquisition(func() error { releases++; return nil })
	lentCursor := &countingCursor{values: ints(1)}
	lentStream := newCountingStream(runtime.Int(1))
	streams := &providerObservable{grant: func(context.Context, runtime.Subscription) (runtime.StreamGrant, error) {
		return runtime.BorrowedStream(lentStream), nil
	}}
	borrow := func(when string, ctx context.Context) {
		t.Helper()

		cursor, err := runtime.OpenCursor(ctx, borrowedSource(lentCursor))
		if err != nil {
			t.Fatalf("%s: borrowed cursor = %v", when, err)
		}

		if err := cursor.Publish(); err != nil {
			t.Fatalf("%s: publishing a loan = %v", when, err)
		}

		if err := cursor.Close(); err != nil {
			t.Fatalf("%s: ending the loan = %v", when, err)
		}

		stream, err := runtime.OpenStream(ctx, streams, tick)
		if err != nil {
			t.Fatalf("%s: borrowed stream = %v", when, err)
		}

		if err := stream.Close(); err != nil {
			t.Fatalf("%s: ending the stream loan = %v", when, err)
		}
	}

	var retained context.Context
	invoke(t, t.Context(), owner, func(call runtime.CallContext) {
		if err := call.Adopt(held); err != nil {
			t.Fatal(err)
		}

		retained = context.WithValue(call, presentationKey{}, "value")
		borrow("issued scope at capacity", call)
		borrow("derived context at capacity", retained)
	})

	borrow("after revocation", retained)
	if lentCursor.closes != 0 || lentStream.closes != 0 {
		t.Fatalf("loans released: cursor = %d, stream = %d", lentCursor.closes, lentStream.closes)
	}

	if err := owner.Drain(); err != nil || releases != 1 {
		t.Fatalf("drain = %v, releases = %d", err, releases)
	}
}

// A Go call with no Ferret owner is its own operation, and a direct call
// context declares that boundary explicitly even when it wraps a managed
// context: both hold the resource in an account of one that cannot publish and
// spends nothing from an enclosing budget.
func TestStandaloneOperationsOwnThemselves(t *testing.T) {
	for _, op := range privateOperations {
		t.Run(op.name, func(t *testing.T) {
			standalone := func(when string, ctx context.Context) {
				t.Helper()

				src := &gatedSource{}
				handle, err := op.open(ctx, ctx, src)
				if err != nil {
					t.Fatalf("%s: open = %v", when, err)
				}

				if err := handle.Publish(); !errors.Is(err, runtime.ErrOwnershipUnavailable) {
					t.Fatalf("%s: publish = %v", when, err)
				}

				for range 2 {
					if err := handle.Close(); err != nil || src.releases.Load() != 1 {
						t.Fatalf("%s: close = %v, releases = %d", when, err, src.releases.Load())
					}
				}
			}

			standalone("plain context", t.Context())
			standalone("derived plain context", context.WithValue(t.Context(), presentationKey{}, "value"))
			standalone("direct call context", runtime.NewDirectCallContext(t.Context()))

			owner := newExecution(t, 1)
			releases := 0
			held := runtime.NewAcquisition(func() error { releases++; return nil })
			invoke(t, t.Context(), owner, func(call runtime.CallContext) {
				if err := call.Adopt(held); err != nil {
					t.Fatal(err)
				}

				direct := runtime.NewDirectCallContext(call)
				standalone("direct boundary inside a full invocation", direct)
				standalone("context derived beneath the direct boundary", context.WithValue(direct, presentationKey{}, "value"))
			})

			if err := owner.Drain(); err != nil || releases != 1 {
				t.Fatalf("drain = %v, releases = %d", err, releases)
			}
		})
	}
}

func canceledParent(cause error) func(*testing.T) (context.Context, func()) {
	return func(t *testing.T) (context.Context, func()) {
		parent, cancel := context.WithCancelCause(t.Context())

		return parent, func() { cancel(cause) }
	}
}

func expiredParent(cause error) func(*testing.T) (context.Context, func()) {
	return func(t *testing.T) (context.Context, func()) {
		parent, cancel := context.WithDeadlineCause(t.Context(), time.Unix(0, 0), cause)
		t.Cleanup(cancel)

		return parent, func() {}
	}
}
