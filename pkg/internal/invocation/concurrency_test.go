package invocation_test

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/internal/invocation"
	"github.com/MontFerret/ferret/v2/pkg/internal/ownership"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

func TestAdmissionDuringResourceInspection(t *testing.T) {
	for _, outcome := range []string{"cancel", "return", "handoff", "commit"} {
		t.Run(outcome, func(t *testing.T) {
			owner := execution(t, 1)
			parent, cancel := context.WithCancelCause(t.Context())
			defer cancel(nil)
			cause := errors.New("parent stopped")
			inspecting, resume := make(chan struct{}), make(chan struct{})
			finished := make(chan error, 1)
			releases := 0
			h := runtime.NewAcquisition(func() error { releases++; return nil })
			resource := &probe{h, func() uint64 { close(inspecting); <-resume; return h.ResourceID() }}
			var saved runtime.CallContext
			var result ownership.Owner
			_, err := invocation.Invoke(parent, owner, func(ctx runtime.CallContext) (runtime.Value, error) {
				saved = ctx
				go func() { finished <- ctx.Adopt(resource) }()
				<-inspecting
				switch outcome {
				case "cancel":
					cancel(cause)
					close(resume)
					err := <-finished
					check(t, err, context.Canceled)
					check(t, err, cause)
				case "handoff":
					var err error
					result, err = owner.Handoff()
					check(t, err, nil)
					close(resume)
					check(t, <-finished, runtime.ErrOwnershipUnavailable)
				case "commit":
					close(resume)
					check(t, <-finished, nil)
					cancel(cause)
				}
				return runtime.None, nil
			})
			check(t, err, nil)
			if outcome == "return" {
				close(resume)
				check(t, <-finished, runtime.ErrOwnershipUnavailable)
			}
			// A second inspection would panic on close(inspecting).
			check(t, saved.Adopt(resource), runtime.ErrOwnershipUnavailable)
			if outcome == "commit" {
				check(t, h.Close(), runtime.ErrAcquisitionOwned)
			} else {
				check(t, h.Close(), nil)
			}
			check(t, owner.Drain(), nil)
			check(t, result.Drain(), nil)
			if releases != 1 {
				t.Fatalf("physical releases = %d", releases)
			}
		})
	}
}

func TestConcurrentScopedAdopt(t *testing.T) {
	const workers = 8
	for _, mode := range []string{"distinct", "aliases", "last slot"} {
		t.Run(mode, func(t *testing.T) {
			capacity := workers
			if mode != "distinct" {
				capacity = 1
			}
			owner := execution(t, capacity)
			start := make(chan struct{})
			completed := make(chan error, workers)
			var physical atomic.Int32
			handles := make([]*runtime.Acquisition, workers)
			for i := range handles {
				if mode == "aliases" && i > 0 {
					alias := *handles[0]
					handles[i] = &alias
				} else {
					handles[i] = runtime.NewAcquisition(func() error { physical.Add(1); return nil })
				}
			}
			_, err := invocation.Invoke(t.Context(), owner, func(ctx runtime.CallContext) (runtime.Value, error) {
				for _, h := range handles {
					go func() { <-start; completed <- ctx.Adopt(h) }()
				}
				close(start)
				accepted := 0
				for range workers {
					if err := <-completed; err == nil {
						accepted++
					} else {
						check(t, err, runtime.ErrAcquisitionLimit)
					}
				}
				if (mode == "last slot" && accepted != 1) || (mode != "last slot" && accepted != workers) {
					t.Fatalf("accepted %d workers", accepted)
				}
				return runtime.None, nil
			})
			check(t, err, nil)
			check(t, owner.Drain(), nil)
			if int(physical.Load()) != capacity {
				t.Fatalf("owner released %d, want %d", physical.Load(), capacity)
			}
			for _, h := range handles {
				check(t, h.Close(), nil)
			}
		})
	}
}

func TestReservationLifetime(t *testing.T) {
	owner := execution(t, 2)
	var unused, work ownership.Reservation
	var stale runtime.CallContext
	_, err := invocation.Invoke(t.Context(), owner, func(ctx runtime.CallContext) (runtime.Value, error) {
		stale = ctx
		var err error
		unused, err = invocation.Reserve(ctx)
		check(t, err, nil)
		work, err = invocation.Reserve(ctx)
		check(t, err, nil)
		check(t, work.Start(), nil)
		return runtime.None, nil
	})
	check(t, err, nil)
	check(t, unused.Start(), runtime.ErrOwnershipUnavailable)
	check(t, work.Commit(nil), runtime.ErrOwnershipUnavailable)

	entered, release := make(chan struct{}), make(chan struct{})
	rolledBack := make(chan error, 1)
	h := runtime.NewAcquisition(func() error { close(entered); <-release; return nil })
	go func() { rolledBack <- work.Rollback(h) }()
	<-entered
	_, err = invocation.Invoke(t.Context(), owner, func(ctx runtime.CallContext) (runtime.Value, error) {
		check(t, stale.Adopt(nil), runtime.ErrOwnershipUnavailable)
		ticket, err := invocation.Reserve(ctx)
		check(t, err, nil)
		check(t, ticket.Start(), nil)
		accepted := runtime.NewAcquisition(func() error { return nil })
		check(t, ctx.Adopt(accepted), runtime.ErrAcquisitionLimit)
		check(t, ticket.Commit(accepted), nil)
		check(t, ticket.Commit(accepted), runtime.ErrOwnershipUnavailable)
		check(t, ctx.Adopt(accepted), nil)
		_, err = invocation.Reserve(ctx)
		check(t, err, runtime.ErrAcquisitionLimit)
		close(release)
		check(t, <-rolledBack, nil)
		check(t, work.Rollback(nil), runtime.ErrOwnershipUnavailable)
		slot, err := invocation.Reserve(ctx)
		check(t, err, nil)
		check(t, slot.Cancel(), nil)
		check(t, slot.Cancel(), nil)
		return runtime.None, nil
	})
	check(t, err, nil)
}

func TestReservationCancellation(t *testing.T) {
	for _, stage := range []string{"start", "commit"} {
		t.Run(stage, func(t *testing.T) {
			owner := execution(t, 1)
			parent, cancel := context.WithCancelCause(t.Context())
			cause := errors.New("factory canceled")
			defer cancel(nil)
			_, err := invocation.Invoke(parent, owner, func(ctx runtime.CallContext) (runtime.Value, error) {
				ticket, err := invocation.Reserve(ctx)
				check(t, err, nil)
				if stage == "start" {
					cancel(cause)
					err = ticket.Start()
				} else {
					check(t, ticket.Start(), nil)
					h := runtime.NewAcquisition(func() error { return nil })
					resource := &probe{h, func() uint64 { cancel(cause); return h.ResourceID() }}
					err = ticket.Commit(resource)
					_, blocked := owner.Permit().Reserve()
					check(t, blocked, runtime.ErrAcquisitionLimit)
					check(t, ticket.Rollback(h), nil)
				}
				check(t, err, context.Canceled)
				check(t, err, cause)
				slot, err := owner.Permit().Reserve()
				check(t, err, nil)
				check(t, slot.Cancel(), nil)
				return runtime.None, nil
			})
			check(t, err, nil)
		})
	}
}
