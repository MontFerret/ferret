package partner

import (
	"io"
	"testing"

	r "github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/vm"
)

func TestReleased(t *testing.T) {
	v, c, m := opened(), opened(), opened()
	out := plain(t)
	out.AdoptValue(v)
	out.AdoptCloser(c)
	_, e := vm.Materialize(out, func(r.Value) (vm.Materialized[int], error) {
		return vm.Materialized[int]{Value: 7, Closers: []io.Closer{m}}, nil
	})
	check(t, e)
	if !v.live() || !c.live() || !m.live() {
		t.Fatal("early release")
	}
	check(t, out.Close())
	check(t, out.Close())
	t.Logf("AdoptValue=%d AdoptCloser=%d Materialized.Closers=%d", v.attempts, c.attempts, m.attempts)
	for _, x := range []*backing{v, c, m} {
		if x.live() || x.attempts != 1 {
			t.Fatal("lost duty")
		}
	}
}
