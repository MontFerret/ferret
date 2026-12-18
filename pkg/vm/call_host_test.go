package vm

import (
	"context"
	"errors"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/vm/internal/mem"
)

func TestCallCachedHostFunctionChecksCancellationBeforeEveryArity(t *testing.T) {
	for argCount := 0; argCount <= 6; argCount++ {
		t.Run(runtime.NewInt(argCount).String(), func(t *testing.T) {
			calls := 0
			cacheFn := &mem.CachedHostFunction{
				Bound: true,
				FnV: func(runtime.CallContext, ...runtime.Value) (runtime.Value, error) {
					calls++
					return runtime.None, nil
				},
			}
			parentCtx, cancel := context.WithCancel(context.Background())
			ctx := runtime.NewDirectCallContext(parentCtx)
			cancel()
			reg := make([]runtime.Value, argCount+1)
			for idx := 1; idx < len(reg); idx++ {
				reg[idx] = runtime.NewInt(idx)
			}
			var route cleanupRoute
			route.resolve(ctx, nil)
			defer route.take()
			scratch := mem.NewScratch(0)

			out, err := callCachedHostFunction(
				&route,
				newExecutionCancellation(ctx),
				&callDescriptor{ArgStart: 1, ArgCount: argCount},
				cacheFn,
				reg,
				&scratch,
			)
			if !errors.Is(err, context.Canceled) {
				t.Fatalf("call error = %v, want context.Canceled", err)
			}
			if out != runtime.None {
				t.Fatalf("call result = %v, want None", out)
			}
			if len(route.slots) != 1 {
				t.Fatal("canceled dispatch issued a view")
			}
			if calls != 0 {
				t.Fatalf("host calls = %d, want 0", calls)
			}
		})
	}
}

func TestCallCachedHostFunction_VarargPreservesOrderAndCount(t *testing.T) {
	cases := []int{5, 6, 9}

	for _, argCount := range cases {
		t.Run(runtime.NewInt(argCount).String(), func(t *testing.T) {
			var seen []runtime.Value

			cacheFn := &mem.CachedHostFunction{
				Bound: true,
				FnV: func(_ runtime.CallContext, args ...runtime.Value) (runtime.Value, error) {
					seen = append([]runtime.Value(nil), args...)
					return runtime.NewInt(len(args)), nil
				},
			}

			reg := make([]runtime.Value, argCount+2)
			reg[0] = runtime.None
			for i := 0; i < argCount; i++ {
				reg[i+1] = runtime.NewInt(i + 1)
			}

			desc := &callDescriptor{
				DisplayName: "TEST",
				ArgStart:    1,
				ArgCount:    argCount,
			}

			var route cleanupRoute
			route.resolve(context.Background(), nil)
			defer route.take()
			scratch := mem.NewScratch(0)
			out, err := callCachedHostFunction(
				&route,
				newExecutionCancellation(context.Background()),
				desc,
				cacheFn,
				reg,
				&scratch,
			)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if got, want := out, runtime.NewInt(argCount); got != want {
				t.Fatalf("unexpected return value: got %v, want %v", got, want)
			}

			if got, want := len(seen), argCount; got != want {
				t.Fatalf("unexpected arg count: got %d, want %d", got, want)
			}

			for i := 0; i < argCount; i++ {
				if got, want := seen[i], runtime.NewInt(i+1); got != want {
					t.Fatalf("unexpected arg[%d]: got %v, want %v", i, got, want)
				}
			}
		})
	}
}

func TestCallCachedHostFunction_VarargArgsSliceMutationDoesNotMutateRegisters(t *testing.T) {
	cases := []int{5, 6, 9}

	for _, argCount := range cases {
		t.Run(runtime.NewInt(argCount).String(), func(t *testing.T) {
			cacheFn := &mem.CachedHostFunction{
				Bound: true,
				FnV: func(_ runtime.CallContext, args ...runtime.Value) (runtime.Value, error) {
					args[0] = runtime.NewInt(777)
					args[len(args)-1] = runtime.NewInt(999)
					return runtime.True, nil
				},
			}

			reg := make([]runtime.Value, argCount+2)
			reg[0] = runtime.None
			for i := 0; i < argCount; i++ {
				reg[i+1] = runtime.NewInt(i + 1)
			}

			desc := &callDescriptor{
				DisplayName: "TEST",
				ArgStart:    1,
				ArgCount:    argCount,
			}

			var route cleanupRoute
			route.resolve(context.Background(), nil)
			defer route.take()
			scratch := mem.NewScratch(0)
			_, err := callCachedHostFunction(
				&route,
				newExecutionCancellation(context.Background()),
				desc,
				cacheFn,
				reg,
				&scratch,
			)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			for i := 0; i < argCount; i++ {
				if got, want := reg[i+1], runtime.NewInt(i+1); got != want {
					t.Fatalf("register arg[%d] mutated: got %v, want %v", i, got, want)
				}
			}
		})
	}
}

func TestStageHostCallArgs_CopiesValuesIntoScratch(t *testing.T) {
	reg := []runtime.Value{
		runtime.None,
		runtime.NewInt(10),
		runtime.NewInt(20),
		runtime.NewInt(30),
		runtime.NewInt(40),
		runtime.NewInt(50),
	}

	scratch := mem.NewScratch(0)
	args := stageHostCallArgs(&scratch, reg, 1, 5)

	if got, want := len(args), 5; got != want {
		t.Fatalf("unexpected staged arg length: got %d, want %d", got, want)
	}

	if got, want := len(scratch.HostArgs), 5; got != want {
		t.Fatalf("unexpected scratch host args length: got %d, want %d", got, want)
	}

	for i := range args {
		if got, want := args[i], reg[i+1]; got != want {
			t.Fatalf("unexpected staged arg[%d]: got %v, want %v", i, got, want)
		}
	}

	args[0] = runtime.NewInt(777)
	args[len(args)-1] = runtime.NewInt(999)

	if got, want := reg[1], runtime.NewInt(10); got != want {
		t.Fatalf("expected source register 1 to remain unchanged: got %v, want %v", got, want)
	}

	if got, want := reg[5], runtime.NewInt(50); got != want {
		t.Fatalf("expected source register 5 to remain unchanged: got %v, want %v", got, want)
	}
}
