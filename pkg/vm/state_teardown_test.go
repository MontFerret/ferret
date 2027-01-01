package vm

import (
	"errors"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/bytecode"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

// endRun tears a hand-built execution state down for tests that do not
// inspect the cleanup result.
func (s *execState) endRun() {
	_ = s.endRunWithError()
}

// faultingIdentity answers its resource identity until fail is set, then
// panics. A host value can do that once its backend is gone.
type faultingIdentity struct {
	fail   *bool
	id     uint64
	closed int
}

func (r *faultingIdentity) String() string      { return "faulting identity" }
func (r *faultingIdentity) Hash() uint64        { return r.id }
func (r *faultingIdentity) Copy() runtime.Value { return r }

func (r *faultingIdentity) Close() error {
	r.closed++

	return nil
}

func (r *faultingIdentity) ResourceID() uint64 {
	if *r.fail {
		panic("identity lookup panicked")
	}

	return r.id
}

// Teardown reads a cell value's identity to decide who owns it. When that
// host accessor panics, the fault is isolated and every closer the frames
// still own is attempted under the key it was tracked with.
func TestTeardownIdentityFaultStrandsNoCloser(t *testing.T) {
	instance := mustNewVM(t, &bytecode.Program{ISAVersion: bytecode.Version, Registers: 3})
	state := mustAcquireRunState(t, instance)

	fail := false
	outer := &faultingIdentity{id: 1, fail: &fail}
	captured := &faultingIdentity{id: 2, fail: &fail}
	inner := &faultingIdentity{id: 3, fail: &fail}
	valueReg, cellReg := bytecode.NewRegister(0), bytecode.NewRegister(1)

	state.writeProducedRegister(valueReg, outer)
	state.enterUdfCall(&callDescriptor{Dst: bytecode.NoopOperand}, &bytecode.UDF{Registers: 3})
	state.writeProducedRegister(valueReg, captured)
	state.makeCell(cellReg, captured)
	state.writeProducedRegister(bytecode.NewRegister(2), inner)

	fail = true

	err := state.endRunWithError()

	var cleanupPanic *runtime.CleanupPanic
	if !errors.As(err, &cleanupPanic) || cleanupPanic.Payload != "identity lookup panicked" {
		t.Fatalf("teardown = %v, want the isolated identity fault", err)
	}

	for name, resource := range map[string]*faultingIdentity{"outer": outer, "captured": captured, "inner": inner} {
		if resource.closed != 1 {
			t.Fatalf("%s closed %d times, want one attempt", name, resource.closed)
		}
	}

	if !state.owned.Empty() || !state.deferred.Empty() || state.frames.Len() != 0 {
		t.Fatalf("state after teardown: owned empty %v, deferred empty %v, frames %d",
			state.owned.Empty(), state.deferred.Empty(), state.frames.Len())
	}

	if err := state.endRunWithError(); err != nil {
		t.Fatalf("second teardown = %v, want nothing left to attempt", err)
	}
}
