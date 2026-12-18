package vm

import (
	"context"
	"errors"
	goruntime "runtime"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/vm/internal/mem"

	"github.com/MontFerret/ferret/v2/pkg/internal/cleanup"
)

func TestHostAttemptScopeIdentity(t *testing.T) {
	for _, early := range []bool{false, true} {
		name := "first after settlement"
		if early {
			name = "first before settlement"
		}
		t.Run(name, func(t *testing.T) {
			var route cleanupRoute
			var reports atomic.Int64
			route.resolve(t.Context(), func(error) { reports.Add(1) })
			a := route.nextHostAttempt()
			derived := context.WithValue(a, routeKey{}, 1)
			var first *cleanup.Scope
			if early {
				first = cleanup.ScopeOf(a)
				if cleanup.ScopeOf(derived) != first || cleanup.ScopeOf(a) != first {
					t.Fatal("active scope identity changed")
				}
			}
			a.finish()
			route.take()
			if first == nil {
				first = cleanup.ScopeOf(a)
			}
			for range 10 {
				if cleanup.ScopeOf(a) != first || cleanup.ScopeOf(derived) != first {
					t.Fatal("settled scope identity changed")
				}
			}
			first.Defer(errors.New("late"))
			if reports.Load() != 1 {
				t.Fatalf("reports = %d, want 1", reports.Load())
			}
		})
	}
}

func TestHostAttemptConcurrentLookupAndSettlement(t *testing.T) {
	for _, settleFirst := range []bool{false, true} {
		for range 100 {
			var route cleanupRoute
			var reports atomic.Int64
			route.resolve(t.Context(), func(error) { reports.Add(1) })
			a := route.nextHostAttempt()
			if settleFirst {
				a.finish()
			}
			const workers = 8
			var scopes [workers]*cleanup.Scope
			var wg sync.WaitGroup
			start := make(chan struct{})
			fault := errors.New("same physical error instance")
			for i := range workers {
				wg.Add(1)
				go func() {
					defer wg.Done()
					<-start
					scopes[i] = cleanup.ScopeOf(a)
					scopes[i].Defer(fault)
				}()
			}
			close(start)
			var pending error
			if !settleFirst {
				pending = a.finish()
			}
			wg.Wait()
			for _, s := range scopes {
				if s != scopes[0] || s != cleanup.ScopeOf(a) {
					t.Fatal("concurrent lookups returned different scopes")
				}
			}
			count := 0
			if pending != nil {
				for _, e := range pending.(interface{ Unwrap() []error }).Unwrap() {
					if e != fault {
						t.Fatal("diagnostic identity changed")
					}
					count++
				}
			}
			if int64(count)+reports.Load() != workers {
				t.Fatalf("pending=%d reports=%d, want %d occurrences", count, reports.Load(), workers)
			}
			route.take()
		}
	}
}

func TestHostAttemptCoordinatedScopeSettlement(t *testing.T) {
	var route cleanupRoute
	fault := errors.New("same instance")
	reports := 0
	route.resolve(t.Context(), func(e error) {
		if e != fault {
			t.Errorf("report=%v", e)
		}
		reports++
	})
	a := route.nextHostAttempt()
	const workers = 8
	var scopes [workers]*cleanup.Scope
	ready := make(chan int, workers)
	release := make(chan struct{})
	var wg sync.WaitGroup
	for i := range workers {
		wg.Add(1)
		go func() { defer wg.Done(); scopes[i] = cleanup.ScopeOf(a); scopes[i].Defer(fault); ready <- i; <-release }()
	}
	for range workers {
		<-ready
	}
	for _, s := range scopes {
		if s != scopes[0] {
			t.Fatal("active concurrent first lookup differed")
		}
	}
	pending := a.finish()
	close(release)
	wg.Wait()
	children := pending.(interface{ Unwrap() []error }).Unwrap()
	if len(children) != workers || reports != 0 {
		t.Fatalf("pending=%v reports=%d", pending, reports)
	}
	for _, e := range children {
		if e != fault {
			t.Fatal("identity changed")
		}
	}
	for _, s := range scopes {
		s.Defer(fault)
	}
	if reports != workers || route.take() != nil {
		t.Fatalf("reports=%d", reports)
	}
}

func TestHostAttemptSettlesBeforeGoexit(t *testing.T) {
	fault := errors.New("cleanup before Goexit")
	settled := make(chan error, 1)
	go func() {
		var route cleanupRoute
		route.resolve(context.Background(), nil)
		defer func() { settled <- route.take() }()
		fn := &mem.CachedHostFunction{Bound: true, Fn0: func(ctx runtime.CallContext) (runtime.Value, error) {
			cleanup.ScopeOf(ctx).Defer(fault)
			goruntime.Goexit()
			return nil, nil
		}}
		var scratch mem.Scratch
		callCachedHostFunction(&route, newExecutionCancellation(context.Background()), &callDescriptor{}, fn, nil, &scratch)
	}()
	if err := <-settled; !errors.Is(err, fault) {
		t.Fatalf("cleanup=%v", err)
	}
}
