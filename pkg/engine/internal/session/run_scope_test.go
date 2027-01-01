package session

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/MontFerret/ferret/v2/pkg/internal/cleanup"
)

type runScopeKey struct{}

func TestRunScopeContextCarriesOnlyTheScope(t *testing.T) {
	cause := errors.New("stopped by the caller")
	deadline := time.Now().Add(time.Hour)

	parent := context.WithValue(context.Background(), runScopeKey{}, "value")
	parent, cancelDeadline := context.WithDeadline(parent, deadline)
	defer cancelDeadline()
	parent, cancel := context.WithCancelCause(parent)
	defer cancel(nil)

	run := &runScope{}
	run.scope.Init(nil)

	ctx := run.bind(&run.exec, parent)

	if got := cleanup.ScopeOf(ctx); got != &run.scope {
		t.Fatalf("scope: got %p, want the run's %p", got, &run.scope)
	}

	if got := cleanup.ScopeOf(parent); got != nil {
		t.Fatalf("the parent context gained a scope: %p", got)
	}

	if got := ctx.Value(runScopeKey{}); got != "value" {
		t.Fatalf("parent value: got %v", got)
	}

	if got, ok := ctx.Deadline(); !ok || !got.Equal(deadline) {
		t.Fatalf("deadline: got %v, %v", got, ok)
	}

	if err := ctx.Err(); err != nil {
		t.Fatalf("live context reports %v", err)
	}

	// A child derived from the view must be canceled with the parent, which
	// requires the view to forward the parent's cancellation identity.
	child, cancelChild := context.WithCancel(ctx)
	defer cancelChild()

	fired := make(chan struct{})
	stop := context.AfterFunc(ctx, func() { close(fired) })
	defer stop()

	cancel(cause)

	select {
	case <-ctx.Done():
	default:
		t.Fatal("the view did not observe its parent's cancellation")
	}

	<-child.Done()
	<-fired

	if !errors.Is(ctx.Err(), context.Canceled) {
		t.Fatalf("error: got %v", ctx.Err())
	}

	if got := context.Cause(ctx); !errors.Is(got, cause) {
		t.Fatalf("cause through the view: got %v", got)
	}

	if got := context.Cause(child); !errors.Is(got, cause) {
		t.Fatalf("cause through a child of the view: got %v", got)
	}
}

func TestRunScopeNeverRebindsAContextItHandedOut(t *testing.T) {
	first := context.WithValue(context.Background(), runScopeKey{}, "first")
	second := context.WithValue(context.Background(), runScopeKey{}, "second")

	run := &runScope{}
	run.scope.Init(nil)

	held := run.bind(&run.exec, first)
	again := run.bind(&run.exec, second)

	if got := held.Value(runScopeKey{}); got != "first" {
		t.Fatalf("the context already handed out now reads %v", got)
	}

	if got := again.Value(runScopeKey{}); got != "second" {
		t.Fatalf("the second context reads %v", got)
	}

	if cleanup.ScopeOf(held) != &run.scope || cleanup.ScopeOf(again) != &run.scope {
		t.Fatal("both contexts must carry the run's scope")
	}

	other := run.bind(&run.materialize, second)
	if got := other.Value(runScopeKey{}); got != "second" || cleanup.ScopeOf(other) != &run.scope {
		t.Fatalf("materialization view: value %v, scope %p", got, cleanup.ScopeOf(other))
	}
}
