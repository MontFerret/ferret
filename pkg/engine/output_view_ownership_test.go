package engine

import (
	"context"
	"slices"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/encoding"
	"github.com/MontFerret/ferret/v2/pkg/encoding/json"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

// encodingList encodes a value it keeps to itself with the context it is given.
type encodingList struct {
	*runtime.Array
	private runtime.Value
}

func (l *encodingList) At(ctx context.Context, idx runtime.Int) (runtime.Value, error) {
	if _, err := encoding.EncodeBytes(ctx, json.Default, l.private); err != nil {
		return nil, err
	}

	return l.Array.At(ctx, idx)
}

func TestNestedEncodeInsideObjectKeepsPrivateValueOpen(t *testing.T) {
	private := newTrackingJSONCloser("private", "1")
	child := &encodingList{Array: runtime.NewArrayWith(runtime.Int(7)), private: private}

	engine := mustNewEngine(t)
	plan := mustCompilePlan(t, engine, "RETURN {x: @child}")
	session := mustNewSession(t, plan, WithSessionRuntimeParam("child", child))

	content, err := collectSession(session, t.Context())
	if err != nil || string(content.Data) != `{"x":[7]}` {
		t.Fatalf("run = %v, %v", content, err)
	}

	for _, close := range []func() error{session.Close, plan.Close, engine.Close} {
		if err := close(); err != nil {
			t.Fatal(err)
		}
	}

	if !slices.Equal(private.events, []string{"encode"}) {
		t.Fatalf("private value observed %v, want only its encoding", private.events)
	}
}
