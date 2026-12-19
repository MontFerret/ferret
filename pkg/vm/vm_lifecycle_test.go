package vm

import (
	"context"
	"errors"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/bytecode"
	"github.com/MontFerret/ferret/v2/pkg/compiler"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/sdk"
	"github.com/MontFerret/ferret/v2/pkg/vm/internal/frame"
	"github.com/MontFerret/ferret/v2/pkg/vm/internal/mem"
)

// ━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━
// Alias Behavior Tests
// ━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━

func TestLifecycle_SameCloserInMultipleRegisters(t *testing.T) {
	instance := mustNewVM(t, &bytecode.Program{
		ISAVersion: bytecode.Version,
		Registers:  3,
	})

	state := mustAcquireRunState(t, instance)
	defer state.endRun()

	shared := newTrackingCloser("shared")

	// Store same closer in multiple registers
	state.writeProducedRegister(bytecode.NewRegister(0), shared)
	state.copyRegister(bytecode.NewRegister(1), bytecode.NewRegister(0))
	state.copyRegister(bytecode.NewRegister(2), bytecode.NewRegister(0))

	if !state.owned.Owns(shared) {
		t.Fatal("expected VM to own shared closer")
	}

	// Clear one alias - closer should remain alive
	state.clearRegister(bytecode.NewRegister(0))

	if !state.owned.Owns(shared) {
		t.Fatal("expected VM to still own closer after clearing one of three aliases")
	}

	if got := countDeferredClosers(&state.deferred); got != 0 {
		t.Fatalf("expected no deferred cleanup with live aliases, got %d", got)
	}

	if got := shared.closed; got != 0 {
		t.Fatalf("expected closer to remain open with live aliases, got %d closes", got)
	}

	// Clear second alias
	state.clearRegister(bytecode.NewRegister(1))

	if !state.owned.Owns(shared) {
		t.Fatal("expected VM to still own closer after clearing two of three aliases")
	}

	// Clear final alias - should trigger deferred cleanup
	state.clearRegister(bytecode.NewRegister(2))

	if state.owned.Owns(shared) {
		t.Fatal("expected ownership to end after clearing final alias")
	}

	if got := countDeferredClosers(&state.deferred); got != 1 {
		t.Fatalf("expected deferred cleanup after clearing final alias, got %d", got)
	}

	if got := shared.closed; got != 0 {
		t.Fatalf("expected closer to remain deferred until explicit cleanup, got %d closes", got)
	}
}

func TestLifecycle_OverwriteOneAliasKeepsOthersAlive(t *testing.T) {
	instance := mustNewVM(t, &bytecode.Program{
		ISAVersion: bytecode.Version,
		Registers:  3,
	})

	state := mustAcquireRunState(t, instance)
	defer state.endRun()

	shared := newTrackingCloser("shared")
	replacement := newTrackingCloser("replacement")

	// Create multiple aliases
	state.writeProducedRegister(bytecode.NewRegister(0), shared)
	state.copyRegister(bytecode.NewRegister(1), bytecode.NewRegister(0))
	state.copyRegister(bytecode.NewRegister(2), bytecode.NewRegister(0))

	// Overwrite one alias with different value
	state.writeProducedRegister(bytecode.NewRegister(1), replacement)

	if !state.owned.Owns(shared) {
		t.Fatal("expected shared closer to remain owned after overwriting one alias")
	}

	if !state.owned.Owns(replacement) {
		t.Fatal("expected replacement closer to be owned")
	}

	if got := shared.closed; got != 0 {
		t.Fatalf("expected shared closer to remain open, got %d closes", got)
	}

	if got := countDeferredClosers(&state.deferred); got != 0 {
		t.Fatalf("expected no deferred cleanup with live aliases, got %d", got)
	}
}

func TestLifecycle_OverwriteLastAliasTriggersDeferred(t *testing.T) {
	instance := mustNewVM(t, &bytecode.Program{
		ISAVersion: bytecode.Version,
		Registers:  2,
	})

	state := mustAcquireRunState(t, instance)
	defer state.endRun()

	original := newTrackingCloser("original")
	replacement := newTrackingCloser("replacement")

	// Single alias
	state.writeProducedRegister(bytecode.NewRegister(0), original)

	// Overwrite it
	state.writeProducedRegister(bytecode.NewRegister(1), replacement)
	state.writeBorrowedRegister(bytecode.NewRegister(0), runtime.None)

	if state.owned.Owns(original) {
		t.Fatal("expected original closer ownership to end after overwriting final alias")
	}

	if got := countDeferredClosers(&state.deferred); got != 1 {
		t.Fatalf("expected deferred cleanup for original, got %d", got)
	}

	if got := original.closed; got != 0 {
		t.Fatalf("expected original to be deferred not closed, got %d closes", got)
	}
}

func TestLifecycle_AliasesAcrossFrameBoundaries(t *testing.T) {
	instance := mustNewVM(t, &bytecode.Program{
		ISAVersion: bytecode.Version,
		Registers:  3,
	})

	state := mustAcquireRunState(t, instance)

	callerResource := newTrackingCloser("caller-owned")
	calleeResource := newTrackingCloser("callee-owned")

	// Caller frame owns one resource
	callerRegs := mem.NewRegisterFile(2)
	callerRegs[0] = callerResource
	callerOwned := mem.OwnedResources{}
	callerOwned.Track(callerResource)
	callerAliases := mem.AliasTracker{}
	if key, _, ok := mem.ResourceKeyOf(callerResource); ok {
		callerAliases.Inc(key)
	}

	// Callee frame has passed-in arg (not owned) and its own resource
	state.registers[0] = callerResource // borrowed arg
	state.writeProducedRegister(bytecode.NewRegister(1), calleeResource)
	state.writeProducedRegister(bytecode.NewRegister(2), calleeResource)

	state.frames.Push(frame.CallFrame{
		ReturnPC:        10,
		ReturnDest:      bytecode.NewRegister(1),
		CallerRegisters: callerRegs,
		OwnedResources:  callerOwned,
		Aliases:         callerAliases,
	})

	// Clear one of callee's resource aliases
	state.clearRegister(bytecode.NewRegister(1))

	// Callee still owns its resource (has another alias)
	if !state.owned.Owns(calleeResource) {
		t.Fatal("expected callee frame to still own its resource (has another alias)")
	}

	// Clear second alias
	state.clearRegister(bytecode.NewRegister(2))

	// Callee loses ownership of its resource
	if state.owned.Owns(calleeResource) {
		t.Fatal("expected callee frame ownership to end after clearing final alias")
	}

	if got := countDeferredClosers(&state.deferred); got != 1 {
		t.Fatalf("expected deferred cleanup for callee resource, got %d", got)
	}

	// Return to caller
	if ok := state.returnToCaller(runtime.True); !ok {
		t.Fatal("expected return to caller to succeed")
	}

	// Caller still owns its resource
	if !state.owned.Owns(callerResource) {
		t.Fatal("expected caller to still own its resource after callee return")
	}

	// Callee's resource should be deferred but not yet closed
	if got := calleeResource.closed; got != 0 {
		t.Fatalf("expected callee resource to be deferred not closed, got %d closes", got)
	}

	if got := callerResource.closed; got != 0 {
		t.Fatalf("expected caller resource to remain open, got %d closes", got)
	}

	// Deferred cleanup happens at endRun
	state.endRun()

	if got := calleeResource.closed; got != 1 {
		t.Fatalf("expected callee resource to close at run end, got %d closes", got)
	}

	if got := callerResource.closed; got != 1 {
		t.Fatalf("expected caller resource to close at run end, got %d closes", got)
	}
}

// ━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━
// Explicit Close Tests
// ━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━

func TestLifecycle_ExplicitCloseOneAliasLeavesOtherStale(t *testing.T) {
	program := &bytecode.Program{
		ISAVersion: bytecode.Version,
		Registers:  3,
		Bytecode: []bytecode.Instruction{
			bytecode.NewInstruction(bytecode.OpLoadConst, bytecode.NewRegister(0), bytecode.NewConstant(0)),
			bytecode.NewInstruction(bytecode.OpHCall, bytecode.NewRegister(0)),
			bytecode.NewInstruction(bytecode.OpMove, bytecode.NewRegister(1), bytecode.NewRegister(0)),
			bytecode.NewInstruction(bytecode.OpMove, bytecode.NewRegister(2), bytecode.NewRegister(0)),
			bytecode.NewInstruction(bytecode.OpClose, bytecode.NewRegister(0)),
			bytecode.NewInstruction(bytecode.OpReturn, bytecode.NewRegister(1)),
		},
		Constants: []runtime.Value{
			runtime.NewString("MAKE"),
		},
	}
	bindZeroArgHostCalls(program, "MAKE")

	instance := mustNewVM(t, program)
	value := newTrackingCloser("explicit-close")
	env := mustNewEnvironment(t, WithFunction("MAKE", func(context.Context, ...runtime.Value) (runtime.Value, error) {
		return value, nil
	}))

	result := mustRunResult(t, instance, env)

	// Explicit close happened during run
	if got := value.closed; got != 1 {
		t.Fatalf("expected explicit close to happen once, got %d closes", got)
	}

	// Stale aliases should be ignored
	if err := result.Close(); err != nil {
		t.Fatalf("expected result close to succeed, got %v", err)
	}

	// No second close
	if got := value.closed; got != 1 {
		t.Fatalf("expected stale alias not to trigger second close, got %d closes", got)
	}
}

func TestLifecycle_ExplicitCloseRemovesOwnership(t *testing.T) {
	instance := mustNewVM(t, &bytecode.Program{
		ISAVersion: bytecode.Version,
		Registers:  2,
	})

	state := mustAcquireRunState(t, instance)
	defer state.endRun()

	closer := newTrackingCloser("explicit")

	state.writeProducedRegister(bytecode.NewRegister(0), closer)
	state.copyRegister(bytecode.NewRegister(1), bytecode.NewRegister(0))

	if !state.owned.Owns(closer) {
		t.Fatal("expected VM to own closer before explicit close")
	}

	// Simulate OpClose
	released, ok := state.owned.Release(closer)
	if !ok {
		t.Fatal("expected release to succeed")
	}

	if err := released.Close(); err != nil {
		t.Fatalf("expected explicit close to succeed, got %v", err)
	}

	if got := closer.closed; got != 1 {
		t.Fatalf("expected closer to close once, got %d", got)
	}

	// Ownership is removed
	if state.owned.Owns(closer) {
		t.Fatal("expected ownership to be removed after explicit close")
	}

	// Clearing stale aliases should not schedule deferred cleanup
	state.clearRegister(bytecode.NewRegister(0))
	state.clearRegister(bytecode.NewRegister(1))

	if got := countDeferredClosers(&state.deferred); got != 0 {
		t.Fatalf("expected no deferred cleanup for already-closed resource, got %d", got)
	}

	// No second close
	if got := closer.closed; got != 1 {
		t.Fatalf("expected closer to remain closed exactly once, got %d", got)
	}
}

// ━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━
// Param Borrowing Tests
// ━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━

func TestLifecycle_MissingParamDoesNotCloseBorrowedParamResource(t *testing.T) {
	program := &bytecode.Program{
		ISAVersion: bytecode.Version,
		Registers:  1,
		Params:     []string{"foo", "bar"},
		Bytecode: []bytecode.Instruction{
			bytecode.NewInstruction(bytecode.OpLoadParam, bytecode.NewRegister(0), bytecode.Operand(2)),
			bytecode.NewInstruction(bytecode.OpReturn, bytecode.NewRegister(0)),
		},
	}
	instance := mustNewVM(t, program)
	param := newTrackingCloser("borrowed-param")
	env := NewDefaultEnvironment()
	env.Params["foo"] = param

	_, err := instance.Run(context.Background(), env)
	if !errors.Is(err, ErrMissedParam) {
		t.Fatalf("expected missing param error, got %v", err)
	}

	if got := param.closed; got != 0 {
		t.Fatalf("expected borrowed param to remain open after missing param failure, got %d closes", got)
	}
}

func TestLifecycle_ReturnedParamResourceIsNotClosedByResult(t *testing.T) {
	program := &bytecode.Program{
		ISAVersion: bytecode.Version,
		Registers:  1,
		Params:     []string{"foo"},
		Bytecode: []bytecode.Instruction{
			bytecode.NewInstruction(bytecode.OpLoadParam, bytecode.NewRegister(0), bytecode.Operand(1)),
			bytecode.NewInstruction(bytecode.OpReturn, bytecode.NewRegister(0)),
		},
	}
	instance := mustNewVM(t, program)
	param := newTrackingCloser("borrowed-param")
	env := NewDefaultEnvironment()
	env.Params["foo"] = param

	result := mustRunResult(t, instance, env)

	if got := result.Root(); got != param {
		t.Fatalf("expected returned root to be the borrowed param, got %v", got)
	}

	if err := result.Close(); err != nil {
		t.Fatalf("expected result close to succeed, got %v", err)
	}

	if got := param.closed; got != 0 {
		t.Fatalf("expected borrowed param to remain open after result close, got %d closes", got)
	}
}

func TestLifecycle_LoadParamOverwritesOwnedRegisterWithoutOwningParam(t *testing.T) {
	program := &bytecode.Program{
		ISAVersion: bytecode.Version,
		Registers:  2,
		Params:     []string{"foo"},
		Bytecode: []bytecode.Instruction{
			bytecode.NewInstruction(bytecode.OpLoadConst, bytecode.NewRegister(0), bytecode.NewConstant(0)),
			bytecode.NewInstruction(bytecode.OpHCall, bytecode.NewRegister(0)),
			bytecode.NewInstruction(bytecode.OpLoadParam, bytecode.NewRegister(0), bytecode.Operand(1)),
			bytecode.NewInstruction(bytecode.OpLoadZero, bytecode.NewRegister(1)),
			bytecode.NewInstruction(bytecode.OpReturn, bytecode.NewRegister(1)),
		},
		Constants: []runtime.Value{
			runtime.NewString("MAKE"),
		},
	}
	bindZeroArgHostCalls(program, "MAKE")

	instance := mustNewVM(t, program)
	owned := newTrackingCloser("owned")
	param := newTrackingCloser("borrowed-param")
	env := mustNewEnvironment(t,
		WithFunction("MAKE", func(context.Context, ...runtime.Value) (runtime.Value, error) {
			return owned, nil
		}),
		WithParam("foo", param),
	)

	result := mustRunResult(t, instance, env)
	if err := result.Close(); err != nil {
		t.Fatalf("expected result close to succeed, got %v", err)
	}

	if got := owned.closed; got != 1 {
		t.Fatalf("expected overwritten owned value to close once, got %d closes", got)
	}

	if got := param.closed; got != 0 {
		t.Fatalf("expected loaded param to remain borrowed, got %d closes", got)
	}
}

// ━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━
// Transfer Behavior Tests
// ━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━

func TestLifecycle_ReturnedOwnedResourceNotClosedByFrameEnd(t *testing.T) {
	program := &bytecode.Program{
		ISAVersion: bytecode.Version,
		Registers:  1,
		Bytecode: []bytecode.Instruction{
			bytecode.NewInstruction(bytecode.OpLoadConst, bytecode.NewRegister(0), bytecode.NewConstant(0)),
			bytecode.NewInstruction(bytecode.OpHCall, bytecode.NewRegister(0)),
			bytecode.NewInstruction(bytecode.OpReturn, bytecode.NewRegister(0)),
		},
		Constants: []runtime.Value{
			runtime.NewString("MAKE"),
		},
	}
	bindZeroArgHostCalls(program, "MAKE")

	instance := mustNewVM(t, program)
	resource := newTrackingCloser("returned")
	env := mustNewEnvironment(t, WithFunction("MAKE", func(context.Context, ...runtime.Value) (runtime.Value, error) {
		return resource, nil
	}))

	result := mustRunResult(t, instance, env)

	// Frame ended, but resource is not closed (transferred to Result)
	if got := resource.closed; got != 0 {
		t.Fatalf("expected returned resource to remain open after frame end, got %d closes", got)
	}

	if got := result.Root(); got != resource {
		t.Fatalf("expected result root to be returned resource, got %v", got)
	}
}

func TestLifecycle_ReturnedOwnedResourceClosedByResultClose(t *testing.T) {
	program := &bytecode.Program{
		ISAVersion: bytecode.Version,
		Registers:  1,
		Bytecode: []bytecode.Instruction{
			bytecode.NewInstruction(bytecode.OpLoadConst, bytecode.NewRegister(0), bytecode.NewConstant(0)),
			bytecode.NewInstruction(bytecode.OpHCall, bytecode.NewRegister(0)),
			bytecode.NewInstruction(bytecode.OpReturn, bytecode.NewRegister(0)),
		},
		Constants: []runtime.Value{
			runtime.NewString("MAKE"),
		},
	}
	bindZeroArgHostCalls(program, "MAKE")

	instance := mustNewVM(t, program)
	resource := newTrackingCloser("returned")
	env := mustNewEnvironment(t, WithFunction("MAKE", func(context.Context, ...runtime.Value) (runtime.Value, error) {
		return resource, nil
	}))

	result := mustRunResult(t, instance, env)

	if got := resource.closed; got != 0 {
		t.Fatalf("expected returned resource to remain open before result close, got %d closes", got)
	}

	// Result.Close() should close the transferred resource
	if err := result.Close(); err != nil {
		t.Fatalf("expected result close to succeed, got %v", err)
	}

	if got := resource.closed; got != 1 {
		t.Fatalf("expected Result.Close() to close returned resource once, got %d closes", got)
	}
}

func TestLifecycle_TransferWithMultipleAliases(t *testing.T) {
	instance := mustNewVM(t, &bytecode.Program{
		ISAVersion: bytecode.Version,
		Registers:  3,
	})

	state := mustAcquireRunState(t, instance)

	shared := newTrackingCloser("shared")

	// Create multiple aliases in callee
	activeRegs := mem.NewRegisterFile(3)
	activeRegs[0] = shared
	activeRegs[1] = shared
	activeRegs[2] = shared
	state.registers = activeRegs
	state.owned.Track(shared)

	state.frames.Push(frame.CallFrame{
		ReturnPC:        5,
		ReturnDest:      bytecode.NewRegister(0),
		CallerRegisters: mem.NewRegisterFile(1),
	})

	// Return one alias
	if ok := state.returnToCaller(shared); !ok {
		t.Fatal("expected return to caller to succeed")
	}

	// Transferred to caller, should not be closed during cleanup
	if got := shared.closed; got != 0 {
		t.Fatalf("expected transferred resource to remain open, got %d closes", got)
	}

	if !state.owned.Owns(shared) {
		t.Fatal("expected caller to own transferred resource")
	}

	// End run should close it
	state.endRun()

	if got := shared.closed; got != 1 {
		t.Fatalf("expected end run cleanup to close transferred resource once, got %d closes", got)
	}
}

func TestLifecycle_ArrayPushDoesNotDeferTransferredResourceToResult(t *testing.T) {
	program := &bytecode.Program{
		ISAVersion: bytecode.Version,
		Registers:  2,
		Bytecode: []bytecode.Instruction{
			bytecode.NewInstruction(bytecode.OpLoadArray, bytecode.NewRegister(0), bytecode.Operand(0)),
			bytecode.NewInstruction(bytecode.OpLoadConst, bytecode.NewRegister(1), bytecode.NewConstant(0)),
			bytecode.NewInstruction(bytecode.OpHCall, bytecode.NewRegister(1)),
			bytecode.NewInstruction(bytecode.OpArrayPush, bytecode.NewRegister(0), bytecode.NewRegister(1)),
			bytecode.NewInstruction(bytecode.OpReturn, bytecode.NewRegister(0)),
		},
		Constants: []runtime.Value{
			runtime.NewString("MAKE"),
		},
	}
	bindZeroArgHostCalls(program, "MAKE")

	instance := mustNewVM(t, program)
	value := newTrackingCloser("transferred")
	env := mustNewEnvironment(t, WithFunction("MAKE", func(context.Context, ...runtime.Value) (runtime.Value, error) {
		return value, nil
	}))

	result := mustRunResult(t, instance, env)

	if got := value.closed; got != 0 {
		t.Fatalf("expected transferred value to remain open before result close, got %d closes", got)
	}

	if err := result.Close(); err != nil {
		t.Fatalf("expected result close to succeed, got %v", err)
	}

	if got := value.closed; got != 0 {
		t.Fatalf("expected result cleanup not to close transferred array value, got %d closes", got)
	}
}

func TestLifecycle_ArrayPushReloadedValueClosesExactlyOnce(t *testing.T) {
	program := &bytecode.Program{
		ISAVersion: bytecode.Version,
		Registers:  4,
		Bytecode: []bytecode.Instruction{
			bytecode.NewInstruction(bytecode.OpLoadArray, bytecode.NewRegister(0), bytecode.Operand(0)),
			bytecode.NewInstruction(bytecode.OpLoadConst, bytecode.NewRegister(1), bytecode.NewConstant(0)),
			bytecode.NewInstruction(bytecode.OpHCall, bytecode.NewRegister(1)),
			bytecode.NewInstruction(bytecode.OpArrayPush, bytecode.NewRegister(0), bytecode.NewRegister(1)),
			bytecode.NewInstruction(bytecode.OpLoadIndexConst, bytecode.NewRegister(2), bytecode.NewRegister(0), bytecode.NewConstant(1)),
			bytecode.NewInstruction(bytecode.OpClose, bytecode.NewRegister(2)),
			bytecode.NewInstruction(bytecode.OpLoadZero, bytecode.NewRegister(3)),
			bytecode.NewInstruction(bytecode.OpReturn, bytecode.NewRegister(3)),
		},
		Constants: []runtime.Value{
			runtime.NewString("MAKE"),
			runtime.ZeroInt,
		},
	}
	bindZeroArgHostCalls(program, "MAKE")

	instance := mustNewVM(t, program)
	value := newTrackingCloser("transferred")
	env := mustNewEnvironment(t, WithFunction("MAKE", func(context.Context, ...runtime.Value) (runtime.Value, error) {
		return value, nil
	}))

	result := mustRunResult(t, instance, env)

	if got := value.closed; got != 1 {
		t.Fatalf("expected reloaded explicit close to run once, got %d closes", got)
	}

	if err := result.Close(); err != nil {
		t.Fatalf("expected result close to succeed, got %v", err)
	}

	if got := value.closed; got != 1 {
		t.Fatalf("expected result cleanup not to double-close transferred value, got %d closes", got)
	}
}

func TestLifecycle_ObjectSetConstDoesNotDeferTransferredResourceToResult(t *testing.T) {
	program := &bytecode.Program{
		ISAVersion: bytecode.Version,
		Registers:  2,
		Bytecode: []bytecode.Instruction{
			bytecode.NewInstruction(bytecode.OpLoadObject, bytecode.NewRegister(0), bytecode.Operand(1)),
			bytecode.NewInstruction(bytecode.OpLoadConst, bytecode.NewRegister(1), bytecode.NewConstant(0)),
			bytecode.NewInstruction(bytecode.OpHCall, bytecode.NewRegister(1)),
			bytecode.NewInstruction(bytecode.OpObjectSetConst, bytecode.NewRegister(0), bytecode.NewConstant(1), bytecode.NewRegister(1)),
			bytecode.NewInstruction(bytecode.OpReturn, bytecode.NewRegister(0)),
		},
		Constants: []runtime.Value{
			runtime.NewString("MAKE"),
			runtime.NewString("value"),
		},
	}
	bindZeroArgHostCalls(program, "MAKE")

	instance := mustNewVM(t, program)
	value := newTrackingCloser("transferred")
	env := mustNewEnvironment(t, WithFunction("MAKE", func(context.Context, ...runtime.Value) (runtime.Value, error) {
		return value, nil
	}))

	result := mustRunResult(t, instance, env)

	if err := result.Close(); err != nil {
		t.Fatalf("expected result close to succeed, got %v", err)
	}

	if got := value.closed; got != 0 {
		t.Fatalf("expected result cleanup not to close transferred object value, got %d closes", got)
	}
}

// ━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━
// Failure Path Tests
// ━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━

func TestLifecycle_RuntimeErrorAfterOwnedResourceCreation(t *testing.T) {
	program := &bytecode.Program{
		ISAVersion: bytecode.Version,
		Registers:  2,
		Bytecode: []bytecode.Instruction{
			bytecode.NewInstruction(bytecode.OpLoadConst, bytecode.NewRegister(0), bytecode.NewConstant(0)),
			bytecode.NewInstruction(bytecode.OpHCall, bytecode.NewRegister(0)),
			bytecode.NewInstruction(bytecode.OpLoadConst, bytecode.NewRegister(1), bytecode.NewConstant(1)),
			bytecode.NewInstruction(bytecode.OpHCall, bytecode.NewRegister(1)),
			bytecode.NewInstruction(bytecode.OpReturn, bytecode.NewRegister(0)),
		},
		Constants: []runtime.Value{
			runtime.NewString("MAKE"),
			runtime.NewString("FAIL"),
		},
	}
	bindZeroArgHostCalls(program, "MAKE", "FAIL")

	instance := mustNewVM(t, program)
	resource := newTrackingCloser("leaked")
	testErr := errors.New("intentional failure")

	env := mustNewEnvironment(t,
		WithFunction("MAKE", func(context.Context, ...runtime.Value) (runtime.Value, error) {
			return resource, nil
		}),
		WithFunction("FAIL", func(context.Context, ...runtime.Value) (runtime.Value, error) {
			return nil, testErr
		}),
	)

	_, err := instance.Run(context.Background(), env)
	if !errors.Is(err, testErr) {
		t.Fatalf("expected intentional failure, got %v", err)
	}

	// Resource should be cleaned up despite error
	if got := resource.closed; got != 1 {
		t.Fatalf("expected run-end cleanup to close resource once, got %d closes", got)
	}
}

func TestLifecycle_NoLeakedOwnershipAfterError(t *testing.T) {
	program := &bytecode.Program{
		ISAVersion: bytecode.Version,
		Registers:  1,
		Bytecode: []bytecode.Instruction{
			bytecode.NewInstruction(bytecode.OpLoadConst, bytecode.NewRegister(0), bytecode.NewConstant(0)),
			bytecode.NewInstruction(bytecode.OpHCall, bytecode.NewRegister(0)),
			bytecode.NewInstruction(bytecode.OpReturn, bytecode.NewRegister(0)),
		},
		Constants: []runtime.Value{
			runtime.NewString("FAIL"),
		},
	}
	bindZeroArgHostCalls(program, "FAIL")

	instance := mustNewVM(t, program)
	leaked := newTrackingCloser("leaked")
	testErr := errors.New("fail immediately")

	callCount := 0
	env := mustNewEnvironment(t, WithFunction("FAIL", func(context.Context, ...runtime.Value) (runtime.Value, error) {
		callCount++
		if callCount == 1 {
			return nil, testErr
		}
		return leaked, nil
	}))

	// First run fails
	_, err := instance.Run(context.Background(), env)
	if !errors.Is(err, testErr) {
		t.Fatalf("expected test error, got %v", err)
	}

	// Second run succeeds - verify no leaked state
	result, err := instance.Run(context.Background(), env)
	if err != nil {
		t.Fatalf("expected second run to succeed, got %v", err)
	}

	if err := result.Close(); err != nil {
		t.Fatalf("expected result close to succeed, got %v", err)
	}

	if got := leaked.closed; got != 1 {
		t.Fatalf("expected clean second run to close resource once, got %d closes", got)
	}
}

func TestLifecycle_ErrorDuringFrameReturnCleansUpCallee(t *testing.T) {
	instance := mustNewVM(t, &bytecode.Program{
		ISAVersion: bytecode.Version,
		Registers:  2,
	})

	state := mustAcquireRunState(t, instance)

	calleeOwned := newTrackingCloser("callee-owned")

	// Callee has owned resource
	activeRegs := mem.NewRegisterFile(1)
	activeRegs[0] = calleeOwned
	state.registers = activeRegs
	state.owned.Track(calleeOwned)

	state.frames.Push(frame.CallFrame{
		ReturnPC:        10,
		ReturnDest:      bytecode.NewRegister(0),
		CallerRegisters: mem.NewRegisterFile(2),
	})

	// Simulate error before return
	state.raiseRuntime(errors.New("error before return"), recoverDefault, bytecode.NoopOperand, nil, false)

	// End run should clean up callee resources
	state.endRun()

	if got := calleeOwned.closed; got != 1 {
		t.Fatalf("expected error path cleanup to close callee resource once, got %d closes", got)
	}
}

// ━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━
// Materialize Interaction Tests
// ━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━

func runConversionResult(t *testing.T, root runtime.Value, limit int) *Result {
	t.Helper()

	instance := mustNewVM(t, mustCompileAt(t, compiler.Full, "RETURN @root"), WithResourceLimit(limit))
	defer instance.Close()

	return mustRunResult(t, instance, mustNewEnvironment(t, WithParam("root", root)))
}

func TestLifecycle_MaterializerAdoptsCloserViaResult(t *testing.T) {
	container := newTrackingCloser("container")
	nested := newTrackingCloser("nested")
	result := runConversionResult(t, container, 2)
	if err := TransferToResult(t.Context(), result, runtime.NewAcquisition(container.Close)); err != nil {
		t.Fatal(err)
	}

	_, err := MaterializeContext(t.Context(), result, func(ctx context.Context, root runtime.Value) (string, error) {
		if root != container {
			t.Fatal("conversion lost the root")
		}

		return "materialized", sdk.Transfer(ctx, runtime.NewAcquisition(nested.Close))
	})
	if err != nil {
		t.Fatalf("expected materialization to succeed, got %v", err)
	}

	if got := container.closed; got != 0 {
		t.Fatalf("expected container to remain open before result close, got %d closes", got)
	}

	if got := nested.closed; got != 0 {
		t.Fatalf("expected adopted closer to remain open before result close, got %d closes", got)
	}

	// Result.Close() should close both
	if err := result.Close(); err != nil {
		t.Fatalf("expected result close to succeed, got %v", err)
	}

	if got := container.closed; got != 1 {
		t.Fatalf("expected container to close once, got %d closes", got)
	}

	if got := nested.closed; got != 1 {
		t.Fatalf("expected adopted closer to close once, got %d closes", got)
	}
}

func TestLifecycle_SecondMaterializeFailsPredictably(t *testing.T) {
	result := newResult(runtime.NewInt(42))

	// First materialization succeeds
	_, err := Materialize[int](result, func(val runtime.Value) (Materialized[int], error) {
		return Materialized[int]{Value: 42}, nil
	})
	if err != nil {
		t.Fatalf("expected first materialization to succeed, got %v", err)
	}

	// Second materialization fails
	_, err = Materialize[int](result, func(val runtime.Value) (Materialized[int], error) {
		t.Fatal("materializer should not be called for second materialization")
		return Materialized[int]{}, nil
	})
	if !errors.Is(err, runtime.ErrInvalidOperation) {
		t.Fatalf("expected second materialization to fail with ErrInvalidOperation, got %v", err)
	}

	if err := result.Close(); err != nil {
		t.Fatalf("expected result close to succeed, got %v", err)
	}
}

func TestLifecycle_MaterializeErrorDoesNotLeakClosers(t *testing.T) {
	accepted := newTrackingCloser("accepted")
	refused := newTrackingCloser("refused")
	result := runConversionResult(t, runtime.True, 1)
	source := runtime.NewAcquisition(refused.Close)
	materializeErr := errors.New("materialize failed")
	value, err := MaterializeContext(t.Context(), result, func(ctx context.Context, root runtime.Value) (bool, error) {
		requireManaged(t, sdk.Transfer(ctx, runtime.NewAcquisition(accepted.Close)))
		if err := sdk.Transfer(ctx, source); err != sdk.ErrResourceLimit {
			t.Fatalf("expected refusal at capacity, got %v", err)
		}

		return true, materializeErr
	})
	if err != materializeErr || value || accepted.closed != 0 || refused.closed != 0 {
		t.Fatalf("conversion = %v, %v, attempts = %d/%d", value, err, accepted.closed, refused.closed)
	}

	if err := result.Close(); err != nil {
		t.Fatalf("expected result close to succeed, got %v", err)
	}

	if accepted.closed != 1 || refused.closed != 0 {
		t.Fatalf("result cleanup attempts = %d/%d", accepted.closed, refused.closed)
	}

	if err := source.Close(); err != nil || refused.closed != 1 {
		t.Fatalf("source cleanup = %v, closes = %d", err, refused.closed)
	}
}

func TestLifecycle_MaterializeAdoptsMultipleClosers(t *testing.T) {
	closer1 := newTrackingCloser("closer1")
	closer2 := newTrackingCloser("closer2")
	closer3 := newTrackingCloser("closer3")

	result := runConversionResult(t, runtime.True, 3)
	_, err := MaterializeContext(t.Context(), result, func(ctx context.Context, root runtime.Value) (string, error) {
		for _, closer := range []*trackingCloser{closer1, closer2, closer3} {
			if err := sdk.Transfer(ctx, runtime.NewAcquisition(closer.Close)); err != nil {
				return "", err
			}
		}

		return "multi", nil
	})
	if err != nil {
		t.Fatalf("expected materialization to succeed, got %v", err)
	}

	if err := result.Close(); err != nil {
		t.Fatalf("expected result close to succeed, got %v", err)
	}

	// All should be closed
	if got := closer1.closed; got != 1 {
		t.Fatalf("expected closer1 to close once, got %d", got)
	}

	if got := closer2.closed; got != 1 {
		t.Fatalf("expected closer2 to close once, got %d", got)
	}

	if got := closer3.closed; got != 1 {
		t.Fatalf("expected closer3 to close once, got %d", got)
	}
}
