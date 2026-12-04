package ownership_test

import (
	"sync/atomic"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/internal/ownership"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

func TestCapacityReservationAndConversion(t *testing.T) {
	for _, capacity := range []int{-1, 0} {
		_, err := ownership.NewExecution(capacity)
		check(t, err, ownership.ErrCapacity)
	}

	o := execution(t, 2)
	p := o.Permit()
	var attempts atomic.Int32
	fresh := func() *runtime.Acquisition {
		return runtime.NewAcquisition(func() error { attempts.Add(1); return nil })
	}
	accepted, rejected, fromFactory := fresh(), fresh(), fresh()
	check(t, p.Adopt(accepted), nil)
	r := reserve(t, p)
	expectFull(t, p)
	check(t, p.Adopt(rejected), ownership.ErrLimit)
	check(t, p.Adopt(accepted), nil)
	check(t, r.Commit(&panicAccessors{}), ownership.ErrUnavailable)
	check(t, r.Start(), nil)
	check(t, r.Start(), ownership.ErrUnavailable)
	check(t, r.Cancel(), ownership.ErrUnavailable)
	check(t, r.Commit(fromFactory), nil)
	check(t, r.Commit(&panicAccessors{}), ownership.ErrUnavailable)
	check(t, r.Cancel(), nil)
	expectFull(t, p)
	check(t, o.Settle(accepted), nil)
	unused := reserve(t, p)
	check(t, unused.Cancel(), nil)
	check(t, unused.Cancel(), nil)
	remaining := reserve(t, p)
	expectFull(t, p)
	check(t, remaining.Cancel(), nil)
	if got := attempts.Load(); got != 1 {
		t.Fatalf("physical attempts before producer rollback = %d", got)
	}

	check(t, rejected.Close(), nil)
	check(t, o.Drain(), nil)
	if got := attempts.Load(); got != 3 {
		t.Fatalf("physical attempts = %d", got)
	}
}

func TestRevokeFactoryAndHoldChargeThroughRollback(t *testing.T) {
	o := execution(t, 2)
	p := o.Permit()
	unused, worker := reserve(t, p), reserve(t, p)
	check(t, worker.Start(), nil)
	p.Revoke()
	check(t, unused.Start(), ownership.ErrUnavailable)
	check(t, unused.Cancel(), nil)
	check(t, worker.Commit(&panicAccessors{}), ownership.ErrUnavailable)
	check(t, worker.Cancel(), ownership.ErrUnavailable)

	result, err := o.Handoff()
	check(t, err, nil)
	open := result.Permit()
	control := reserve(t, open)
	expectFull(t, open)
	other := execution(t, 1)
	check(t, reserve(t, other.Permit()).Cancel(), nil)
	check(t, other.Drain(), nil)

	entered, unblock := make(chan struct{}), make(chan struct{})
	var attempts atomic.Int32
	fresh := runtime.NewAcquisition(func() error {
		attempts.Add(1)
		close(entered)
		<-unblock
		return nil
	})
	done := make(chan error, 1)
	go func() { done <- worker.Rollback(fresh) }()
	<-entered
	expectFull(t, open)
	check(t, worker.Rollback(fresh), ownership.ErrUnavailable)
	close(unblock)
	check(t, <-done, nil)
	check(t, reserve(t, open).Cancel(), nil)
	check(t, control.Cancel(), nil)
	check(t, result.Drain(), nil)
	check(t, fresh.Close(), nil)
	if attempts.Load() != 1 {
		t.Fatalf("factory rollback attempts = %d", attempts.Load())
	}
}

func TestReservedCommitRequiresFreshOutput(t *testing.T) {
	o, other := execution(t, 2), execution(t, 1)
	p := o.Permit()
	attempts := 0
	h := runtime.NewAcquisition(func() error { attempts++; return nil })
	check(t, p.Adopt(h), nil)

	for _, permit := range []ownership.Permit{p, other.Permit()} {
		r := reserve(t, permit)
		check(t, r.Start(), nil)
		check(t, r.Commit(h), ownership.ErrOwned)
		check(t, r.Rollback(h), ownership.ErrOwned)
		check(t, reserve(t, permit).Cancel(), nil)
	}

	if attempts != 0 {
		t.Fatalf("mistaken factory offer released another owner's handle")
	}

	check(t, o.Drain(), nil)
	r := reserve(t, other.Permit())
	check(t, r.Start(), nil)
	check(t, r.Commit(h), ownership.ErrSettled)
	check(t, r.Rollback(nil), nil)
	check(t, other.Drain(), nil)
	if attempts != 1 {
		t.Fatalf("release attempts = %d", attempts)
	}
}

func TestPrivateScopeOutlivesRevokedPublication(t *testing.T) {
	o := execution(t, 3)
	child, err := o.Private()
	check(t, err, nil)
	p := child.Permit()
	attempts := 0
	h := runtime.NewAcquisition(func() error { attempts++; return nil })
	check(t, p.Adopt(h), nil)
	idle, running := reserve(t, p), reserve(t, p)
	check(t, running.Start(), nil)

	result, err := o.Handoff()
	check(t, err, nil)
	check(t, child.Publish(h), ownership.ErrUnavailable)
	check(t, p.Adopt(&panicAccessors{}), ownership.ErrUnavailable)
	check(t, idle.Start(), ownership.ErrUnavailable)
	check(t, running.Commit(&panicAccessors{}), ownership.ErrUnavailable)
	open := result.Permit()
	r := reserve(t, open)
	expectFull(t, open)
	check(t, result.Settle(h), ownership.ErrOwned)
	check(t, child.Drain(), nil)
	check(t, running.Rollback(nil), nil)
	check(t, r.Cancel(), nil)
	check(t, result.Drain(), nil)
	if attempts != 1 {
		t.Fatalf("private scope's physical attempts = %d", attempts)
	}
}

func TestAccessorPanicPreservesFactoryRollback(t *testing.T) {
	o := execution(t, 1)
	p := o.Permit()
	r := reserve(t, p)
	check(t, r.Start(), nil)
	func() {
		defer func() {
			if payload := recover(); payload != "unexpected handle inspection" {
				t.Fatalf("accessor panic = %v", payload)
			}
		}()
		_ = r.Commit(&panicAccessors{})
	}()
	expectFull(t, p)
	check(t, r.Rollback(nil), nil)
	check(t, reserve(t, p).Cancel(), nil)
	check(t, o.Drain(), nil)
}
