package partner

import (
	"errors"
	"testing"

	"github.com/MontFerret/ferret/v2/compat/runtime/core"
	r "github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/sdk"
	"github.com/MontFerret/ferret/v2/pkg/vm"
)

type managed struct {
	*backing
	h *r.Acquisition
}

func (m *managed) ResourceID() uint64          { return m.h.ResourceID() }
func (m *managed) Acquisition() *r.Acquisition { return m.h }
func (m *managed) Close() error                { return m.h.Close() }

var _ r.ManagedResource = (*managed)(nil)
var _ r.StreamGrant = r.BorrowedStream(nil)

func TestPAuthor(t *testing.T) {
	starts := 0
	acquire := func(ctx r.CallContext) (*managed, error) {
		return sdk.Acquire(ctx, func() (*managed, error) {
			starts++
			b := opened()
			return &managed{b, r.NewAcquisition(b.Close)}, nil
		})
	}
	var bound r.Function0 = sdk.Bind0(acquire)
	var native r.Function = func(c r.CallContext, _ ...r.Value) (r.Value, error) { return bound(c) }
	env, e := vm.NewEnvironment([]vm.EnvironmentOption{vm.WithFunction("PLOADJ", native)})
	check(t, e)
	out, runErr := machine(t, "RETURN PLOADJ()").Run(t.Context(), env)
	if out != nil {
		check(t, out.Close())
	}
	_, compatErr := core.WrapFunction(native)(t.Context())
	_, hostErr := sdk.AcquireHost(r.NewDirectCallContext(t.Context()), func() (*backing, error) { starts++; return opened(), nil })
	t.Logf("starts=%d VM=%v wrap=%v AcquireHost=%v", starts, runErr, compatErr, hostErr)
	for _, e := range []error{runErr, compatErr, hostErr} {
		if !errors.Is(e, r.ErrOwnershipUnavailable) {
			t.Error(e)
		}
	}
	if starts != 0 {
		t.Fatal("started without admission")
	}
}
