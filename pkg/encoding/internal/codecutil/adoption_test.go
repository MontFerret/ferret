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

type uncomparableContext struct {
	context.Context
	_ []int
}

func TestPrivateContextHidesAdopter(t *testing.T) {
	parent, cancel := context.WithCancel(t.Context())
	defer cancel()

	lent := encodingownership.WithValueAdopter(parent, func(runtime.Value, bool) {})

	for _, ctx := range []context.Context{lent, uncomparableContext{Context: lent}} {
		op, err := codecutil.NewOperation(ctx, io.Discard, "writer")
		if err != nil {
			t.Fatal(err)
		}

		op.BindTraversal()

		// A visitor may replace the operation's context with its own.
		for _, visitor := range []context.Context{ctx, ctx, context.WithValue(ctx, t, "row")} {
			masked := op.PrivateContext(visitor)
			if adopt, _ := encodingownership.TraversalFromContext(masked); adopt != nil {
				t.Fatal("descendant context still carries the adopter")
			}

			if masked.Value(t) != visitor.Value(t) || masked.Done() != parent.Done() {
				t.Fatal("masking changed the context")
			}
		}

		if !op.HasValueAdopter() {
			t.Fatal("masking stopped the operation's own adoption")
		}
	}
}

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
