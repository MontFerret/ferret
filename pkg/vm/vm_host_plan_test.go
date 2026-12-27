package vm

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/bytecode"
	pkgdiagnostics "github.com/MontFerret/ferret/v2/pkg/diagnostics"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	vmdiagnostics "github.com/MontFerret/ferret/v2/pkg/vm/internal/diagnostics"
	"github.com/MontFerret/ferret/v2/pkg/vm/internal/mem"
)

func TestNewWith_InlinesHostCallIDs(t *testing.T) {
	program := newHostCallProgram(hostCallSpec{name: "F", args: []runtime.Value{runtime.NewInt(1)}})
	instance := mustNewVM(t, program)

	if len(instance.plan.hostCallDescriptors) == 0 {
		t.Fatal("expected host call warmup descriptors")
	}

	for i, binding := range instance.plan.hostCallDescriptors {
		if !binding.ID.InRange(len(instance.cache.HostFunctions)) {
			t.Fatalf("invalid binding id %d for pc %d", binding.ID, binding.PC)
		}

		if binding.PC < 0 || binding.PC >= len(instance.plan.instructions) {
			t.Fatalf("invalid callsite pc %d", binding.PC)
		}

		inst := instance.plan.instructions[binding.PC]
		if inst.Opcode != bytecode.OpHCall && inst.Opcode != bytecode.OpProtectedHCall {
			t.Fatalf("callsite pc %d does not point to host call opcode %d", binding.PC, inst.Opcode)
		}

		if got, want := inst.InlineSlot, i; got != want {
			t.Fatalf("unexpected inlined host id at pc %d: got %d, want %d", binding.PC, got, want)
		}
	}
}

func TestBuildExecPlanPreservesRegisterFactsAcrossDestructureAssertion(t *testing.T) {
	program := &bytecode.Program{
		ISAVersion: bytecode.Version,
		Registers:  1,
		Constants:  []runtime.Value{runtime.Int(0)},
		Functions: bytecode.Functions{
			Host: []bytecode.HostFunction{{Name: "F", ArgCount: 0}},
		},
		Bytecode: []bytecode.Instruction{
			bytecode.NewInstruction(bytecode.OpLoadConst, bytecode.NewRegister(0), bytecode.NewConstant(0)),
			bytecode.NewInstruction(bytecode.OpAssertDestructure, bytecode.NewRegister(0), bytecode.Operand(bytecode.DestructureModeObject)),
			bytecode.NewInstruction(bytecode.OpHCall, bytecode.NewRegister(0)),
			bytecode.NewInstruction(bytecode.OpReturn, bytecode.NewRegister(0)),
		},
	}

	plan, err := buildExecPlan(program)
	if err != nil {
		t.Fatalf("buildExecPlan() error: %v", err)
	}

	if got, want := len(plan.hostCallDescriptors), 1; got != want {
		t.Fatalf("host call descriptors = %d, want %d", got, want)
	}
}

func TestBuildExecPlanPreservesQualifiedHostName(t *testing.T) {
	program := newHostCallProgram(hostCallSpec{name: "DB::POSTGRES::QUERY"})

	plan, err := buildExecPlan(program)
	if err != nil {
		t.Fatalf("buildExecPlan() error: %v", err)
	}

	if got, want := plan.hostCallDescriptors[0].DisplayName, "DB::POSTGRES::QUERY"; got != want {
		t.Fatalf("host display name = %q, want %q", got, want)
	}
}

func TestStaticRegisterInvalidationSkipsLiteralSpread(t *testing.T) {
	for _, op := range []bytecode.Opcode{bytecode.OpArraySpread, bytecode.OpObjectSpread} {
		if !skipStaticRegisterInvalidation(op) {
			t.Fatalf("expected %s to preserve destination register facts", op)
		}
	}
}

func TestNewWith_HostCallIDsAreCompactAndOrdered(t *testing.T) {
	program := newHostCallProgram(
		hostCallSpec{name: "F", args: []runtime.Value{runtime.NewInt(1)}},
		hostCallSpec{name: "G", args: []runtime.Value{runtime.NewInt(2)}},
	)
	instance := mustNewVM(t, program)

	if got, want := len(instance.plan.hostCallDescriptors), 2; got != want {
		t.Fatalf("unexpected host binding count: got %d, want %d", got, want)
	}

	prevPC := -1
	for i, binding := range instance.plan.hostCallDescriptors {
		if got, want := binding.ID, bytecode.FunctionID(i); got != want {
			t.Fatalf("unexpected host binding id at index %d: got %d, want %d", i, got, want)
		}
	}

	used := make([]bool, len(instance.cache.HostFunctions))
	siteByPC := make(map[int]callDescriptor, len(instance.plan.hostCallDescriptors))
	for i, binding := range instance.plan.hostCallDescriptors {
		if binding.PC <= prevPC {
			t.Fatalf("host warmup pcs are not increasing: prev=%d, curr=%d", prevPC, binding.PC)
		}
		prevPC = binding.PC

		if !binding.ID.InRange(len(instance.cache.HostFunctions)) {
			t.Fatalf("invalid inlined host id at pc %d: %d", binding.PC, binding.ID)
		}

		used[binding.ID] = true
		siteByPC[binding.PC] = binding

		inst := instance.plan.instructions[binding.PC]
		if got, want := inst.InlineSlot, i; got != want {
			t.Fatalf("unexpected inlined host id at pc %d: got %d, want %d", binding.PC, got, want)
		}
	}

	for i, ok := range used {
		if !ok {
			t.Fatalf("host binding %d is never referenced by a callsite", i)
		}
	}

	hostCallsites := 0
	for pc, inst := range instance.plan.instructions {
		if inst.Opcode != bytecode.OpHCall && inst.Opcode != bytecode.OpProtectedHCall {
			continue
		}

		hostCallsites++

		if inst.InlineSlot < 0 || inst.InlineSlot >= len(instance.plan.hostCallDescriptors) {
			t.Fatalf("invalid inlined host id at pc %d: %d", pc, inst.InlineSlot)
		}

		site, ok := siteByPC[pc]
		if !ok {
			t.Fatalf("host callsite pc %d missing from warmup site metadata", pc)
		}

		if got, want := site.PC, pc; got != want {
			t.Fatalf("host descriptor mismatch at pc %d: got %d, want %d", pc, got, want)
		}
	}

	if got, want := hostCallsites, len(instance.plan.hostCallDescriptors); got != want {
		t.Fatalf("unexpected host callsite count: got %d, want %d", got, want)
	}
}

func TestNewWith_SharesHostBindingForRepeatedSignature(t *testing.T) {
	program := newHostCallProgram(
		hostCallSpec{name: "F", args: []runtime.Value{runtime.NewInt(1)}},
		hostCallSpec{name: "F", args: []runtime.Value{runtime.NewInt(2)}},
	)
	instance := mustNewVM(t, program)

	if got, want := len(instance.plan.hostCallDescriptors), 2; got != want {
		t.Fatalf("unexpected host binding count: got %d, want %d", got, want)
	}

	if got, want := len(instance.cache.HostFunctions), 1; got != want {
		t.Fatalf("unexpected host cache size: got %d, want %d", got, want)
	}

	firstID := instance.plan.hostCallDescriptors[0].ID
	secondID := instance.plan.hostCallDescriptors[1].ID
	if firstID != secondID {
		t.Fatalf("expected repeated signatures to share binding id, got %d and %d", firstID, secondID)
	}

	for i, binding := range instance.plan.hostCallDescriptors {
		inst := instance.plan.instructions[binding.PC]
		if got, want := inst.InlineSlot, i; got != want {
			t.Fatalf("unexpected inlined host id at pc %d: got %d, want %d", binding.PC, got, want)
		}
	}
}

func TestNewWith_AssignsDistinctBindingsAcrossBindClasses(t *testing.T) {
	program := newHostCallProgram(
		hostCallSpec{name: "F"},
		hostCallSpec{name: "F", args: []runtime.Value{runtime.NewInt(1)}},
	)
	instance := mustNewVM(t, program)

	if got, want := len(instance.plan.hostCallDescriptors), 2; got != want {
		t.Fatalf("unexpected host binding count: got %d, want %d", got, want)
	}

	firstID := instance.plan.hostCallDescriptors[0].ID
	secondID := instance.plan.hostCallDescriptors[1].ID
	if firstID == secondID {
		t.Fatalf("expected distinct binding ids for different bind classes, got %d", firstID)
	}
}

func TestNewWithRejectsOutOfRangeHostBindingID(t *testing.T) {
	program := newHostCallProgram(hostCallSpec{name: "F", args: []runtime.Value{runtime.NewInt(1)}})
	program.Constants[0] = runtime.NewInt(len(program.Functions.Host))

	_, err := NewWith(program)
	assertInitializationInvariant(t, err, "invalid host binding id")
}

func TestNewWithRejectsHostCallSignatureMismatch(t *testing.T) {
	program := newHostCallProgram(hostCallSpec{name: "F", args: []runtime.Value{runtime.NewInt(1)}})
	program.Functions.Host[0].ArgCount = 2

	_, err := NewWith(program)
	assertInitializationInvariant(t, err, "host call signature mismatch")
}

func assertInitializationInvariant(t *testing.T, err error, message string) {
	t.Helper()

	var initErrs *vmdiagnostics.InitializationErrorSet
	if !errors.As(err, &initErrs) || initErrs.Size() != 1 {
		t.Fatalf("expected one initialization error, got %v", err)
	}

	var invariantErr *vmdiagnostics.InvariantError
	if !errors.As(initErrs.First(), &invariantErr) || invariantErr.Message != message {
		t.Fatalf("expected invariant %q, got %v", message, initErrs.First())
	}
}

func TestWarmupHostCacheHitDoesNotAllocate(t *testing.T) {
	instance := mustNewVM(t, newHostCallProgram(hostCallSpec{name: "F"}))
	defer instance.Close()

	env := mustNewEnvironment(t, WithFunction("F", func(runtime.CallContext, ...runtime.Value) (runtime.Value, error) {
		return runtime.None, nil
	}))

	if err := ensureHostFunctionsBound(instance, env); err != nil {
		t.Fatal(err)
	}

	if instance.cache.FunctionsRef != env.Functions || !instance.cache.HostFunctions[0].Bound {
		t.Fatal("initial warmup did not cache the binding")
	}

	assertHostCacheHitDoesNotAllocate(t, instance, env)
}

func TestWarmupRejectsHostCacheSizeMismatch(t *testing.T) {
	program := newHostCallProgram(hostCallSpec{name: "F"})
	instance := mustNewVM(t, program)
	env := mustNewEnvironment(t, WithFunctionsRegistrar(func(fns runtime.FunctionDefs) {
		fns.A0().Add("F", func(runtime.CallContext) (runtime.Value, error) {
			return runtime.None, nil
		})
	}))

	result, err := instance.Run(context.Background(), env)
	if err != nil {
		t.Fatalf("initial run failed: %v", err)
	}
	_ = result.Close()

	instance.cache.HostFunctions = nil
	_, err = instance.Run(context.Background(), env)
	if err == nil || !strings.Contains(pkgdiagnostics.Format(err), "invalid host cache size") {
		t.Fatalf("expected invalid host cache size error, got %v", err)
	}

	// Replacing the invalid storage requires a fresh bind even for the same registry.
	instance.cache.HostFunctions = make([]mem.CachedHostFunction, len(program.Functions.Host))
	mustResultRootAndClose(t, mustRunResult(t, instance, env))
}

func TestWarmupRejectsTopLevelSentinelAsHostBindingID(t *testing.T) {
	program := newHostCallProgram(hostCallSpec{name: "F"})
	instance := mustNewVM(t, program)
	instance.plan.hostCallDescriptors[0].ID = bytecode.NoFunction

	env := mustNewEnvironment(t, WithFunctionsRegistrar(func(fns runtime.FunctionDefs) {
		fns.A0().Add("F", func(runtime.CallContext) (runtime.Value, error) {
			return runtime.None, nil
		})
	}))

	_, err := instance.Run(context.Background(), env)
	if err == nil || !strings.Contains(pkgdiagnostics.Format(err), "invalid host warmup slot") {
		t.Fatalf("expected invalid host warmup slot error, got %v", err)
	}
}

func TestRun_IgnoresInlineSlotForNonHostOpcodes(t *testing.T) {
	program := newHostCallProgram(hostCallSpec{name: "F", args: []runtime.Value{runtime.NewInt(1)}})
	instance := mustNewVM(t, program)

	nonHostPC := -1
	for pc, inst := range instance.plan.instructions {
		if inst.Opcode != bytecode.OpHCall && inst.Opcode != bytecode.OpProtectedHCall {
			nonHostPC = pc
			break
		}
	}

	if nonHostPC < 0 {
		t.Fatal("expected at least one non-host opcode")
	}

	instance.plan.instructions[nonHostPC].InlineSlot = 1 << 20

	env := mustNewEnvironment(t, WithFunction("F", func(_ runtime.CallContext, args ...runtime.Value) (runtime.Value, error) {
		return args[0], nil
	}))

	out, err := instance.Run(context.Background(), env)
	if err != nil {
		t.Fatalf("run failed: %v", err)
	}
	defer func() {
		_ = out.Close()
	}()

	assertRuntimeValueEquals(t, out.Root(), runtime.NewInt(1))
}

func TestRunReturnsUnresolvedFunctionWhenHostCacheEntryIsMissing(t *testing.T) {
	program := newHostCallProgram(hostCallSpec{name: "TEST", args: []runtime.Value{runtime.NewInt(1)}})
	instance := mustNewVM(t, program)

	env := mustNewEnvironment(t, WithFunction("TEST", func(ctx runtime.CallContext, args ...runtime.Value) (runtime.Value, error) {
		return runtime.True, nil
	}))

	if _, err := instance.Run(context.Background(), env); err != nil {
		t.Fatalf("first run failed: %v", err)
	}

	hostPC := instance.plan.hostCallDescriptors[0].PC
	hostID := instance.plan.instructions[hostPC].InlineSlot
	if hostID < 0 || hostID >= len(instance.cache.HostFunctions) {
		t.Fatalf("invalid host id at pc %d: %d", hostPC, hostID)
	}

	instance.cache.HostFunctions[hostID] = mem.CachedHostFunction{}
	instance.cache.HostFunctions[hostID].Bound = false

	_, err := instance.Run(context.Background(), env)
	rtErr := assertUnresolvedFunctionError(t, err)
	if rtErr.Message != "unresolved function" {
		t.Fatalf("expected unresolved function message, got %q", rtErr.Message)
	}
}

func TestWarmupRebindTouchesOnlyHostCallSlots(t *testing.T) {
	program := newHostCallProgram(hostCallSpec{name: "F"})
	instance := mustNewVM(t, program)

	if got, want := len(instance.plan.hostCallDescriptors), 1; got != want {
		t.Fatalf("unexpected host binding count: got %d, want %d", got, want)
	}

	hostID := instance.plan.hostCallDescriptors[0].ID
	if !hostID.InRange(len(instance.cache.HostFunctions)) {
		t.Fatalf("invalid host id %d", hostID)
	}

	sentinel := mem.CachedHostFunction{
		FnV: func(_ runtime.CallContext, _ ...runtime.Value) (runtime.Value, error) {
			return runtime.NewInt(77), nil
		},
	}
	instance.cache.HostFunctions[hostID] = sentinel
	instance.cache.HostFunctions[hostID].Bound = true

	envA := mustNewEnvironment(t, WithFunction("F", func(runtime.CallContext, ...runtime.Value) (runtime.Value, error) {
		return runtime.NewInt(1), nil
	}))
	envB := mustNewEnvironment(t,
		WithFunction("F", func(runtime.CallContext, ...runtime.Value) (runtime.Value, error) {
			return runtime.NewInt(2), nil
		}),
		WithFunction("G", func(runtime.CallContext, ...runtime.Value) (runtime.Value, error) {
			return runtime.NewInt(3), nil
		}),
	)

	outA, err := instance.Run(context.Background(), envA)
	if err != nil {
		t.Fatalf("first run failed: %v", err)
	}
	assertRuntimeValueEquals(t, mustResultRootAndClose(t, outA), runtime.NewInt(1))

	outB, err := instance.Run(context.Background(), envB)
	if err != nil {
		t.Fatalf("second run failed: %v", err)
	}
	assertRuntimeValueEquals(t, mustResultRootAndClose(t, outB), runtime.NewInt(2))

	if !instance.cache.HostFunctions[hostID].Bound {
		t.Fatal("expected host call slot to be rebound")
	}
}

func TestWarmupPreservesFunctionsRefAcrossFailedAndRecoveredRuns(t *testing.T) {
	program := newHostCallProgram(hostCallSpec{name: "F"})
	instance := mustNewVM(t, program)

	hostID := instance.plan.hostCallDescriptors[0].ID
	validEnv := mustNewEnvironment(t, WithFunctionsRegistrar(func(fns runtime.FunctionDefs) {
		fns.A0().Add("F", func(runtime.CallContext) (runtime.Value, error) {
			return runtime.NewInt(7), nil
		})
	}))
	missingEnv := NewDefaultEnvironment()
	recoveredEnv := mustNewEnvironment(t, WithFunctionsRegistrar(func(fns runtime.FunctionDefs) {
		fns.A0().Add("F", func(runtime.CallContext) (runtime.Value, error) {
			return runtime.NewInt(9), nil
		})
	}))

	out, err := instance.Run(context.Background(), validEnv)
	if err != nil {
		t.Fatalf("initial run failed: %v", err)
	}
	assertRuntimeValueEquals(t, mustResultRootAndClose(t, out), runtime.NewInt(7))

	if instance.cache.FunctionsRef != validEnv.Functions {
		t.Fatal("expected FunctionsRef to track the successful environment")
	}

	assertUnresolvedFunctionError(t, func() error {
		_, err := instance.Run(context.Background(), missingEnv)
		return err
	}())
	if instance.cache.FunctionsRef != validEnv.Functions {
		t.Fatal("expected failed warmup to preserve the last successful FunctionsRef")
	}
	if instance.cache.HostFunctions[hostID].Bound {
		t.Fatal("expected failed binding to clear the unresolved host slot")
	}

	out, err = instance.Run(context.Background(), recoveredEnv)
	if err != nil {
		t.Fatalf("recovery run failed: %v", err)
	}
	assertRuntimeValueEquals(t, mustResultRootAndClose(t, out), runtime.NewInt(9))

	if instance.cache.FunctionsRef != recoveredEnv.Functions {
		t.Fatal("expected recovery run to install the recovered FunctionsRef")
	}
	if !instance.cache.HostFunctions[hostID].Bound {
		t.Fatal("expected host slot to be rebound after recovery")
	}
}

func TestWarmupRebindsOriginalRegistryAfterPartialFailure(t *testing.T) {
	for _, level := range optimizationLevels {
		t.Run(level.String(), func(t *testing.T) {
			// G must bind during warmup even when only F executes.
			program := mustCompileAt(t, level, "RETURN @flag ? F() : G()")
			instance := mustNewVM(t, program)
			defer instance.Close()

			var callsA, callsB int
			envA := mustNewEnvironment(t,
				WithParam("flag", runtime.True),
				WithFunction("F", func(runtime.CallContext, ...runtime.Value) (runtime.Value, error) {
					callsA++

					return runtime.Int(1), nil
				}),
				WithFunction("G", func(runtime.CallContext, ...runtime.Value) (runtime.Value, error) {
					return runtime.Int(2), nil
				}),
			)
			envB := mustNewEnvironment(t,
				WithParam("flag", runtime.True),
				WithFunction("F", func(runtime.CallContext, ...runtime.Value) (runtime.Value, error) {
					callsB++

					return runtime.Int(20), nil
				}),
			)

			first := mustResultRootAndClose(t, mustRunResult(t, instance, envA))
			assertRuntimeValueEquals(t, first, runtime.Int(1))

			result, err := instance.Run(t.Context(), envB)
			assertUnresolvedFunctionError(t, err)
			if result != nil || callsA != 1 || callsB != 0 {
				t.Fatalf("failed bind returned %v, F calls A=%d B=%d", result, callsA, callsB)
			}

			again := mustResultRootAndClose(t, mustRunResult(t, instance, envA))
			if again != runtime.Int(1) || callsA != 2 || callsB != 0 {
				t.Fatalf("A after failed B returned %v, F calls A=%d B=%d", again, callsA, callsB)
			}

			envA.Params["flag"] = runtime.False
			other := mustResultRootAndClose(t, mustRunResult(t, instance, envA))
			assertRuntimeValueEquals(t, other, runtime.Int(2))
			assertHostCacheHitDoesNotAllocate(t, instance, envA)
		})
	}
}

func TestWarmupNilRegistryAfterFailedInitialBind(t *testing.T) {
	program := newHostCallProgram(hostCallSpec{name: "F"}, hostCallSpec{name: "G"})
	instance := mustNewVM(t, program, WithPanicPolicy(PanicPropagate))
	defer instance.Close()

	calls := 0
	incomplete := mustNewEnvironment(t, WithFunction("F", func(runtime.CallContext, ...runtime.Value) (runtime.Value, error) {
		calls++

		return runtime.Int(20), nil
	}))

	_, err := instance.Run(t.Context(), incomplete)
	assertUnresolvedFunctionError(t, err)

	// A nil registry must not match the zero-value reference and run F.
	result, err := instance.Run(t.Context(), &Environment{})
	if result != nil || !errors.Is(err, ErrUnresolvedFunction) || calls != 0 {
		t.Fatalf("run without a registry returned %v, error %v, F calls=%d", result, err, calls)
	}
}

func TestWarmupRebindReplacesCachedFunctionShapeForCurrentEnvironment(t *testing.T) {
	program := newHostCallProgram(hostCallSpec{name: "F", args: []runtime.Value{runtime.NewInt(1), runtime.NewInt(2)}})
	instance := mustNewVM(t, program)

	hostID := instance.plan.hostCallDescriptors[0].ID
	envA2 := mustNewEnvironment(t, WithFunctionsRegistrar(func(fns runtime.FunctionDefs) {
		fns.A2().Add("F", func(runtime.CallContext, runtime.Value, runtime.Value) (runtime.Value, error) {
			return runtime.NewInt(12), nil
		})
	}))
	envVar := mustNewEnvironment(t, WithFunction("F", func(runtime.CallContext, ...runtime.Value) (runtime.Value, error) {
		return runtime.NewInt(102), nil
	}))
	envA2Again := mustNewEnvironment(t, WithFunctionsRegistrar(func(fns runtime.FunctionDefs) {
		fns.A2().Add("F", func(runtime.CallContext, runtime.Value, runtime.Value) (runtime.Value, error) {
			return runtime.NewInt(22), nil
		})
	}))

	out, err := instance.Run(context.Background(), envA2)
	if err != nil {
		t.Fatalf("fixed-arity run failed: %v", err)
	}
	assertRuntimeValueEquals(t, mustResultRootAndClose(t, out), runtime.NewInt(12))

	slot := instance.cache.HostFunctions[hostID]
	if slot.Fn2 == nil || slot.FnV != nil {
		t.Fatalf("expected host slot to be specialized as Fn2 after fixed-arity bind: %+v", slot)
	}

	out, err = instance.Run(context.Background(), envVar)
	if err != nil {
		t.Fatalf("vararg run failed: %v", err)
	}
	assertRuntimeValueEquals(t, mustResultRootAndClose(t, out), runtime.NewInt(102))

	slot = instance.cache.HostFunctions[hostID]
	if slot.Fn2 != nil || slot.FnV == nil {
		t.Fatalf("expected host slot to be rebound as FnV after vararg bind: %+v", slot)
	}

	out, err = instance.Run(context.Background(), envA2Again)
	if err != nil {
		t.Fatalf("second fixed-arity run failed: %v", err)
	}
	assertRuntimeValueEquals(t, mustResultRootAndClose(t, out), runtime.NewInt(22))

	slot = instance.cache.HostFunctions[hostID]
	if slot.Fn2 == nil || slot.FnV != nil {
		t.Fatalf("expected host slot to switch back to Fn2 after rebind: %+v", slot)
	}
}

func TestWarmupPartialFailureLeavesMissingSlotsUnboundUntilRecovery(t *testing.T) {
	program := newHostCallProgram(
		hostCallSpec{name: "F"},
		hostCallSpec{name: "G"},
		hostCallSpec{name: "F"},
	)
	instance := mustNewVM(t, program)

	envAll := mustNewEnvironment(t, WithFunctionsRegistrar(func(fns runtime.FunctionDefs) {
		fns.A0().Add("F", func(runtime.CallContext) (runtime.Value, error) {
			return runtime.NewInt(1), nil
		})
		fns.A0().Add("G", func(runtime.CallContext) (runtime.Value, error) {
			return runtime.NewInt(2), nil
		})
	}))
	missingEnv := mustNewEnvironment(t, WithFunctionsRegistrar(func(fns runtime.FunctionDefs) {
		fns.A0().Add("F", func(runtime.CallContext) (runtime.Value, error) {
			return runtime.NewInt(20), nil
		})
	}))
	recoveredEnv := mustNewEnvironment(t, WithFunctionsRegistrar(func(fns runtime.FunctionDefs) {
		fns.A0().Add("F", func(runtime.CallContext) (runtime.Value, error) {
			return runtime.NewInt(30), nil
		})
		fns.A0().Add("G", func(runtime.CallContext) (runtime.Value, error) {
			return runtime.NewInt(40), nil
		})
	}))

	if _, err := instance.Run(context.Background(), envAll); err != nil {
		t.Fatalf("initial multi-callsite run failed: %v", err)
	}
	if instance.cache.FunctionsRef != envAll.Functions {
		t.Fatal("expected FunctionsRef to track the successful multi-callsite environment")
	}

	assertUnresolvedFunctionError(t, func() error {
		_, err := instance.Run(context.Background(), missingEnv)
		return err
	}())
	if instance.cache.FunctionsRef != envAll.Functions {
		t.Fatal("expected failed multi-callsite warmup to preserve the last successful FunctionsRef")
	}

	for _, descriptor := range instance.plan.hostCallDescriptors {
		cached := instance.cache.HostFunctions[descriptor.ID]
		switch descriptor.DisplayName {
		case "F":
			if !cached.Bound {
				t.Fatalf("expected F slot %d to remain bound during partial warmup failure", descriptor.ID)
			}
		case "G":
			if cached.Bound {
				t.Fatalf("expected missing G slot %d to remain unbound after failed warmup", descriptor.ID)
			}
		}
	}

	if _, err := instance.Run(context.Background(), recoveredEnv); err != nil {
		t.Fatalf("recovery multi-callsite run failed: %v", err)
	}
	if instance.cache.FunctionsRef != recoveredEnv.Functions {
		t.Fatal("expected recovery run to install the recovered multi-callsite FunctionsRef")
	}

	for _, descriptor := range instance.plan.hostCallDescriptors {
		if !instance.cache.HostFunctions[descriptor.ID].Bound {
			t.Fatalf("expected host slot %d (%s) to be rebound after recovery", descriptor.ID, descriptor.DisplayName)
		}
	}
}

func assertHostCacheHitDoesNotAllocate(t *testing.T, instance *VM, env *Environment) {
	t.Helper()

	allocs := testing.AllocsPerRun(100, func() {
		if err := ensureHostFunctionsBound(instance, env); err != nil {
			t.Fatal(err)
		}
	})
	if allocs != 0 {
		t.Fatalf("cached host binding allocations per run = %.0f, want 0", allocs)
	}
}
