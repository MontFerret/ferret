package partner

import (
	"context"
	"errors"
	"testing"

	"github.com/MontFerret/ferret/v2/compat/runtime/core"
	r "github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/sdk"
	"github.com/MontFerret/ferret/v2/pkg/vm"
)

func TestGAuthor(t *testing.T) {
	var all []*backing
	acquire := func(ctx context.Context) (*backing, error) {
		return sdk.Acquire(ctx, func(context.Context) (*backing, func() error, error) {
			b := opened()
			all = append(all, b)
			return b, b.Close, nil
		})
	}
	var bound r.Function0 = sdk.Bind0(acquire)
	var native r.Function = func(c context.Context, _ ...r.Value) (r.Value, error) { return bound(c) }
	wrapped := core.WrapFunction(native)
	_, err := wrapped(t.Context())
	if !errors.Is(err, sdk.ErrMissingAuthority) || len(all) != 0 {
		t.Fatal("unowned", err)
	}
	ctx, end := sdk.Standalone(t.Context(), 1)
	through, e := wrapped(ctx)
	check(t, e)
	if len(all) != 1 || core.UnwrapValue(through) != all[0] || !all[0].live() {
		t.Fatal("compat forwarding")
	}
	check(t, end())
	if all[0].live() || all[0].attempts != 1 {
		t.Fatal("compat close")
	}
	loan := opened()
	box := &opaque{loan}
	env, e := vm.NewEnvironment([]vm.EnvironmentOption{vm.WithFunction("LOADJ", native), vm.WithParam("loan", loan), vm.WithParam("wrapped", box)})
	check(t, e)
	out, e := machine(t, "RETURN [LOADJ(),@loan,@wrapped]").Run(t.Context(), env)
	check(t, e)
	if len(all) != 2 {
		t.Fatal("factory count")
	}
	for i, w := range []r.Value{all[1], loan, box} {
		v, e := out.Root().(r.List).At(t.Context(), r.Int(i))
		check(t, e)
		if v != w {
			t.Fatal("identity", i)
		}
	}
	if !all[1].live() || !loan.live() {
		t.Fatal("early release")
	}
	check(t, out.Close())
	check(t, out.Close())
	t.Logf("unowned=%v compat starts=1 attempts=%d VM starts=1 attempts=%d after fresh=%t loan=%t opaque=%t", err, all[0].attempts, all[1].attempts, all[1].live(), loan.live(), box.Value.(*backing).live())
	if all[1].attempts != 1 || all[1].live() || !loan.live() || loan.attempts != 0 || !box.Value.(*backing).live() {
		t.Fatal("custody")
	}
}

func TestGReplacement(t *testing.T) {
	out := plain(t, vm.WithResourceLimit(3))
	value, closer, source := opened(), opened(), opened()
	for _, v := range []*backing{value, closer} {
		check(t, vm.TransferToResult(t.Context(), out, sdk.NewGrant(v.Close)))
	}
	rejected := sdk.NewGrant(source.Close)
	var converted *backing
	fault := errors.New("conversion failure")
	n, err := vm.MaterializeContext(t.Context(), out, func(ctx context.Context, _ r.Value) (int, error) {
		var e error
		converted, e = sdk.Acquire(ctx, func(context.Context) (*backing, func() error, error) {
			b := opened()
			return b, b.Close, nil
		})
		if e != nil {
			return 0, e
		}
		e = sdk.Transfer(ctx, rejected)
		if !errors.Is(e, sdk.ErrResourceLimit) || !source.live() || source.attempts != 0 {
			t.Fatal("refused source", e)
		}
		return 7, fault
	})
	if !errors.Is(err, fault) || n != 0 || out.Root() != r.Int(7) {
		t.Fatal("conversion", n, err)
	}
	for _, b := range []*backing{value, closer, converted, source} {
		if !b.live() || b.attempts != 0 {
			t.Fatal("early disposal")
		}
	}
	check(t, out.Close())
	check(t, out.Close())
	for _, b := range []*backing{value, closer, converted} {
		if b.live() || b.attempts != 1 {
			t.Fatal("disposal")
		}
	}
	if source.attempts != 0 || !source.live() {
		t.Fatal("rejected source consumed")
	}
	// This grant never transferred. Its actual producer is still responsible.
	check(t, rejected.Release(t.Context()))
	if source.attempts != 1 || source.live() {
		t.Fatal("source release")
	}
	t.Logf("accepted 2 transfers + 1 conversion publication, refused 1 transfer, failed conversion=%v, readable before disposal=4, result attempts=%d/%d/%d source attempts=%d", err, value.attempts, closer.attempts, converted.attempts, source.attempts)
}
