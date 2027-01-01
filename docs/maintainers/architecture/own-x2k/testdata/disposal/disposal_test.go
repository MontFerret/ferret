// Package partner probes the public result of each pinned tree from an external module.
package partner

import (
	"errors"
	"slices"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/compiler"
	r "github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/source"
	"github.com/MontFerret/ferret/v2/pkg/vm"
)

var proposed = expectation{order: "CBA", isB: true, typed: "payload+stack"}

func TestObserved(t *testing.T) {
	if got := observe(t).differences(baseline); len(got) > 0 {
		t.Errorf("observation mismatch %v", got)
	}
}

// Intentionally red on the pinned snapshots. Run separately from TestObserved.
func TestProposed(t *testing.T) {
	if got := observe(t).differences(proposed); len(got) > 0 {
		t.Errorf("proposal mismatch %v", got)
	}
}

// Remove the evidence for the action after B from a copy of the trace.
// Keep the original order string to force a check of the physical backing.
func TestMissingSiblingControl(t *testing.T) {
	o := observe(t)
	if got := o.differences(baseline); len(got) > 0 {
		t.Fatalf("invalid control input %v", got)
	}

	name := o.order[2]
	i := name - 'A'
	o.after.calls[i], o.after.live[i] = 0, true
	o.repeat = o.after
	want := []string{"attempts-" + string(name), "still-live-" + string(name)}
	if got := o.differences(baseline); !slices.Equal(got, want) {
		t.Fatalf("corrupted trace produced %v, want %v", got, want)
	}

	t.Logf("control detected %v", want)
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func observe(t *testing.T) observation {
	t.Helper()

	c, err := compiler.New()
	must(t, err)
	p, err := c.Compile(t.Context(), source.NewAnonymous("RETURN 7"))
	must(t, err)
	m, err := vm.NewWith(p)
	must(t, err)
	t.Cleanup(func() { must(t, m.Close()) })
	res, err := m.Run(t.Context(), vm.NewDefaultEnvironment())
	must(t, err)

	if res == nil || res.Root() != r.Int(7) {
		t.Fatal("missing result 7")
	}

	must(t, m.Close())

	a, b := errors.New("A returned"), errors.New("B panicked")

	var (
		o     observation
		trace string
	)

	duties := [3]*closer{
		{name: "A", release: func() error { return a }},
		{name: "B", release: func() error { panic(b) }},
		{name: "C", release: func() error {
			o.invalidDuringC = res.Root() == r.None
			// A nil return alone could hide a nested drain of the remaining list.
			prior := trace
			err := res.Close()
			o.reentryOK = err == nil && trace == prior && res.Root() == r.None

			return nil
		}},
	}

	for _, d := range duties {
		d.body, d.trace = []byte("live-"+d.name), &trace
		must(t, register(t.Context(), res, d))
	}

	snapshot := func() (s state) {
		for i, d := range duties {
			s.live[i] = string(d.body) == "live-"+d.name
			s.calls[i] = d.calls
		}

		return s
	}

	if res.Root() != r.Int(7) {
		t.Fatal("root expired before disposal")
	}

	// Capture both closes before comparing with either contract.
	o.before = snapshot()
	first := res.Close()
	o.after, o.order = snapshot(), trace
	o.invalidAfter = res.Root() == r.None
	o.isA, o.isB, o.typed = errors.Is(first, a), errors.Is(first, b), typedStatus(first, b)
	o.repeatOK = res.Close() == nil && res.Root() == r.None
	o.repeat, o.repeatedOrder = snapshot(), trace
	t.Logf("%s %+v returned=%q", tree, o, first)

	return o
}
