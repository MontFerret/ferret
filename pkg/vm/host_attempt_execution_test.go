package vm

import (
	"context"
	"errors"
	"fmt"
	goruntime "runtime"
	"testing"
	"weak"

	"github.com/MontFerret/ferret/v2/pkg/compiler"
	"github.com/MontFerret/ferret/v2/pkg/internal/cleanup"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/source"
)

func TestHostAttemptRetainedAcrossPoolReuseAndRetry(t *testing.T) {
	for _, level := range []compiler.OptimizationLevel{compiler.None, compiler.Basic, compiler.Full} {
		for _, policy := range []PanicPolicy{PanicRecover, PanicPropagate} {
			t.Run(fmt.Sprintf("%v/%v", level, policy), func(t *testing.T) {
				program, err := mustNewCompiler(t, compiler.WithOptimizationLevel(level)).Compile(t.Context(), source.NewAnonymous("FOR i IN 1..66 RETURN STEP() ON ERROR RETRY 1 OR RETURN NONE"))
				if err != nil {
					t.Fatal(err)
				}
				fault := errors.New("late occurrence")
				var held []runtime.CallContext
				var scopes []*cleanup.Scope
				reports := 0
				pool := NewPool(program, 1, WithPanicPolicy(policy), WithCleanupErrorReporter(func(e error) {
					if e != fault {
						t.Errorf("report identity = %v", e)
					}
					reports++
				}))
				defer pool.Close()
				env, err := NewEnvironment([]EnvironmentOption{WithFunction("STEP", func(ctx runtime.CallContext, _ ...runtime.Value) (runtime.Value, error) {
					// Deposit through an older completed context while this invocation is active.
					if len(held) > 0 {
						cleanup.ScopeOf(held[len(held)-1]).Defer(fault)
					}
					held = append(held, ctx)
					var s *cleanup.Scope
					if len(held)%2 == 0 {
						s = cleanup.ScopeOf(ctx)
					}
					scopes = append(scopes, s)
					if len(held)%2 == 1 {
						return runtime.None, errors.New("retry")
					}
					return runtime.Int(1), nil
				})})
				if err != nil {
					t.Fatal(err)
				}
				var previous *VM
				for range 3 {
					vm, err := pool.Acquire()
					if err != nil {
						t.Fatal(err)
					}
					if previous != nil && previous != vm {
						t.Fatal("pool did not reuse VM")
					}
					previous = vm
					result, err := vm.Run(t.Context(), env)
					if err != nil {
						t.Fatal(err)
					}
					if err := result.Close(); err != nil {
						t.Fatalf("late failure reached result: %v", err)
					}
					pool.Release(vm)
				}
				if err := pool.Close(); err != nil {
					t.Fatal(err)
				}
				if len(held) != 396 || reports != len(held)-1 {
					t.Fatalf("calls=%d reports=%d", len(held), reports)
				}
				for i, ctx := range held {
					s := cleanup.ScopeOf(ctx)
					if scopes[i] != nil && scopes[i] != s {
						t.Fatal("scope identity changed across reuse")
					}
					if cleanup.ScopeOf(ctx) != s {
						t.Fatal("late identity changed")
					}
					s.Defer(fault)
					if err := ctx.Adopt(nil); !errors.Is(err, runtime.ErrOwnershipUnavailable) {
						t.Fatal("retained context gained authority")
					}
				}
				if reports != 2*len(held)-1 {
					t.Fatalf("reports=%d", reports)
				}
			})
		}
	}
}

func TestHostAttemptRetainedAcrossDebuggerCommands(t *testing.T) {
	program, err := mustNewCompiler(t, compiler.WithDebugInfo()).Compile(t.Context(), source.NewAnonymous("LET a = STEP()\nLET b = STEP()\nRETURN a+b"))
	if err != nil {
		t.Fatal(err)
	}
	fault := errors.New("late debugger cleanup")
	reports := 0
	var held []runtime.CallContext
	var scopes []*cleanup.Scope
	instance, err := NewWith(program, WithCleanupErrorReporter(func(e error) {
		if e != fault {
			t.Errorf("report=%v", e)
		}
		reports++
	}))
	if err != nil {
		t.Fatal(err)
	}
	defer instance.Close()
	env, err := NewEnvironment([]EnvironmentOption{WithFunction("STEP", func(ctx runtime.CallContext, _ ...runtime.Value) (runtime.Value, error) {
		held = append(held, ctx)
		scopes = append(scopes, cleanup.ScopeOf(ctx))
		return runtime.Int(1), nil
	})})
	if err != nil {
		t.Fatal(err)
	}
	debug, err := NewDebugExecution(instance, env)
	if err != nil {
		t.Fatal(err)
	}
	defer debug.Close()
	event, err := debug.Start(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	checks := 0
	for event.Reason != DebugStopCompleted {
		for i, ctx := range held {
			if cleanup.ScopeOf(ctx) != scopes[i] {
				t.Fatal("identity changed at pause")
			}
			scopes[i].Defer(fault)
			checks++
		}
		event, err = debug.Resume(t.Context(), DebugResumeStepIn, nil, nil)
		if err != nil || event.Error != nil {
			t.Fatalf("resume=%v event=%v", err, event)
		}
	}
	if len(held) != 2 || checks == 0 {
		t.Fatalf("calls=%d pause checks=%d", len(held), checks)
	}
	if err := event.Result.Close(); err != nil {
		t.Fatalf("late diagnostic reached result: %v", err)
	}
	if err := debug.Close(); err != nil {
		t.Fatal(err)
	}
	if err := instance.Close(); err != nil {
		t.Fatal(err)
	}
	for i, ctx := range held {
		if cleanup.ScopeOf(ctx) != scopes[i] {
			t.Fatal("identity changed after shutdown")
		}
		scopes[i].Defer(fault)
		checks++
	}
	if reports != checks {
		t.Fatalf("reports=%d want=%d", reports, checks)
	}
}

// Weak references observe reachability without machine-specific heap thresholds.
func TestHostAttemptRetainsOnlyContextDependencies(t *testing.T) {
	type payload struct{ bytes [65536]byte }
	var parentRef, reporterRef weak.Pointer[payload]
	func() {
		parent, reporter := &payload{}, &payload{}
		parentRef, reporterRef = weak.Make(parent), weak.Make(reporter)
		program, err := mustNewCompiler(t).Compile(t.Context(), source.NewAnonymous("RETURN HOLD()"))
		if err != nil {
			t.Fatal(err)
		}
		var retained runtime.CallContext
		vm, err := NewWith(program, WithCleanupErrorReporter(func(error) { goruntime.KeepAlive(reporter) }))
		if err != nil {
			t.Fatal(err)
		}
		env, err := NewEnvironment([]EnvironmentOption{WithFunction("HOLD", func(ctx runtime.CallContext, _ ...runtime.Value) (runtime.Value, error) {
			retained = ctx
			return runtime.Int(1), nil
		})})
		if err != nil {
			t.Fatal(err)
		}
		result, err := vm.Run(context.WithValue(context.Background(), routeKey{}, parent), env)
		if err != nil {
			t.Fatal(err)
		}
		vmRef, resultRef := weak.Make(vm), weak.Make(result)
		if err := result.Close(); err != nil {
			t.Fatal(err)
		}
		if err := vm.Close(); err != nil {
			t.Fatal(err)
		}
		vm = nil
		result = nil
		env = nil
		parent = nil
		goruntime.GC()
		if vmRef.Value() != nil || resultRef.Value() != nil {
			t.Fatal("retained context kept closed VM or result")
		}
		if parentRef.Value() == nil || reporterRef.Value() == nil {
			t.Fatal("retained context lost required dependency")
		}
		if retained.Value(routeKey{}) != parentRef.Value() {
			t.Fatal("parent value changed")
		}
		cleanup.ScopeOf(retained).Defer(errors.New("late"))
		goruntime.KeepAlive(retained)
	}()
	goruntime.GC()
	if parentRef.Value() != nil || reporterRef.Value() != nil {
		t.Fatal("released contexts retained dependencies")
	}
}
