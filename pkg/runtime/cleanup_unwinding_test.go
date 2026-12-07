package runtime_test

import (
	"context"
	"errors"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/internal/cleanup"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

// captureFallback records what reaches the diagnostic fallback during a test.
func captureFallback(t *testing.T) *[]error {
	t.Helper()

	var reported []error

	t.Cleanup(cleanup.SetFallback(func(err error) { reported = append(reported, err) }))

	return &reported
}

func recoverFrom(fn func()) (recovered any) {
	defer func() { recovered = recover() }()

	fn()

	return nil
}

// A private traversal that a panic unwinds cannot return its release failure.
// The failure goes to the execution boundary its context belongs to, the
// panic keeps its payload, and the cursor is still released exactly once.
func TestPrivateTraversalPanicRoutesReleaseFailureToItsBoundary(t *testing.T) {
	releaseErr := errors.New("release failed")
	payload := errors.New("read panicked")

	for name, traverse := range traversals(asList) {
		if name == "OpenCursor" {
			// The fixture's explicit cursor loop is caller code, not a
			// Ferret private operation.
			continue
		}

		t.Run(name, func(t *testing.T) {
			fallback := captureFallback(t)
			scope := cleanup.NewScope(nil)
			src := freshSource(func() *countingCursor {
				return &countingCursor{values: ints(1), readPanic: payload, closeErr: releaseErr}
			})

			recovered := recoverFrom(func() { _ = traverse(cleanup.WithScope(t.Context(), scope), src) })
			if recovered != payload {
				t.Fatalf("panic = %v, want the original payload", recovered)
			}

			if src.last.closes != 1 || src.live != 0 {
				t.Fatalf("closes=%d live=%d; want one release", src.last.closes, src.live)
			}

			pending := scope.Seal()
			if !errors.Is(pending, releaseErr) || len(joinedLeaves(pending)) != 1 {
				t.Fatalf("boundary received %v, want the release failure once", pending)
			}

			if len(*fallback) != 0 {
				t.Fatalf("failure delivered to its boundary was also reported: %v", *fallback)
			}
		})
	}
}

// Without an enclosing boundary the failure of a standalone Go call goes to
// the diagnostic fallback, once.
func TestStandalonePrivateTraversalPanicReportsReleaseFailure(t *testing.T) {
	releaseErr := errors.New("release failed")
	payload := errors.New("read panicked")
	fallback := captureFallback(t)
	src := freshSource(func() *countingCursor {
		return &countingCursor{values: ints(1), readPanic: payload, closeErr: releaseErr}
	})

	if recovered := recoverFrom(func() { _ = runtime.ForEach(t.Context(), src, visitAll) }); recovered != payload {
		t.Fatalf("panic = %v, want the original payload", recovered)
	}

	if len(*fallback) != 1 || !errors.Is((*fallback)[0], releaseErr) {
		t.Fatalf("fallback received %v, want the release failure once", *fallback)
	}
}

// A release failure that the traversal returns is not also delivered to a
// diagnostic route.
func TestPrivateTraversalReturnedReleaseFailureIsNotReported(t *testing.T) {
	readErr, releaseErr := errors.New("read failed"), errors.New("release failed")
	fallback := captureFallback(t)
	scope := cleanup.NewScope(nil)
	src := freshSource(func() *countingCursor { return &countingCursor{nextErr: readErr, closeErr: releaseErr} })

	err := runtime.ForEach(cleanup.WithScope(t.Context(), scope), src, visitAll)

	leaves := joinedLeaves(err)
	if len(leaves) != 2 || !errors.Is(leaves[0], readErr) || !errors.Is(leaves[1], releaseErr) {
		t.Fatalf("error = %v, want the read failure followed by the release failure", err)
	}

	if pending := scope.Seal(); pending != nil || len(*fallback) != 0 {
		t.Fatalf("returned failure was also routed: scope=%v fallback=%v", pending, *fallback)
	}
}

// An undeclared closable iterator keeps the alpha release rule and follows
// the same routing, with a release panic kept as a structured cleanup error.
func TestUndeclaredTraversalPanicRoutesReleasePanic(t *testing.T) {
	payload, releasePayload := errors.New("callback panicked"), errors.New("release panicked")
	scope := cleanup.NewScope(nil)
	cursor := &countingCursor{values: ints(1, 2), closePanic: releasePayload}
	src := undeclaredSource{cursor}

	recovered := recoverFrom(func() {
		_ = runtime.ForEach(cleanup.WithScope(t.Context(), scope), src, func(context.Context, runtime.Value, runtime.Value) (runtime.Boolean, error) {
			panic(payload)
		})
	})
	if recovered != payload {
		t.Fatalf("panic = %v, want the callback payload", recovered)
	}

	var cleanupPanic *runtime.CleanupPanic

	pending := scope.Seal()
	if !errors.As(pending, &cleanupPanic) || cleanupPanic.Payload != releasePayload || len(cleanupPanic.Stack) == 0 {
		t.Fatalf("boundary received %v, want the release panic with its stack", pending)
	}

	if cursor.closes != 1 {
		t.Fatalf("closes = %d, want one", cursor.closes)
	}
}

// A destination whose population panics is rolled back once and its rollback
// failure follows the panic to the boundary, for both factory paths.
func TestBuildCollectionPanicRoutesRollbackFailure(t *testing.T) {
	payload, releaseErr := errors.New("append panicked"), errors.New("release failed")

	for _, declared := range []bool{false, true} {
		t.Run(map[bool]string{false: "plain", true: "managed"}[declared], func(t *testing.T) {
			fallback := captureFallback(t)
			scope := cleanup.NewScope(nil)
			source := &closableList{Array: runtime.NewArray(0), appendPanic: payload, closeErr: releaseErr, declared: declared}

			recovered := recoverFrom(func() {
				_, _ = runtime.BuildCollection(cleanup.WithScope(t.Context(), scope), runtime.Factory[runtime.List](source), fill(runtime.Int(1)))
			})
			if recovered != payload {
				t.Fatalf("panic = %v, want the original payload", recovered)
			}

			if source.created.closes != 1 {
				t.Fatalf("destination closes = %d, want one", source.created.closes)
			}

			pending := scope.Seal()
			if !errors.Is(pending, releaseErr) || len(joinedLeaves(pending)) != 1 || len(*fallback) != 0 {
				t.Fatalf("boundary received %v (fallback %v), want the rollback failure once", pending, *fallback)
			}
		})
	}
}

type undeclaredSource struct{ cursor *countingCursor }

func (s undeclaredSource) Iterate(context.Context) (runtime.Iterator, error) { return s.cursor, nil }

// joinedLeaves returns the leaves of an errors.Join tree in order.
func joinedLeaves(err error) []error {
	if err == nil {
		return nil
	}

	joined, ok := err.(interface{ Unwrap() []error })
	if !ok {
		return []error{err}
	}

	var leaves []error
	for _, child := range joined.Unwrap() {
		leaves = append(leaves, joinedLeaves(child)...)
	}

	return leaves
}
