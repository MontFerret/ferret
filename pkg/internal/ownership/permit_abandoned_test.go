package ownership_test

import (
	"errors"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"

	"github.com/MontFerret/ferret/v2/pkg/internal/ownership"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

// commitHandle opens a handle scope under p and commits one fresh acquisition
// into it, the way runtime opens a cursor.
func commitHandle(t testing.TB, p ownership.Permit, release func() error) (ownership.Owner, *runtime.Acquisition) {
	t.Helper()
	child, err := p.PrivateHandle()
	check(t, err, nil)
	h := runtime.NewAcquisition(release)
	ticket := reserve(t, child.PermitContext(t.Context()))
	check(t, ticket.Start(), nil)
	check(t, ticket.CommitAcquisition(ownership.ResolveAcquisition(h)), nil)

	return child, h
}

// Abandoned handles are released once each, newest commit first, with their
// failures in attempt order. A later explicit close finds nothing to settle.
func TestPermitSettleAbandonedOrder(t *testing.T) {
	o := execution(t, 3)
	p := o.PermitContext(t.Context())
	var releases []string
	fault := errors.New("release c")
	record := func(label string, err error) func() error {
		return func() error {
			releases = append(releases, label)

			return err
		}
	}

	a, ha := commitHandle(t, p, record("a", nil))
	b, hb := commitHandle(t, p, record("b", nil))
	c, hc := commitHandle(t, p, record("c", fault))
	check(t, b.Settle(hb), nil)
	check(t, b.Drain(), nil)

	failures := p.SettleAbandoned(nil)
	if !slices.Equal(releases, []string{"b", "c", "a"}) {
		t.Fatalf("release order %v", releases)
	}
	if len(failures) != 1 || !errors.Is(failures[0], fault) {
		t.Fatalf("failures %v", failures)
	}

	// The permit is revoked; the account itself is free again.
	if _, err := p.Reserve(); !errors.Is(err, ownership.ErrUnavailable) {
		t.Fatalf("revoked permit reserved: %v", err)
	}
	for range 3 {
		check(t, reserve(t, o.Permit()).Cancel(), nil)
	}

	for _, late := range []struct {
		owner ownership.Owner
		h     *runtime.Acquisition
	}{{a, ha}, {c, hc}} {
		check(t, late.owner.Settle(late.h), nil)
		check(t, late.owner.Drain(), nil)
	}
	if len(releases) != 3 {
		t.Fatalf("late close released again: %v", releases)
	}

	p.Seal()
	if again := p.SettleAbandoned(nil); len(again) != 0 || len(releases) != 3 {
		t.Fatalf("repeat settled again: %v %v", again, releases)
	}
	check(t, o.Drain(), nil)
}

// Only committed handle scopes are abandoned. Frame-bound private scopes,
// published handles and operations still opening stay with their holders,
// and Seal still joins them.
func TestPermitSettleAbandonedLeavesOthers(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		o := execution(t, 3)
		p := o.PermitContext(t.Context())
		var releases []string
		record := func(label string) *runtime.Acquisition {
			return runtime.NewAcquisition(func() error { releases = append(releases, label); return nil })
		}

		frame, err := p.Private()
		check(t, err, nil)
		framed := record("frame")
		check(t, frame.Permit().Adopt(framed), nil)

		published, hp := commitHandle(t, p, func() error { releases = append(releases, "published"); return nil })
		check(t, published.Publish(hp), nil)
		check(t, published.Drain(), nil)

		opening, err := p.PrivateHandle()
		check(t, err, nil)
		ticket := reserve(t, opening.PermitContext(t.Context()))
		check(t, ticket.Start(), nil)

		if failures := p.SettleAbandoned(nil); len(failures) != 0 || len(releases) != 0 {
			t.Fatalf("settled held work: failures=%v releases=%v", failures, releases)
		}

		sealed := make(chan struct{})
		go func() {
			p.Seal()
			close(sealed)
		}()

		synctest.Wait()
		select {
		case <-sealed:
			t.Fatal("seal did not join the open operations")
		default:
		}

		// The opening factory can no longer commit and rolls its output back.
		late := record("rolled back")
		err = ticket.CommitAcquisition(ownership.ResolveAcquisition(late))
		check(t, err, ownership.ErrUnavailable)
		check(t, ticket.AbortFactory(ownership.ResolveAcquisition(late), err), ownership.ErrUnavailable)
		check(t, opening.Drain(), nil)
		check(t, frame.Drain(), nil)
		synctest.Wait()
		select {
		case <-sealed:
		default:
			t.Fatal("seal did not return after the operations drained")
		}

		check(t, o.Drain(), nil)
		if !slices.Equal(releases, []string{"rolled back", "frame", "published"}) {
			t.Fatalf("releases %v", releases)
		}
	})
}

// A holder's own settlement can race the issuer's. The release runs once,
// and the slot returns only after the physical attempt ends.
func TestPermitSettleAbandonedRacesSettle(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		o := execution(t, 1)
		p := o.PermitContext(t.Context())
		var attempts atomic.Int32
		entered, resume := make(chan struct{}), make(chan struct{})
		child, h := commitHandle(t, p, func() error {
			attempts.Add(1)
			close(entered)
			<-resume

			return nil
		})

		settled := make(chan error, 1)
		go func() { settled <- child.Settle(h) }()
		<-entered

		abandoned := make(chan []error, 1)
		go func() { abandoned <- p.SettleAbandoned(nil) }()
		synctest.Wait()
		select {
		case <-abandoned:
			t.Fatal("issuer returned during the holder's release")
		default:
		}

		expectFull(t, o.Permit())
		close(resume)
		check(t, <-settled, nil)
		if failures := <-abandoned; len(failures) != 0 {
			t.Fatalf("failures %v", failures)
		}
		check(t, child.Drain(), nil)
		check(t, reserve(t, o.Permit()).Cancel(), nil)
		p.Seal()
		check(t, o.Drain(), nil)
		if attempts.Load() != 1 {
			t.Fatalf("physical attempts = %d", attempts.Load())
		}
	})
}

func TestPermitSettleAbandonedConcurrentClose(t *testing.T) {
	for range 200 {
		o := execution(t, 1)
		p := o.PermitContext(t.Context())
		var attempts atomic.Int32
		child, h := commitHandle(t, p, func() error { attempts.Add(1); return nil })

		// A settlement that arrives after the drain sealed the scope reports
		// ErrUnavailable, as with any concurrent drain. Either way the release
		// happens once.
		var wg sync.WaitGroup
		wg.Go(func() {
			if err := child.Settle(h); err != nil && !errors.Is(err, ownership.ErrUnavailable) {
				t.Error(err)
			}
			if err := child.Drain(); err != nil {
				t.Error(err)
			}
		})
		failures := p.SettleAbandoned(nil)
		wg.Wait()
		p.Seal()
		check(t, o.Drain(), nil)
		if len(failures) != 0 || attempts.Load() != 1 {
			t.Fatalf("failures=%v attempts=%d", failures, attempts.Load())
		}
	}
}
