package ownership_test

import (
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"

	"github.com/MontFerret/ferret/v2/pkg/internal/ownership"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

type inspectingView struct {
	inspect func()
	resourceView
}

func (v inspectingView) Acquisition() *runtime.Acquisition {
	v.inspect()
	return v.handle
}

func TestConcurrentAdmissionClaims(t *testing.T) {
	for _, distinct := range []bool{false, true} {
		owners := [2]ownership.Owner{execution(t, 1)}
		owners[1] = owners[0]
		if distinct {
			owners[1] = execution(t, 1)
		}

		var attempts atomic.Int32
		h := runtime.NewAcquisition(func() error { attempts.Add(1); return nil })
		start := make(chan struct{})
		seen := make(chan struct{}, 2)
		view := inspectingView{
			resourceView: resourceView{handle: h, id: h.ResourceID()},
			inspect: func() {
				seen <- struct{}{}
				<-start
			},
		}
		results := make(chan error, 2)
		for _, o := range owners {
			go func() { results <- o.Permit().Adopt(view) }()
		}
		<-seen
		<-seen
		close(start)
		var successes, conflicts int
		for range owners {
			switch err := <-results; {
			case err == nil:
				successes++
			case errors.Is(err, ownership.ErrOwned):
				conflicts++
			default:
				t.Fatal(err)
			}
		}

		if distinct && (successes != 1 || conflicts != 1) || !distinct && successes != 2 {
			t.Fatalf("distinct=%t, successes=%d, conflicts=%d", distinct, successes, conflicts)
		}
		for _, o := range owners {
			check(t, o.Drain(), nil)
		}

		if attempts.Load() != 1 {
			t.Fatalf("release attempts = %d", attempts.Load())
		}
	}
}

func TestAdmissionLosesAuthorityDuringInspection(t *testing.T) {
	for _, disposition := range []string{"revoke", "producer-close", "handoff", "reserved-revoke"} {
		t.Run(disposition, func(t *testing.T) {
			o := execution(t, 1)
			p := o.Permit()
			var attempts atomic.Int32
			h := runtime.NewAcquisition(func() error { attempts.Add(1); return nil })
			entered, resume := make(chan struct{}), make(chan struct{})
			v := inspectingView{
				resourceView: resourceView{handle: h, id: h.ResourceID()},
				inspect: func() {
					close(entered)
					<-resume
				},
			}
			admit := p.Adopt
			var ticket ownership.Reservation
			if disposition == "reserved-revoke" {
				ticket = reserve(t, p)
				check(t, ticket.Start(), nil)
				admit = ticket.Commit
			}

			outcome := make(chan error, 1)
			go func() { outcome <- admit(v) }()
			<-entered
			want := ownership.ErrUnavailable
			switch disposition {
			case "revoke", "reserved-revoke":
				p.Revoke()
			case "producer-close":
				check(t, h.Close(), nil)
				want = ownership.ErrSettled
			case "handoff":
				result, err := o.Handoff()
				check(t, err, nil)
				check(t, result.Drain(), nil)
			}
			close(resume)
			check(t, <-outcome, want)
			check(t, o.Drain(), nil)
			if disposition != "producer-close" && attempts.Load() != 0 {
				t.Fatal("rejection closed producer-owned acquisition")
			}
			if disposition == "reserved-revoke" {
				check(t, ticket.Rollback(h), nil)
			}

			check(t, h.Close(), nil)
			if attempts.Load() != 1 {
				t.Fatalf("physical attempts = %d", attempts.Load())
			}
		})
	}
}

func TestFinalReservationContention(t *testing.T) {
	o := execution(t, 2)
	p := o.Permit()
	held := reserve(t, p)
	const workers = 16
	start := make(chan struct{})
	var ready, done sync.WaitGroup
	var winners, limits atomic.Int32
	var winner ownership.Reservation
	for range workers {
		ready.Add(1)
		done.Go(func() {
			ready.Done()
			<-start
			r, err := p.Reserve()
			switch {
			case err == nil:
				winners.Add(1)
				winner = r
			case errors.Is(err, ownership.ErrLimit):
				limits.Add(1)
			default:
				t.Errorf("reserve: %v", err)
			}
		})
	}
	ready.Wait()
	close(start)
	done.Wait()
	if winners.Load() != 1 || limits.Load() != workers-1 {
		t.Fatalf("winners=%d, exhausted=%d", winners.Load(), limits.Load())
	}

	check(t, winner.Cancel(), nil)
	check(t, held.Cancel(), nil)
	check(t, o.Drain(), nil)
}

func TestHandoffDuringIndividualSettlement(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		o := execution(t, 1)
		p := o.Permit()
		var attempts atomic.Int32
		entered, resume := make(chan struct{}), make(chan struct{})
		sentinel := errors.New("individual settlement")
		h := runtime.NewAcquisition(func() error {
			attempts.Add(1)
			close(entered)
			<-resume
			return sentinel
		})
		check(t, p.Adopt(h), nil)
		settled := make(chan error, 1)
		go func() { settled <- o.Settle(h) }()
		<-entered
		check(t, o.Settle(h), nil)
		check(t, h.Close(), nil)
		result, err := o.Handoff()
		check(t, err, nil)
		expectFull(t, result.Permit())
		check(t, result.Permit().Adopt(h), ownership.ErrSettled)
		drained := make(chan error, 1)
		go func() { drained <- result.Drain() }()
		synctest.Wait()
		select {
		case <-drained:
			t.Fatal("drain finished before the individual attempt")
		default:
		}
		close(resume)
		check(t, <-settled, sentinel)
		check(t, <-drained, nil)
		if attempts.Load() != 1 {
			t.Fatalf("physical attempts = %d", attempts.Load())
		}
	})
}

func TestDuplicateAdoptionCompetesWithOwnerSettlement(t *testing.T) {
	o := execution(t, 1)
	p := o.Permit()
	attempts := 0
	h := runtime.NewAcquisition(func() error { attempts++; return nil })
	check(t, p.Adopt(h), nil)
	entered, resume := make(chan struct{}), make(chan struct{})
	v := inspectingView{
		resourceView: resourceView{handle: h, id: h.ResourceID()},
		inspect: func() {
			close(entered)
			<-resume
		},
	}
	out := make(chan error, 1)
	go func() { out <- p.Adopt(v) }()
	<-entered
	check(t, o.Settle(h), nil)
	close(resume)
	check(t, <-out, ownership.ErrSettled)
	check(t, reserve(t, p).Cancel(), nil)
	check(t, o.Drain(), nil)
	if attempts != 1 {
		t.Fatalf("stale adoption changed physical attempts: %d", attempts)
	}
}

func TestPrivateDrainRetainsChargeAcrossFault(t *testing.T) {
	o := execution(t, 1)
	child, err := o.Private()
	check(t, err, nil)
	p := o.Permit()
	entered, resume := make(chan struct{}), make(chan struct{})
	fault := errors.New("release panic")
	var attempts atomic.Int32
	h := runtime.NewAcquisition(func() error {
		attempts.Add(1)
		close(entered)
		<-resume
		panic(fault)
	})
	check(t, child.Permit().Adopt(h), nil)
	out := make(chan error, 1)
	go func() { out <- child.Drain() }()
	<-entered
	expectFull(t, p)
	check(t, h.Close(), nil)
	check(t, child.Settle(h), nil)
	close(resume)
	check(t, <-out, fault)
	check(t, reserve(t, p).Cancel(), nil)
	check(t, o.Drain(), nil)
	if attempts.Load() != 1 {
		t.Fatalf("release attempts = %d", attempts.Load())
	}
}

func TestDrainWaitsBeforeReleasingParent(t *testing.T) {
	for _, mode := range []string{"execution", "handoff"} {
		t.Run(mode, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				o := execution(t, 2)
				p := o.Permit()
				parentErr, childErr := errors.New("parent release"), errors.New("child release")
				var parentReleased, childFinished atomic.Bool
				parent := runtime.NewAcquisition(func() error {
					if !childFinished.Load() {
						t.Error("parent release started before child release finished")
					}

					parentReleased.Store(true)

					return parentErr
				})
				started, resume := make(chan struct{}), make(chan struct{})
				child := runtime.NewAcquisition(func() error {
					close(started)
					<-resume
					childFinished.Store(true)

					return childErr
				})
				check(t, p.Adopt(parent), nil)
				check(t, p.Adopt(child), nil)
				settled := make(chan error, 1)
				go func() { settled <- o.Settle(child) }()
				<-started

				owner := o
				if mode == "handoff" {
					var err error
					owner, err = o.Handoff()
					check(t, err, nil)
				}

				drained := make(chan error, 1)
				go func() { drained <- owner.Drain() }()
				synctest.Wait()
				if parentReleased.Load() {
					t.Error("parent closed while child release was blocked")
				}

				close(resume)

				if err := <-settled; err != childErr {
					t.Fatalf("individual settlement returned %v, want %v", err, childErr)
				}

				err := <-drained
				if !errors.Is(err, parentErr) || errors.Is(err, childErr) || !parentReleased.Load() {
					t.Fatalf("drain returned %v, want only the parent failure", err)
				}
			})
		})
	}
}
