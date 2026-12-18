package vm

import (
	"errors"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/internal/cleanup"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

// disposalCloser records the order of its single close attempt and then
// returns an error or panics. Queued on a VM it makes that VM's disposal fail.
type disposalCloser struct {
	err    error
	panic  any
	order  *[]int
	id     int
	closes int
}

func (c *disposalCloser) Close() error {
	c.closes++

	if c.order != nil {
		*c.order = append(*c.order, c.id)
	}

	if c.panic != nil {
		panic(c.panic)
	}

	return c.err
}

func captureCleanupFallback(t *testing.T) *[]error {
	t.Helper()

	var reported []error

	t.Cleanup(cleanup.SetFallback(func(err error) { reported = append(reported, err) }))

	return &reported
}

// Closing a pool disposes of every idle VM whatever an earlier disposal did.
// With the sequence panic, success, error, success all four are attempted
// once, the panic is kept as a structured cleanup error, the returned error
// follows it, and closing again attempts and returns nothing.
func TestPoolCloseAttemptsEveryIdleVMAfterAPanic(t *testing.T) {
	payload, sentinel := errors.New("disposal panicked"), errors.New("disposal failed")
	pool := NewPool(newPoolTestProgram(), 4)

	var order []int

	closers := []*disposalCloser{
		{id: 1, order: &order, panic: payload},
		{id: 2, order: &order},
		{id: 3, order: &order, err: sentinel},
		{id: 4, order: &order},
	}

	instances := make([]*VM, len(closers))

	for i := range closers {
		instance, err := pool.Acquire()
		if err != nil {
			t.Fatal(err)
		}

		instances[i] = instance
	}

	// Idle VMs are disposed of in the order they were returned.
	for i, instance := range instances {
		instance.state.deferred.AddCloser(closers[i])
		pool.Release(instance)
	}

	var err error

	if recovered := capturePanic(func() { err = pool.Close() }); recovered != nil {
		t.Fatalf("disposal panic escaped the pool: %v", recovered)
	}

	if len(order) != 4 || order[0] != 1 || order[1] != 2 || order[2] != 3 || order[3] != 4 {
		t.Fatalf("disposals = %v, want every idle VM once in order", order)
	}

	failures := flattenJoined(err)
	if len(failures) != 2 {
		t.Fatalf("close = %v, want the panic and the error", err)
	}

	var cleanupPanic *runtime.CleanupPanic
	if !errors.As(failures[0], &cleanupPanic) || cleanupPanic.Payload != payload || len(cleanupPanic.Stack) == 0 {
		t.Fatalf("first failure = %#v, want the structured panic with its payload and stack", failures[0])
	}

	if !errors.Is(failures[0], payload) || failures[1] != sentinel {
		t.Fatalf("failures = %v, want the panic payload then the sentinel", failures)
	}

	for _, instance := range instances {
		if !instance.closed {
			t.Fatal("an idle VM was left open")
		}
	}

	if pool.total != 0 || len(pool.idle) != 0 {
		t.Fatalf("pool kept capacity: total=%d idle=%d", pool.total, len(pool.idle))
	}

	if err := pool.Close(); err != nil {
		t.Fatalf("second close = %v, want nil", err)
	}

	for _, closer := range closers {
		if closer.closes != 1 {
			t.Fatalf("closer %d attempted %d times", closer.id, closer.closes)
		}
	}
}

// Release has no error result. A disposal failure goes to the VM's reporter
// once, as the structured error, and the capacity the VM held is free again
// whether the disposal returned an error or panicked.
func TestPoolReleaseReportsDisposalFailureAndFreesCapacity(t *testing.T) {
	payload, sentinel := errors.New("disposal panicked"), errors.New("disposal failed")

	for name, closer := range map[string]*disposalCloser{
		"error": {err: sentinel},
		"panic": {panic: payload},
	} {
		t.Run(name, func(t *testing.T) {
			fallback := captureCleanupFallback(t)

			var reported []error

			pool := NewPoolWithLimits(
				newPoolTestProgram(), 0, 1,
				WithCleanupErrorReporter(func(err error) { reported = append(reported, err) }),
			)

			instance, err := pool.Acquire()
			if err != nil {
				t.Fatal(err)
			}

			if _, err := pool.Acquire(); !errors.Is(err, ErrPoolExhausted) {
				t.Fatalf("second acquire = %v, want exhaustion while the VM is out", err)
			}

			instance.state.deferred.AddCloser(closer)

			if recovered := capturePanic(func() { pool.Release(instance) }); recovered != nil {
				t.Fatalf("disposal panic escaped Release: %v", recovered)
			}

			if len(reported) != 1 || len(*fallback) != 0 {
				t.Fatalf("reported %v, fallback %v; want one report to the configured reporter", reported, *fallback)
			}

			if closer.panic != nil {
				var cleanupPanic *runtime.CleanupPanic
				if !errors.As(reported[0], &cleanupPanic) || cleanupPanic.Payload != payload {
					t.Fatalf("reported %#v, want the structured panic", reported[0])
				}
			} else if leaves := flattenJoined(reported[0]); len(leaves) != 1 || leaves[0] != sentinel {
				t.Fatalf("reported %v, want the disposal error itself", reported[0])
			}

			if !instance.closed || pool.total != 0 {
				t.Fatalf("closed=%t total=%d, want the VM retired and its capacity free", instance.closed, pool.total)
			}

			// A duplicate release neither disposes nor reports again.
			pool.Release(instance)

			if closer.closes != 1 || len(reported) != 1 {
				t.Fatalf("closes=%d reports=%d after a duplicate release", closer.closes, len(reported))
			}

			next, err := pool.Acquire()
			if err != nil {
				t.Fatalf("acquire after a failed disposal = %v", err)
			}

			pool.Release(next)

			if len(reported) != 1 {
				t.Fatalf("a clean disposal was reported: %v", reported)
			}
		})
	}
}

// Without a reporter the disposal failure goes to the fallback, and a
// reporter that panics leaves Release intact and hands the original failure
// to the fallback.
func TestPoolReleaseDisposalFailureFallsBack(t *testing.T) {
	sentinel := errors.New("disposal failed")

	for name, options := range map[string][]Option{
		"no reporter":        nil,
		"panicking reporter": {WithCleanupErrorReporter(func(error) { panic("reporter panicked") })},
	} {
		t.Run(name, func(t *testing.T) {
			fallback := captureCleanupFallback(t)
			pool := NewPoolWithLimits(newPoolTestProgram(), 0, 1, options...)

			instance, err := pool.Acquire()
			if err != nil {
				t.Fatal(err)
			}

			instance.state.deferred.AddCloser(&disposalCloser{err: sentinel})

			if recovered := capturePanic(func() { pool.Release(instance) }); recovered != nil {
				t.Fatalf("Release panicked: %v", recovered)
			}

			if len(*fallback) != 1 || !isOnly((*fallback)[0], sentinel) {
				t.Fatalf("fallback received %v, want the disposal error once", *fallback)
			}

			if pool.total != 0 {
				t.Fatalf("total = %d, want the capacity free", pool.total)
			}
		})
	}
}

// A borrowed VM released after the pool closed is disposed of by Release, so
// its failure is reported there and the closed pool keeps returning nil.
func TestPoolReleaseAfterCloseReportsDisposalFailure(t *testing.T) {
	sentinel := errors.New("disposal failed")

	var reported []error

	pool := NewPool(newPoolTestProgram(), 1, WithCleanupErrorReporter(func(err error) { reported = append(reported, err) }))

	instance, err := pool.Acquire()
	if err != nil {
		t.Fatal(err)
	}

	if err := pool.Close(); err != nil {
		t.Fatal(err)
	}

	instance.state.deferred.AddCloser(&disposalCloser{err: sentinel})
	pool.Release(instance)

	if len(reported) != 1 || !isOnly(reported[0], sentinel) || !instance.closed {
		t.Fatalf("reported %v, closed %t", reported, instance.closed)
	}

	if err := pool.Close(); err != nil {
		t.Fatalf("repeated close = %v, want nil", err)
	}
}

// A VM option that panics while a pooled VM is built unwinds through Acquire.
// The capacity reserved for that VM is returned, so the pool is not left
// exhausted by a construction that never produced an instance.
func TestPoolAcquireReleasesCapacityWhenConstructionPanics(t *testing.T) {
	payload := errors.New("option panicked")
	fail := true

	pool := NewPoolWithLimits(newPoolTestProgram(), 1, 1, func(*config) error {
		if fail {
			panic(payload)
		}

		return nil
	})

	if recovered := capturePanic(func() { _, _ = pool.Acquire() }); recovered != payload {
		t.Fatalf("recovered %v, want the option's payload", recovered)
	}

	if pool.total != 0 || len(pool.inUse) != 0 {
		t.Fatalf("total=%d in-use=%d after a construction panic", pool.total, len(pool.inUse))
	}

	fail = false

	instance, err := pool.Acquire()
	if err != nil {
		t.Fatalf("acquire after a construction panic = %v", err)
	}

	pool.Release(instance)
}

// isOnly reports whether err carries want and nothing else.
func isOnly(err, want error) bool {
	leaves := flattenJoined(err)

	return len(leaves) == 1 && leaves[0] == want
}
