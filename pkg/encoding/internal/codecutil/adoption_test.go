package codecutil_test

import (
	"context"
	"errors"
	"io"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/encoding/internal/codecutil"
	"github.com/MontFerret/ferret/v2/pkg/internal/encodingownership"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

func TestSuspendedAdoptionKeepsCancellationSampling(t *testing.T) {
	adopted := 0
	parent := encodingownership.WithValueAdopter(t.Context(), func(runtime.Value, bool) { adopted++ })
	ctx, cancel := context.WithCancel(parent)
	defer cancel()

	op, err := codecutil.NewOperation(ctx, io.Discard, "writer")
	if err != nil {
		t.Fatal(err)
	}

	op.BindTraversal()
	op.Adopt(runtime.True, false)
	cancel()

	previous := op.SuspendAdoption()
	op.Adopt(runtime.True, false)

	for range 200 {
		if err := op.Step(); err != nil {
			t.Fatalf("early checkpoint: %v", err)
		}
	}

	op.ResumeAdoption(previous)

	if adopted != 1 {
		t.Fatalf("adopted %d values while suspended, want 1 before it", adopted)
	}

	for range 55 {
		if err := op.Step(); err != nil {
			t.Fatalf("early checkpoint: %v", err)
		}
	}

	// The 256th step is a checkpoint only if suspended steps still count.
	if err := op.Step(); !errors.Is(err, context.Canceled) {
		t.Fatalf("checkpoint after resuming returned %v", err)
	}

	op.Adopt(runtime.True, false)
	if adopted != 2 {
		t.Fatalf("adopted %d values after resuming, want 2", adopted)
	}
}
