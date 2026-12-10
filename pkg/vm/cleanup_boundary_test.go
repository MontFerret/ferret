package vm

import (
	"errors"
	"sync"
	"testing"
	"testing/synctest"

	"github.com/MontFerret/ferret/v2/pkg/internal/cleanup"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

func TestOverlappingCleanupRoutesSettleTheirOwnFailures(t *testing.T) {
	outer := cleanup.NewScope(nil)
	parent := cleanup.WithScope(t.Context(), outer)
	ready, finish := make(chan struct{}), make(chan struct{})
	first, second := errors.New("first"), errors.New("second")
	result := make(chan error, 1)
	go func() {
		var route cleanupRoute
		ctx := route.resolve(parent, nil)
		cleanup.Unwinding(ctx, first)
		close(ready)
		<-finish
		result <- route.take()
	}()
	<-ready
	var other cleanupRoute
	ctx := other.resolve(parent, nil)
	cleanup.Unwinding(ctx, second)
	close(finish)
	one, two := <-result, other.take()
	if !errors.Is(one, first) || errors.Is(one, second) || !errors.Is(two, second) || errors.Is(two, first) || outer.Seal() != nil {
		t.Fatalf("overlapping runs received %v and %v", one, two)
	}
}

func TestPoolConcurrentCloseWaitsForDisposal(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		pool := NewPool(newPoolTestProgram(), 1)
		instance, err := pool.Acquire()
		if err != nil {
			t.Fatal(err)
		}
		started, resume := make(chan struct{}), make(chan struct{})
		release := sync.OnceFunc(func() { close(resume) })
		defer release()
		fault := errors.New("disposal")
		instance.state.deferred.AddCloser(runtime.NewAcquisition(func() error {
			close(started)
			<-resume
			return fault
		}))
		pool.Release(instance)
		first, second := make(chan error, 1), make(chan error, 1)
		go func() { first <- pool.Close() }()
		<-started
		go func() { second <- pool.Close() }()
		synctest.Wait()
		select {
		case <-second:
			t.Error("second Close returned before the idle VM finished disposal")
			release()
			<-first
			return
		default:
		}
		release()
		if a, b := <-first, <-second; !errors.Is(a, fault) || b != nil {
			t.Fatalf("first close = %v, second close = %v", a, b)
		}
	})
}

// Both a context that has already exposed its scope and one first consulted
// after return must deliver late failures through their original reporter.
func TestRetainedHostAttemptsCannotReachNextAttempt(t *testing.T) {
	var reported []error
	var route cleanupRoute
	route.resolve(t.Context(), func(err error) { reported = append(reported, err) })
	defer route.take()
	first := route.nextHostAttempt(1)
	held := cleanup.ScopeOf(first)
	first.finish()
	second := route.nextHostAttempt(1)
	second.finish()
	next := route.nextHostAttempt(1)
	late := errors.New("late cleanup")
	held.Defer(late)
	cleanup.Unwinding(second, late)
	if secondary := next.finish(); secondary != nil || len(reported) != 2 || reported[0] != late || reported[1] != late {
		t.Fatalf("next %v, reports %v", secondary, reported)
	}
}
