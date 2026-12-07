package ownership_test

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/MontFerret/ferret/v2/pkg/internal/ownership"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

// silentContext closes Done without ever reporting an error, which the
// context contract forbids.
type silentContext struct {
	context.Context
	done chan struct{}
}

func (c silentContext) Done() <-chan struct{} { return c.done }
func (silentContext) Err() error              { return nil }

// A private scope admits and publishes only while the permit that opened it is
// live. Revocation refunds its unused reservations, strips a running factory
// of commitment while keeping its charge through rollback, and leaves accepted
// acquisitions with the scope for one local settlement. No later permit of the
// same execution revives the scope.
func TestPrivateScopeEndsWithItsPermit(t *testing.T) {
	o := execution(t, 3)
	p := o.PermitContext(t.Context())
	work, err := p.Private()
	check(t, err, nil)
	inner := work.PermitContext(t.Context())
	attempts := 0
	held := runtime.NewAcquisition(func() error { attempts++; return nil })
	check(t, inner.Adopt(held), nil)
	idle, running := reserve(t, inner), reserve(t, inner)
	check(t, running.Start(), nil)
	expectFull(t, p)

	p.Revoke()
	check(t, idle.Start(), ownership.ErrUnavailable)
	check(t, idle.Cancel(), nil)
	check(t, running.Commit(&panicAccessors{}), ownership.ErrUnavailable)
	check(t, running.Cancel(), ownership.ErrUnavailable)
	check(t, work.Publish(held), ownership.ErrUnavailable)
	check(t, inner.Adopt(&panicAccessors{}), ownership.ErrUnavailable)
	for _, permit := range []ownership.Permit{inner, work.Permit(), work.PermitContext(t.Context())} {
		_, err := permit.Reserve()
		check(t, err, ownership.ErrUnavailable)
	}

	_, err = p.Private()
	check(t, err, ownership.ErrUnavailable)

	// The accepted acquisition and the running factory keep two of the three
	// slots; the unused reservation was refunded.
	later := o.PermitContext(t.Context())
	check(t, work.Publish(held), ownership.ErrUnavailable)
	control := reserve(t, later)
	expectFull(t, later)

	entered, unblock := make(chan struct{}), make(chan struct{})
	var rollbacks atomic.Int32
	fresh := runtime.NewAcquisition(func() error {
		rollbacks.Add(1)
		close(entered)
		<-unblock

		return nil
	})
	done := make(chan error, 1)
	go func() { done <- running.Rollback(fresh) }()

	<-entered
	expectFull(t, later)
	close(unblock)
	check(t, <-done, nil)
	check(t, reserve(t, later).Cancel(), nil)
	check(t, control.Cancel(), nil)

	if attempts != 0 {
		t.Fatalf("revocation released the private acquisition %d times", attempts)
	}

	check(t, o.Settle(held), ownership.ErrOwned)
	check(t, work.Settle(held), nil)
	check(t, work.Drain(), nil)
	check(t, o.Drain(), nil)
	if attempts != 1 || rollbacks.Load() != 1 {
		t.Fatalf("private releases = %d, factory rollbacks = %d", attempts, rollbacks.Load())
	}
}

// The permit that opens a private scope keeps deciding cancellation for it at
// every admission step and at publication, whatever context the operation
// itself reserves with, and reports its own cause.
func TestPrivateScopeObservesPermitCancellation(t *testing.T) {
	cause := errors.New("authority canceled")
	rejected := func(t *testing.T, err error) {
		t.Helper()
		check(t, err, context.Canceled)
		check(t, err, cause)
	}
	for _, tc := range []struct {
		run  func(t *testing.T, o ownership.Owner, p ownership.Permit, cancel func())
		name string
	}{
		{name: "scope creation", run: func(t *testing.T, _ ownership.Owner, p ownership.Permit, cancel func()) {
			cancel()
			_, err := p.Private()
			rejected(t, err)
		}},
		{name: "reservation", run: func(t *testing.T, o ownership.Owner, p ownership.Permit, cancel func()) {
			work, err := p.Private()
			check(t, err, nil)
			cancel()
			_, err = work.PermitContext(context.Background()).Reserve()
			rejected(t, err)
			check(t, work.Drain(), nil)
			check(t, reserve(t, o.Permit()).Cancel(), nil)
		}},
		{name: "factory start", run: func(t *testing.T, o ownership.Owner, p ownership.Permit, cancel func()) {
			work, err := p.Private()
			check(t, err, nil)
			ticket := reserve(t, work.PermitContext(context.Background()))
			cancel()
			rejected(t, ticket.Start())
			check(t, work.Drain(), nil)
			check(t, reserve(t, o.Permit()).Cancel(), nil)
		}},
		{name: "commitment", run: func(t *testing.T, o ownership.Owner, p ownership.Permit, cancel func()) {
			work, err := p.Private()
			check(t, err, nil)
			ticket := reserve(t, work.PermitContext(context.Background()))
			check(t, ticket.Start(), nil)
			attempts := 0
			fresh := runtime.NewAcquisition(func() error { attempts++; return nil })
			cancel()
			rejected(t, ticket.Commit(&panicAccessors{}))
			rejected(t, ticket.CommitAcquisition(ownership.ResolveAcquisition(fresh)))
			expectFull(t, o.Permit())
			check(t, ticket.Rollback(fresh), nil)
			check(t, work.Drain(), nil)
			check(t, reserve(t, o.Permit()).Cancel(), nil)
			if attempts != 1 {
				t.Fatalf("rollback attempts = %d", attempts)
			}
		}},
		{name: "direct adoption", run: func(t *testing.T, _ ownership.Owner, p ownership.Permit, cancel func()) {
			work, err := p.Private()
			check(t, err, nil)
			cancel()
			rejected(t, work.Permit().Adopt(&panicAccessors{}))
			check(t, work.Drain(), nil)
		}},
		{name: "publication", run: func(t *testing.T, o ownership.Owner, p ownership.Permit, cancel func()) {
			work, err := p.Private()
			check(t, err, nil)
			attempts := 0
			held := runtime.NewAcquisition(func() error { attempts++; return nil })
			check(t, work.Permit().Adopt(held), nil)
			cancel()
			rejected(t, work.Publish(held))
			check(t, o.Settle(held), ownership.ErrOwned)
			check(t, work.Settle(held), nil)
			check(t, work.Drain(), nil)
			if attempts != 1 {
				t.Fatalf("local settlement attempts = %d", attempts)
			}
		}},
	} {
		t.Run("canceled/"+tc.name, func(t *testing.T) {
			o := execution(t, 1)
			parent, cancel := context.WithCancelCause(t.Context())
			defer cancel(nil)

			tc.run(t, o, o.PermitContext(parent), func() { cancel(cause) })
			check(t, o.Drain(), nil)
		})
	}

	t.Run("expired/scope creation", func(t *testing.T) {
		o := execution(t, 1)
		parent, cancel := context.WithDeadlineCause(t.Context(), time.Unix(0, 0), cause)
		defer cancel()

		_, err := o.PermitContext(parent).Private()
		check(t, err, context.DeadlineExceeded)
		check(t, err, cause)
		check(t, o.Drain(), nil)
	})
}

// A parent that closes Done without reporting an error breaks the context
// contract. Its rejections still surface as cancellation, so no caller takes a
// refused admission or publication for success.
func TestRejectionByASilentContextIsStillAnError(t *testing.T) {
	o := execution(t, 2)
	silent := silentContext{Context: context.Background(), done: make(chan struct{})}
	p := o.PermitContext(silent)
	work, err := p.Private()
	check(t, err, nil)
	attempts := 0
	held := runtime.NewAcquisition(func() error { attempts++; return nil })
	check(t, work.Permit().Adopt(held), nil)
	ticket := reserve(t, work.Permit())
	close(silent.done)

	_, err = p.Private()
	check(t, err, context.Canceled)
	_, err = work.Permit().Reserve()
	check(t, err, context.Canceled)
	check(t, ticket.Start(), context.Canceled)
	check(t, work.Publish(held), context.Canceled)
	check(t, o.Settle(held), ownership.ErrOwned)
	if attempts != 0 {
		t.Fatalf("rejected publication released the resource %d times", attempts)
	}

	check(t, work.Drain(), nil)
	check(t, o.Drain(), nil)
	if attempts != 1 {
		t.Fatalf("local settlement attempts = %d", attempts)
	}
}

// The operation's own context adds a restriction with its own cause. When the
// authority is canceled as well, the authority's cause is the one reported.
func TestPrivateScopeKeepsOperationCancellationDistinct(t *testing.T) {
	authorityCause, operationCause := errors.New("authority canceled"), errors.New("operation canceled")
	o := execution(t, 1)
	parent, cancelAuthority := context.WithCancelCause(t.Context())
	defer cancelAuthority(nil)

	work, err := o.PermitContext(parent).Private()
	check(t, err, nil)
	operation, cancelOperation := context.WithCancelCause(context.Background())
	inner := work.PermitContext(operation)
	check(t, reserve(t, inner).Cancel(), nil)

	cancelOperation(operationCause)
	_, err = inner.Reserve()
	check(t, err, context.Canceled)
	check(t, err, operationCause)
	if errors.Is(err, authorityCause) {
		t.Fatalf("operation cancellation reported the authority's cause: %v", err)
	}

	// Another operation context under the same live authority is unaffected.
	check(t, reserve(t, work.PermitContext(context.Background())).Cancel(), nil)

	cancelAuthority(authorityCause)
	_, err = inner.Reserve()
	check(t, err, context.Canceled)
	check(t, err, authorityCause)
	if errors.Is(err, operationCause) {
		t.Fatalf("authority cancellation reported the operation's cause: %v", err)
	}

	check(t, work.Drain(), nil)
	check(t, o.Drain(), nil)
}

// Revocation racing a private factory's commitment and publication settles one
// way or the other: the fresh output is released exactly once and the account
// keeps exactly the charge of whoever ended up owning it.
func TestRevocationRacesPrivateCommitAndPublish(t *testing.T) {
	for round := 0; round < 300; round++ {
		o := execution(t, 1)
		p := o.Permit()
		work, err := p.Private()
		check(t, err, nil)
		ticket := reserve(t, work.Permit())
		check(t, ticket.Start(), nil)
		var attempts atomic.Int32
		fresh := runtime.NewAcquisition(func() error { attempts.Add(1); return nil })
		var commitErr, rollbackErr, publishErr error
		var workers sync.WaitGroup
		start := make(chan struct{})
		workers.Add(2)
		go func() {
			defer workers.Done()

			<-start
			p.Revoke()
		}()
		go func() {
			defer workers.Done()

			<-start
			if commitErr = ticket.CommitAcquisition(ownership.ResolveAcquisition(fresh)); commitErr != nil {
				rollbackErr = ticket.Rollback(fresh)

				return
			}

			publishErr = work.Publish(fresh)
		}()
		close(start)
		workers.Wait()

		published := false
		switch {
		case commitErr != nil:
			check(t, commitErr, ownership.ErrUnavailable)
			check(t, rollbackErr, nil)
			if attempts.Load() != 1 {
				t.Fatalf("round %d: rollback attempts = %d", round, attempts.Load())
			}
		case publishErr != nil:
			check(t, publishErr, ownership.ErrUnavailable)
			check(t, work.Settle(fresh), nil)
			if attempts.Load() != 1 {
				t.Fatalf("round %d: local settlement attempts = %d", round, attempts.Load())
			}
		default:
			published = true
			if attempts.Load() != 0 {
				t.Fatalf("round %d: published acquisition released early", round)
			}
		}

		check(t, work.Drain(), nil)
		later := o.Permit()
		if published {
			expectFull(t, later)
		} else {
			check(t, reserve(t, later).Cancel(), nil)
		}

		check(t, o.Drain(), nil)
		if attempts.Load() != 1 {
			t.Fatalf("round %d: release attempts = %d", round, attempts.Load())
		}
	}
}
