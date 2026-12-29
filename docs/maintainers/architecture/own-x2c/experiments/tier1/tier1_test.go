//go:build !ownx2c_patched

// Package tier1 runs the OWN.X2c counterexamples and the capability matrix on
// the unmodified baseline VM. The embedder creates the execution context; the
// VM only forwards it, as alpha.64 already does.
package tier1

import (
	"context"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/runtime"

	"github.com/MontFerret/ferret/v2/docs/maintainers/architecture/own-x2c/experiments/fixture"
	"github.com/MontFerret/ferret/v2/docs/maintainers/architecture/own-x2c/experiments/harness"
	"github.com/MontFerret/ferret/v2/docs/maintainers/architecture/own-x2c/experiments/own"
)

func compile(t *testing.T, w *fixture.World, query string, extra ...harness.Registrar) *harness.Machine {
	t.Helper()

	m, err := harness.Compile(query, nil, append([]harness.Registrar{w.Register}, extra...)...)
	if err != nil {
		t.Fatalf("%s: %v", query, err)
	}

	return m
}

func run(t *testing.T, w *fixture.World, query string, opts ...own.Option) *harness.Managed {
	t.Helper()

	return compile(t, w, query).RunManaged(context.Background(), opts...)
}

// settle closes the run and requires that nothing stays open or closes twice.
func settle(t *testing.T, w *fixture.World, r *harness.Managed) {
	t.Helper()

	if err := r.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}

	if err := r.Close(); err != nil {
		t.Fatalf("repeated close: %v", err)
	}

	if w.Active() != 0 {
		t.Fatalf("%d resources still open after disposal", w.Active())
	}

	if w.Closes() != w.Opens() {
		t.Fatalf("opens %d closes %d: a resource was closed twice", w.Opens(), w.Closes())
	}

	if w.App.Closed() != 0 {
		t.Fatal("the borrowed application resource was closed")
	}
}

func str(v string) runtime.Value { return runtime.NewString(v) }
