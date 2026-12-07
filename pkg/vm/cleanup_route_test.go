package vm

import (
	"context"
	"errors"
	"io"
	"testing"
	"time"

	"github.com/MontFerret/ferret/v2/pkg/internal/cleanup"
	"github.com/MontFerret/ferret/v2/pkg/internal/invocation"
	"github.com/MontFerret/ferret/v2/pkg/internal/ownership"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

type (
	// routeSource declares a fresh cursor, so opening it asks its context for
	// admission.
	routeSource struct {
		opens  int
		closes int
	}

	routeCursor struct{ source *routeSource }

	routeKey struct{}
)

func (s *routeSource) String() string      { return "route-source" }
func (s *routeSource) Hash() uint64        { return hashLabel("route-source") }
func (s *routeSource) Copy() runtime.Value { return s }

func (s *routeSource) Iterate(ctx context.Context) (runtime.Iterator, error) {
	return &routeCursor{source: s}, nil
}

func (s *routeSource) CursorGrant(context.Context) (runtime.CursorGrant, error) {
	return runtime.FreshCursor(func(context.Context) (runtime.Iterator, error) {
		s.opens++

		return &routeCursor{source: s}, nil
	}), nil
}

func (c *routeCursor) Next(context.Context) (runtime.Value, runtime.Value, error) {
	return runtime.None, runtime.None, io.EOF
}

func (c *routeCursor) Close() error {
	c.source.closes++

	return nil
}

// The route only carries diagnostics. A fresh operation opened through it is
// admitted exactly as it would be on the context beneath: an issued context
// stays issued with its account and revocation, a context derived from one
// stays refused, and a standalone context stays standalone.
func TestCleanupRouteKeepsTheAdmissionOfItsContext(t *testing.T) {
	t.Run("issued", func(t *testing.T) {
		owner, err := ownership.NewExecution(1)
		if err != nil {
			t.Fatal(err)
		}

		var retained context.Context

		first, second, late := &routeSource{}, &routeSource{}, &routeSource{}

		_, err = invocation.Invoke(t.Context(), owner, func(call runtime.CallContext) (runtime.Value, error) {
			var route cleanupRoute

			routed := route.resolve(call, nil)
			retained = routed

			if _, ok := routed.(runtime.CallContext); !ok {
				t.Fatal("route dropped the call context of an issued invocation")
			}

			cursor, err := runtime.OpenCursor(routed, first)
			if err != nil {
				return nil, err
			}

			// The operation shares the invocation's account of one, as it
			// would without the route. A standalone account would admit it.
			if _, err := runtime.OpenCursor(routed, second); !errors.Is(err, runtime.ErrAcquisitionLimit) || second.opens != 0 {
				t.Fatalf("second open through the route = %v, opens = %d; want the invocation's limit", err, second.opens)
			}

			return runtime.None, cursor.Close()
		})
		if err != nil {
			t.Fatal(err)
		}

		// Revocation is the invocation's and the route does not undo it.
		if _, err := runtime.OpenCursor(retained, late); !errors.Is(err, runtime.ErrOwnershipUnavailable) || late.opens != 0 {
			t.Fatalf("retained route context opened a cursor: %v", err)
		}

		if first.opens != 1 || first.closes != 1 {
			t.Fatalf("opens=%d closes=%d, want one each", first.opens, first.closes)
		}
	})

	t.Run("derived from issued", func(t *testing.T) {
		owner, err := ownership.NewExecution(1)
		if err != nil {
			t.Fatal(err)
		}

		source := &routeSource{}

		_, err = invocation.Invoke(t.Context(), owner, func(call runtime.CallContext) (runtime.Value, error) {
			var route cleanupRoute

			routed := route.resolve(context.WithValue(call, routeKey{}, 1), nil)
			if _, err := runtime.OpenCursor(routed, source); !errors.Is(err, runtime.ErrOwnershipUnavailable) || source.opens != 0 {
				t.Fatalf("open on a derived context through the route = %v, opens = %d; want refusal", err, source.opens)
			}

			return runtime.None, nil
		})
		if err != nil {
			t.Fatal(err)
		}
	})

	t.Run("standalone", func(t *testing.T) {
		for name, parent := range map[string]context.Context{
			"plain":  t.Context(),
			"direct": runtime.NewDirectCallContext(t.Context()),
		} {
			var route cleanupRoute

			source := &routeSource{}

			cursor, err := runtime.OpenCursor(route.resolve(parent, nil), source)
			if err != nil {
				t.Fatalf("%s: standalone open through the route = %v", name, err)
			}

			if err := cursor.Close(); err != nil || source.closes != 1 {
				t.Fatalf("%s: close = %v, closes = %d", name, err, source.closes)
			}
		}
	})
}

// A host function sees a standalone boundary, as it does without a route: no
// managed origin, no adoption, and its own account for a fresh operation even
// when the invocation beneath is at its limit.
func TestCleanupRouteHostContextIsAStandaloneBoundary(t *testing.T) {
	owner, err := ownership.NewExecution(1)
	if err != nil {
		t.Fatal(err)
	}

	held, source := &routeSource{}, &routeSource{}

	_, err = invocation.Invoke(t.Context(), owner, func(call runtime.CallContext) (runtime.Value, error) {
		var route cleanupRoute

		routed := route.resolve(call, nil)
		host := route.hostContext(routed)

		if ownership.DerivesFromManaged(host) {
			t.Fatal("host context exposes the managed origin")
		}

		if err := host.Adopt(nil); !errors.Is(err, runtime.ErrOwnershipUnavailable) {
			t.Fatalf("host adopt = %v, want unavailable", err)
		}

		if cleanup.ScopeOf(host) != cleanup.ScopeOf(routed) || cleanup.ScopeOf(host) == nil {
			t.Fatal("host context does not carry the run's cleanup scope")
		}

		occupying, err := runtime.OpenCursor(routed, held)
		if err != nil {
			return nil, err
		}

		cursor, err := runtime.OpenCursor(host, source)
		if err != nil {
			t.Fatalf("standalone open on the host context = %v", err)
		}

		return runtime.None, errors.Join(cursor.Close(), occupying.Close())
	})
	if err != nil {
		t.Fatal(err)
	}
}

// A run reuses the scope its context already carries and takes only what was
// recorded during the run. Earlier entries stay for the boundary that owns
// them, and the context itself is passed on unchanged.
func TestCleanupRouteReusesAnEnclosingScope(t *testing.T) {
	earlier, during := errors.New("earlier"), errors.New("during")
	scope := cleanup.NewScope(nil)
	parent := cleanup.WithScope(t.Context(), scope)
	scope.Defer(earlier)

	var route cleanupRoute

	routed := route.resolve(parent, nil)
	if routed != parent {
		t.Fatal("route wrapped a context that already carries a scope")
	}

	cleanup.Unwinding(route.hostContext(routed), during)

	if taken := route.take(); taken == nil || !errors.Is(taken, during) || errors.Is(taken, earlier) {
		t.Fatalf("run took %v, want only its own failure", taken)
	}

	if rest := scope.Seal(); !errors.Is(rest, earlier) || errors.Is(rest, during) {
		t.Fatalf("enclosing boundary kept %v, want its earlier failure only", rest)
	}
}

// A run that owns its route seals it at its boundary. A context retained past
// the run reports directly and can never reach a later run.
func TestCleanupRouteOwnedScopeIsSealedAtTheBoundary(t *testing.T) {
	during, late := errors.New("during"), errors.New("late")

	var (
		route    cleanupRoute
		reported []error
	)

	routed := route.resolve(t.Context(), func(err error) { reported = append(reported, err) })
	host := route.hostContext(routed)
	cleanup.Unwinding(routed, during)

	if taken := route.take(); !errors.Is(taken, during) || len(reported) != 0 {
		t.Fatalf("run took %v and reported %v", taken, reported)
	}

	if route.scope != nil || route.owned != nil || route.host != nil {
		t.Fatal("route kept state after its boundary")
	}

	cleanup.Unwinding(host, late)

	if len(reported) != 1 || reported[0] != late {
		t.Fatalf("late failure reported %v, want it once through the run's reporter", reported)
	}

	var next cleanupRoute

	next.resolve(t.Context(), nil)

	if taken := next.take(); taken != nil {
		t.Fatalf("a later run received %v", taken)
	}
}

// The route's views are the parent for everything but the scope: values,
// deadline, cancellation, cause and after-functions.
func TestCleanupRouteViewsForwardTheirContext(t *testing.T) {
	cause := errors.New("stopped")
	deadline := time.Now().Add(time.Hour)

	base, cancelDeadline := context.WithDeadline(context.WithValue(t.Context(), routeKey{}, "value"), deadline)
	defer cancelDeadline()

	parent, cancel := context.WithCancelCause(base)

	var route cleanupRoute

	routed := route.resolve(parent, nil)
	views := map[string]context.Context{"internal": routed, "host": route.hostContext(routed)}

	fired := make(chan string, len(views))

	for name, view := range views {
		if view.Value(routeKey{}) != "value" {
			t.Fatalf("%s: value not forwarded", name)
		}

		if got, ok := view.Deadline(); !ok || !got.Equal(deadline) {
			t.Fatalf("%s: deadline = %v, %t", name, got, ok)
		}

		if view.Err() != nil || view.Done() != parent.Done() {
			t.Fatalf("%s: cancellation state differs from the parent", name)
		}

		context.AfterFunc(view, func() { fired <- name })
	}

	child, cancelChild := context.WithCancel(routed)
	defer cancelChild()

	cancel(cause)

	for name, view := range views {
		if !errors.Is(view.Err(), context.Canceled) || context.Cause(view) != cause {
			t.Fatalf("%s: err = %v, cause = %v", name, view.Err(), context.Cause(view))
		}
	}

	for range views {
		select {
		case <-fired:
		case <-time.After(5 * time.Second):
			t.Fatal("after-function did not fire on cancellation")
		}
	}

	select {
	case <-child.Done():
		if context.Cause(child) != cause {
			t.Fatalf("child cause = %v", context.Cause(child))
		}
	case <-time.After(5 * time.Second):
		t.Fatal("child of the routed context was not canceled")
	}
}

// A program that cannot reach host code never resolves a route, so its runs
// stay free of the route's allocation.
func TestHostUnreachableProgramResolvesNoRoute(t *testing.T) {
	plan, err := buildExecPlan(newPoolTestProgram())
	if err != nil {
		t.Fatal(err)
	}

	if plan.hostReachable {
		t.Fatal("a program without parameters or host functions was marked host-reachable")
	}
}
