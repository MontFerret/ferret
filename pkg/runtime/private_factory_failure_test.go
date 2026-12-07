package runtime_test

import (
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/MontFerret/ferret/v2/pkg/internal/ownership"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

// factoryOperation runs one consumer family's fresh path under an issued call
// context and, on success, publishes its output to the execution.
type factoryOperation struct {
	run  func(call runtime.CallContext, src *gatedSource) error
	name string
}

// factoryOperations are the consumers of the shared private acquisition path:
// cursors, streams and managed collection destinations.
var factoryOperations = func() []factoryOperation {
	ops := make([]factoryOperation, 0, len(privateOperations)+1)
	for _, op := range privateOperations {
		ops = append(ops, factoryOperation{name: op.name, run: func(call runtime.CallContext, src *gatedSource) error {
			handle, err := op.open(call, call, src)
			if err != nil {
				return err
			}

			return handle.Publish()
		}})
	}

	return append(ops, factoryOperation{name: "destination", run: func(call runtime.CallContext, src *gatedSource) error {
		_, err := runtime.BuildCollection(call, runtime.Factory[runtime.List](gatedDestination{source: src}), fill())

		return err
	}})
}()

// A factory that fails after its invocation returned reports its own failure
// and the revocation, refunds the slot without inventing a release, and leaves
// cleanup of any partial output to the factory.
func TestFailedFactoryAfterRevocationReportsBothCauses(t *testing.T) {
	for _, op := range factoryOperations {
		for _, partial := range []bool{false, true} {
			t.Run(op.name+"/"+outputCase(partial), func(t *testing.T) {
				factoryErr := errors.New("late factory failure")
				owner := newExecution(t, 1)
				src := &gatedSource{fail: factoryErr, partial: partial, entered: make(chan struct{}, 1), resume: make(chan struct{})}
				resume := sync.OnceFunc(func() { close(src.resume) })
				done := make(chan error, 1)
				joined := make(chan struct{})
				workerStarted := false

				// Release the factory and join the worker on every exit,
				// including a failed assertion.
				defer func() {
					resume()
					if !workerStarted {
						return
					}

					select {
					case <-joined:
					case <-time.After(10 * time.Second):
						t.Error("late factory worker did not finish")
					}
				}()

				invoke(t, t.Context(), owner, func(call runtime.CallContext) {
					workerStarted = true
					go func() {
						defer close(joined)
						done <- op.run(call, src)
					}()

					select {
					case <-src.entered:
					case err := <-done:
						t.Fatalf("worker returned before its factory started: %v", err)
					case <-time.After(10 * time.Second):
						t.Fatal("factory did not start")
					}
				})

				// Returning revoked the invocation; the running factory keeps
				// its slot until it completes.
				expectFactoryCharged(t, op, owner, "late factory still running")
				resume()

				var err error
				select {
				case err = <-done:
				case <-time.After(10 * time.Second):
					t.Fatal("late factory worker did not return")
				}

				if !errors.Is(err, factoryErr) || !errors.Is(err, runtime.ErrOwnershipUnavailable) {
					t.Fatalf("late factory failure = %v, want the factory error and ErrOwnershipUnavailable", err)
				}

				if joined, ok := err.(interface{ Unwrap() []error }); !ok || joined.Unwrap()[0] != factoryErr {
					t.Fatalf("late factory failure = %v, want the factory error first", err)
				}

				expectFactoryEffects(t, src, partial)

				// The refunded slot is usable by a new invocation.
				next := &gatedSource{}
				invoke(t, t.Context(), owner, func(call runtime.CallContext) {
					if err := op.run(call, next); err != nil {
						t.Fatalf("open after the late failure = %v", err)
					}
				})

				if err := owner.Drain(); err != nil || next.releases.Load() != 1 {
					t.Fatalf("drain = %v, releases = %d", err, next.releases.Load())
				}

				expectFactoryEffects(t, src, partial)
			})
		}
	}
}

// A factory that fails while its invocation is active reports only its own
// failure, and the refunded slot is available to the same invocation.
func TestFailedFactoryUnderActiveInvocationKeepsItsError(t *testing.T) {
	for _, op := range factoryOperations {
		for _, partial := range []bool{false, true} {
			t.Run(op.name+"/"+outputCase(partial), func(t *testing.T) {
				factoryErr := errors.New("factory failure")
				owner := newExecution(t, 1)
				src := &gatedSource{fail: factoryErr, partial: partial}
				next := &gatedSource{}

				invoke(t, t.Context(), owner, func(call runtime.CallContext) {
					err := op.run(call, src)
					if !errors.Is(err, factoryErr) || errors.Is(err, runtime.ErrOwnershipUnavailable) {
						t.Fatalf("factory failure = %v, want only the factory error", err)
					}

					expectFactoryEffects(t, src, partial)

					if err := op.run(call, next); err != nil {
						t.Fatalf("open after the failure = %v", err)
					}
				})

				if err := owner.Drain(); err != nil || next.releases.Load() != 1 {
					t.Fatalf("drain = %v, releases = %d", err, next.releases.Load())
				}

				expectFactoryEffects(t, src, partial)
			})
		}
	}
}

func outputCase(partial bool) string {
	if partial {
		return "partial output"
	}

	return "no output"
}

// expectFactoryEffects checks that the failed factory ran once and that only
// the factory itself released its partial output.
func expectFactoryEffects(t *testing.T, src *gatedSource, partial bool) {
	t.Helper()

	want := int32(0)
	if partial {
		want = 1
	}

	if src.starts.Load() != 1 || src.releases.Load() != want {
		t.Fatalf("factory starts = %d, releases = %d, want 1 and %d", src.starts.Load(), src.releases.Load(), want)
	}
}

// expectFactoryCharged proves through a new invocation that owner has no free
// slot: a fresh operation is refused before its factory starts.
func expectFactoryCharged(t *testing.T, op factoryOperation, owner ownership.Owner, when string) {
	t.Helper()

	probe := &gatedSource{}
	invoke(t, t.Context(), owner, func(call runtime.CallContext) {
		if err := op.run(call, probe); !errors.Is(err, runtime.ErrAcquisitionLimit) || probe.starts.Load() != 0 {
			t.Fatalf("%s: probe = %v, factory starts = %d, want the slot still charged", when, err, probe.starts.Load())
		}
	})
}
