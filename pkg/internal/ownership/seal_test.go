package ownership_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"testing/synctest"

	"github.com/MontFerret/ferret/v2/pkg/internal/ownership"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

func TestSealJoinsRollbackBeforeRefund(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		o := execution(t, 1)
		p, other := o.Permit(), o.Permit()
		ticket := reserve(t, p)
		check(t, ticket.Start(), nil)
		sealed := make(chan struct{})
		go func() {
			p.Seal()
			close(sealed)
		}()
		synctest.Wait()
		_, err := p.Reserve()
		check(t, err, ownership.ErrUnavailable)
		expectFull(t, other)

		resume := make(chan struct{})
		calls := 0
		fresh := runtime.NewAcquisition(func() error {
			calls++
			<-resume
			_, err := other.Reserve()
			if err != ownership.ErrLimit {
				t.Errorf("last release instruction saw %v", err)
			}

			return nil
		})
		check(t, ticket.Commit(fresh), ownership.ErrUnavailable)
		rolledBack := make(chan error, 1)
		go func() { rolledBack <- ticket.Rollback(fresh) }()
		synctest.Wait()
		select {
		case <-sealed:
			t.Fatal("seal returned before rollback completed")
		default:
		}
		expectFull(t, other)
		close(resume)
		<-sealed
		check(t, <-rolledBack, nil)
		if calls != 1 {
			t.Fatalf("rollback attempts = %d", calls)
		}

		check(t, reserve(t, other).Cancel(), nil)
		check(t, o.Drain(), nil)
	})
}

func TestSealJoinsPrivateDrain(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		o := execution(t, 1)
		permit := o.Permit()
		child, err := permit.Private()
		check(t, err, nil)
		wait := make(chan struct{})
		check(t, child.Permit().Adopt(runtime.NewAcquisition(func() error {
			<-wait

			return nil
		})), nil)
		closed := make(chan struct{})
		go func() {
			permit.Seal()
			close(closed)
		}()
		synctest.Wait()
		result := make(chan error, 1)
		go func() { result <- child.Drain() }()
		synctest.Wait()
		select {
		case <-closed:
			t.Fatal("parent did not join private release")
		default:
		}
		close(wait)
		<-closed
		check(t, <-result, nil)
		check(t, o.Drain(), nil)
	})
}

func TestRequestAndIssuerCancellation(t *testing.T) {
	for _, by := range []string{"issuer", "request"} {
		t.Run(by, func(t *testing.T) {
			o := execution(t, 1)
			issuer, end := context.WithCancelCause(t.Context())
			defer end(nil)
			request, stop := context.WithCancelCause(context.WithoutCancel(issuer))
			defer stop(nil)
			p := o.PermitContext(issuer)
			cause := errors.New(by)
			r, err := p.ReserveContext(request)
			check(t, err, nil)
			check(t, r.Start(), nil)
			if by == "issuer" {
				end(cause)
			} else {
				stop(cause)
			}

			for _, err := range []error{r.CommitAcquisition(ownership.Acquisition{}), p.AdoptContext(request, nil)} {
				check(t, err, cause)
				check(t, err, context.Canceled)
			}

			check(t, r.Rollback(nil), nil)
			p.Seal()
			check(t, o.Drain(), nil)
		})
	}
}

func TestJoinKeepsOccurrencesAndAggregateBoundaries(t *testing.T) {
	a, b := errors.New("a"), errors.New("b")
	group := errors.Join(a, b)
	if ownership.Join() != nil || ownership.Join(nil, nil) != nil ||
		ownership.Join(nil, a, nil) != a || ownership.Join(group) != group {
		t.Fatal("zero or single occurrence changed")
	}

	err := ownership.Join(a, nil, group, b, a)
	joined, ok := err.(interface{ Unwrap() []error })
	if !ok || !slices.Equal(joined.Unwrap(), []error{a, group, b, a}) {
		t.Fatalf("join changed aggregate boundaries or duplicate positions: %v", err)
	}

	o := execution(t, 3)
	for _, fault := range []error{a, group, a} {
		check(t, o.Permit().Adopt(runtime.NewAcquisition(func() error { return fault })), nil)
	}

	got := o.DrainInto([]error{b})
	if !slices.Equal(got, []error{b, a, group, a}) {
		t.Fatalf("primary or cleanup occurrence changed: %v", got)
	}
}

func TestSealJoinsTransferInspection(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		o := execution(t, 1)
		p := o.Permit()
		var attempts int
		h := runtime.NewAcquisition(func() error {
			attempts++

			return nil
		})
		resume, sealed := make(chan struct{}), make(chan struct{})
		offer := inspectingView{
			resourceView: resourceView{handle: h, id: h.ResourceID()},
			inspect: func() {
				<-resume
			},
		}
		done := make(chan error, 1)
		go func() { done <- p.Adopt(offer) }()
		synctest.Wait()
		go func() { p.Seal(); close(sealed) }()
		synctest.Wait()
		select {
		case <-sealed:
			t.Fatal("returned before the transfer could refuse")
		default:
		}
		close(resume)
		<-sealed
		check(t, <-done, ownership.ErrUnavailable)
		check(t, o.Drain(), nil)
		if attempts != 0 {
			t.Fatal("refused offer changed owner")
		}
		check(t, h.Close(), nil)
		if attempts != 1 {
			t.Fatalf("source attempts=%d", attempts)
		}
	})
}
