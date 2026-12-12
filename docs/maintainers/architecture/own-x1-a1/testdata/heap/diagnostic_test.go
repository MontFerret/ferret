package heap_test

import (
	"context"
	"fmt"
	"runtime"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/internal/cleanup"
	fr "github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/vm"
)

type occurrence struct {
	payload fr.Binary
	index   int
}

func (*occurrence) Error() string { return "private cleanup failure" }

func additional(t *testing.T) {
	for _, count := range []int{128, 8192} {
		diagnostics(t, count)
	}

	managed(t)
}

// Use the same delivery path as a private cleanup failing during a locally
// recovered panic. Isolate the deposit from the cost of constructing a panic.
func diagnostics(t *testing.T, count int) {
	p := newProbe(t, fmt.Sprintf("errors-%d", count), count)
	m := compile(t, fmt.Sprintf("RETURN DROPX((FOR i IN 1..%d RETURN TRYX(i)))", count))
	emit := false
	size := 0
	env, err := vm.NewEnvironment([]vm.EnvironmentOption{
		bind("TRYX", func(c context.Context, _ ...fr.Value) (fr.Value, error) {
			p.calls++
			if emit {
				cleanup.Unwinding(c, &occurrence{p.blob(size), p.calls})
			}

			return fr.Int(1), nil
		}),
		bind("DROPX", func(_ context.Context, _ ...fr.Value) (fr.Value, error) {
			return fr.Int(7), nil
		}),
	})
	check(t, err)

	run := func() *observation {
		p.calls = 0
		r := m.run(context.Background(), env)
		if r.root() != fr.Int(7) || p.calls != count {
			t.Fatal("delivery", r.root(), p.calls)
		}

		return r
	}

	check(t, run().close())
	p.sample("base")
	emit = true
	empty := run()
	p.sample("empty-pending")
	verifyErrors(t, empty.close(), count, 0)
	p.sample("empty-drained")

	size = amount / count
	result := run()
	p.sample("open")
	delivered := result.close()
	verifyErrors(t, delivered, count, size)
	p.sample("delivered")
	runtime.KeepAlive(delivered)
	delivered = nil
	p.sample("closed")
	runtime.KeepAlive(result)
	check(t, result.close())
	m.park()
	p.sample("idle")
	p.refs = nil
	p.sample("witness-drop")
	m.resume()
	emit = false
	check(t, run().close())
	m.dispose()
	p.sample("disposed")
}

func verifyErrors(t *testing.T, err error, count, size int) {
	seen := 0
	var walk func(error)
	walk = func(err error) {
		switch e := err.(type) {
		case *occurrence:
			seen++
			if e.index != seen || len(e.payload) != size {
				t.Fatal("diagnostic order or payload", e.index, seen, len(e.payload))
			}
		case interface{ Unwrap() []error }:
			for _, child := range e.Unwrap() {
				walk(child)
			}
		case interface{ Unwrap() error }:
			walk(e.Unwrap())
		default:
			t.Fatalf("unrecognized diagnostic %T", err)
		}
	}
	walk(err)

	if seen != count {
		t.Fatal("diagnostics", seen, count)
	}
}
