package vm

import (
	"context"
	"errors"
	"fmt"
	"os"
	goruntime "runtime"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/compiler"
	"github.com/MontFerret/ferret/v2/pkg/internal/cleanup"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/source"
)

func TestHostLifecycleRetentionEvidence(t *testing.T) {
	if os.Getenv("FERRET_RETENTION_EVIDENCE") != "1" {
		t.Skip("dedicated post-GC lifecycle experiment")
	}
	for _, mode := range []string{"pool", "debugger", "failures"} {
		for _, count := range []int{1000, 10000, 100000} {
			t.Run(fmt.Sprintf("%s/%d", mode, count), func(t *testing.T) {
				options := []compiler.Option{compiler.WithOptimizationLevel(compiler.None)}
				query := "RETURN HOLD()"
				if mode == "debugger" {
					options = append(options, compiler.WithDebugInfo())
					query = fmt.Sprintf("FOR i IN 1..%d RETURN HOLD()", count)
				}
				program, err := mustNewCompiler(t, options...).Compile(t.Context(), source.NewAnonymous(query))
				if err != nil {
					t.Fatal(err)
				}
				var held [16]runtime.CallContext
				calls := 0
				fault := errors.New("physical cleanup occurrence")
				env, err := NewEnvironment([]EnvironmentOption{WithFunction("HOLD", func(ctx runtime.CallContext, _ ...runtime.Value) (runtime.Value, error) {
					if calls < len(held) {
						held[calls] = ctx
					}
					calls++
					if mode == "failures" {
						cleanup.Unwinding(ctx, fault)
					}
					return runtime.Int(1), nil
				})})
				if err != nil {
					t.Fatal(err)
				}
				pool := NewPool(program, 1)
				var before, allocated, live, released goruntime.MemStats
				goruntime.GC()
				goruntime.ReadMemStats(&before)
				if mode == "debugger" {
					vm, e := pool.Acquire()
					if e != nil {
						t.Fatal(e)
					}
					debug, e := NewDebugExecution(vm, env)
					if e != nil {
						t.Fatal(e)
					}
					event, e := debug.Start(context.Background())
					if e != nil {
						t.Fatal(e)
					}
					for event.Reason != DebugStopCompleted {
						event, e = debug.Resume(context.Background(), DebugResumeStepIn, nil, nil)
						if e != nil || event.Error != nil {
							t.Fatalf("debug=%v event=%v", e, event)
						}
					}
					if e = event.Result.Close(); e != nil {
						t.Fatal(e)
					}
					if e = debug.Close(); e != nil {
						t.Fatal(e)
					}
					pool.Release(vm)
				} else {
					for range count {
						vm, e := pool.Acquire()
						if e != nil {
							t.Fatal(e)
						}
						result, e := vm.Run(context.Background(), env)
						if e != nil {
							t.Fatal(e)
						}
						e = result.Close()
						if mode == "failures" {
							if !errors.Is(e, fault) {
								t.Fatalf("cleanup=%v", e)
							}
						} else if e != nil {
							t.Fatal(e)
						}
						pool.Release(vm)
					}
				}
				if err := pool.Close(); err != nil {
					t.Fatal(err)
				}
				if calls != count {
					t.Fatalf("calls=%d want=%d", calls, count)
				}
				goruntime.ReadMemStats(&allocated)
				goruntime.GC()
				goruntime.ReadMemStats(&live)
				goruntime.KeepAlive(held)
				clear(held[:])
				goruntime.GC()
				goruntime.ReadMemStats(&released)
				t.Logf("allocated=%d live_delta=%d released_delta=%d", allocated.TotalAlloc-before.TotalAlloc, int64(live.HeapAlloc)-int64(before.HeapAlloc), int64(released.HeapAlloc)-int64(before.HeapAlloc))
			})
		}
	}
}
