package ownership_test

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"

	"github.com/MontFerret/ferret/v2/pkg/internal/ownership"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

func TestStreamReservationRevokedDuringSetup(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		o := execution(t, 2)
		parent, other := o.Permit(), o.Permit()
		child, err := parent.PrivateHandle()
		check(t, err, nil)
		worker := child.PermitContext(t.Context())
		idle := reserve(t, worker)
		ticket, err := worker.ReserveAndStart()
		check(t, err, nil)
		check(t, ticket.Start(), ownership.ErrUnavailable)
		check(t, ticket.Cancel(), ownership.ErrUnavailable)
		_, err = worker.ReserveAndStart()
		check(t, err, ownership.ErrLimit)

		// Only the ordinary unused ticket can be refunded on revocation.
		parent.Revoke()
		check(t, idle.Start(), ownership.ErrUnavailable)
		check(t, ticket.Commit(&panicAccessors{}), ownership.ErrUnavailable)
		_, err = worker.ReserveAndStart()
		check(t, err, ownership.ErrUnavailable)
		control := reserve(t, other)
		expectFull(t, other)

		resume := make(chan struct{})
		fault := errors.New("late subscription")
		calls := 0
		candidate := runtime.NewAcquisition(func() error {
			calls++
			<-resume
			if _, err := other.Reserve(); err != ownership.ErrLimit {
				t.Errorf("last rollback instruction saw %v", err)
			}

			return fault
		})
		var scope ownership.StreamScope
		arm, ok := ownership.StreamAdmissionOf(&scope)
		if !ok {
			t.Fatal("missing stream admission")
		}

		check(t, arm.CommitArm(ticket, *candidate, child), ownership.ErrUnavailable)
		parentDone, workerDone := make(chan struct{}), make(chan struct{})
		go func() { parent.Seal(); close(parentDone) }()
		go func() { worker.Seal(); close(workerDone) }()
		rolledBack := make(chan error, 1)
		go func() { rolledBack <- scope.Rollback() }()
		synctest.Wait()
		select {
		case <-parentDone:
			t.Error("issuer returned during rollback")
		case <-workerDone:
			t.Error("worker returned during rollback")
		default:
		}
		expectFull(t, other)
		close(resume)
		<-workerDone
		<-parentDone
		check(t, <-rolledBack, fault)
		check(t, scope.Rollback(), nil)
		check(t, ticket.Rollback(candidate), ownership.ErrUnavailable)
		if calls != 1 {
			t.Fatalf("rollback attempts = %d", calls)
		}

		check(t, reserve(t, other).Cancel(), nil)
		check(t, control.Cancel(), nil)
		check(t, o.Drain(), nil)
	})
}

func TestStreamReservationCancellationAtStartAndCommit(t *testing.T) {
	for _, by := range []string{"issuer", "request"} {
		t.Run(by, func(t *testing.T) {
			o := execution(t, 2)
			issuer, end := context.WithCancelCause(t.Context())
			defer end(nil)
			request, stop := context.WithCancelCause(context.WithoutCancel(issuer))
			defer stop(nil)
			parent := o.PermitContext(issuer)
			child, err := parent.PrivateHandle()
			check(t, err, nil)
			worker := child.PermitContext(request)
			ticket, err := worker.ReserveAndStart()
			check(t, err, nil)

			cause := errors.New(by)
			if by == "issuer" {
				end(cause)
			} else {
				stop(cause)
			}

			_, admission := worker.ReserveAndStart()
			for _, err := range []error{admission, ticket.Commit(&panicAccessors{})} {
				check(t, err, cause)
				check(t, err, context.Canceled)
			}

			control := reserve(t, o.Permit())
			expectFull(t, o.Permit())
			check(t, ticket.Rollback(nil), nil)
			check(t, reserve(t, o.Permit()).Cancel(), nil)
			check(t, control.Cancel(), nil)
			worker.Seal()
			check(t, child.Drain(), nil)
			parent.Seal()
			check(t, o.Drain(), nil)
		})
	}
}
