package partner

import (
	"context"
	"testing"

	"github.com/MontFerret/ferret/v2/compat/runtime/core"
	r "github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/vm"
)

// This producer uses only the historical compat signature and io.Closer.
func TestUnchanged(t *testing.T) {
	var fresh *backing
	loan := opened()
	wrapper := &opaque{loan}
	var calls int
	old := func(ctx context.Context, args ...core.Value) (core.Value, error) {
		calls++
		fresh = opened()
		return core.WrapValue(fresh), nil
	}
	env, e := vm.NewEnvironment([]vm.EnvironmentOption{vm.WithFunction("LOADJ", core.UnwrapFunction(old)), vm.WithParam("loan", loan), vm.WithParam("wrapped", wrapper)})
	check(t, e)
	out, e := machine(t, "RETURN [LOADJ(),@loan,@wrapped]").Run(t.Context(), env)
	check(t, e)
	for i, w := range []r.Value{fresh, loan, wrapper} {
		v, e := out.Root().(r.List).At(t.Context(), r.Int(i))
		check(t, e)
		if v != w {
			t.Fatal("identity", i)
		}
	}
	if calls != 1 || !fresh.live() || !loan.live() || !wrapper.Value.(*backing).live() {
		t.Fatal("before close")
	}
	check(t, out.Close())
	t.Logf("starts=%d before=all-readable after fresh=%t attempts=%d loan=%t attempts=%d opaque=%t", calls, fresh.live(), fresh.attempts, loan.live(), loan.attempts, wrapper.Value.(*backing).live())
	if !loan.live() || !wrapper.Value.(*backing).live() || loan.attempts != 0 {
		t.Error("borrow lost")
	}
	if fresh.live() || fresh.attempts != 1 {
		t.Error("unregistered producer lost cleanup")
	}
}
