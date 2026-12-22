package random

import (
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/internal/invocation"
	"github.com/MontFerret/ferret/v2/pkg/internal/ownership"
	"github.com/MontFerret/ferret/v2/pkg/rnd"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

func TestShuffleConstructionRequest(t *testing.T) {
	owner, err := ownership.NewExecution(1)
	if err != nil {
		t.Fatal(err)
	}

	ctx := invocation.Isolate(rnd.WithContext(t.Context(), rnd.NewSeed(42)))
	permit := owner.PermitContext(ctx)
	host := invocation.BindExecution(ctx, permit, nil)
	dst := &shuffleList{traversalList: &traversalList{}, expected: ctx, operations: make(map[string]int), destination: true}
	src := &shuffleVisitorSource{runtime.NewArrayWith(runtime.Int(7)), host, dst}
	out, err := shuffleFQL(host, src)
	if err != nil || out != dst || len(dst.values) != 1 || dst.values[0] != runtime.Int(7) {
		t.Fatalf("shuffle=%T err=%v values=%v", out, err, dst.values)
	}

	if err := dst.Close(); err != nil {
		t.Fatal(err)
	}

	permit.Seal()
	if err := owner.Drain(); err != nil {
		t.Fatal(err)
	}
}
