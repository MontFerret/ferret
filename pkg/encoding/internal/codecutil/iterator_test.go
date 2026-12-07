package codecutil_test

import (
	"context"
	"errors"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/encoding/internal/codecutil"
	"github.com/MontFerret/ferret/v2/pkg/internal/encodingownership"
	"github.com/MontFerret/ferret/v2/pkg/internal/invocation"
	"github.com/MontFerret/ferret/v2/pkg/internal/ownership"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

func TestIteratorBorrowsComparableValue(t *testing.T) {
	closes := 0
	source := acquiredIterator{closes: &closes}

	handle, err := codecutil.NewIterator(t.Context(), source)
	if err != nil {
		t.Fatal(err)
	}

	if err := handle.Close(); err != nil || closes != 0 {
		t.Fatalf("borrowed value identity: closes=%d err=%v", closes, err)
	}
}

func TestIteratorClosesDistinctNoncomparableValuesOnce(t *testing.T) {
	for _, mode := range []string{"value", "pointer"} {
		t.Run(mode, func(t *testing.T) {
			sourceCloses, iteratorCloses := 0, 0
			iterator := acquiredIterator{marker: []int{1}, closes: &iteratorCloses}
			source := acquiredIterator{iterator: iterator, marker: []int{1}, closes: &sourceCloses, ctx: t.Context()}
			input := runtime.Iterable(source)
			if mode == "pointer" {
				input = &source
			}

			handle, err := codecutil.NewIterator(t.Context(), input)
			if err != nil {
				t.Fatal(err)
			}

			for range 2 {
				if err := handle.Close(); err != nil {
					t.Fatal(err)
				}
			}

			if sourceCloses != 0 || iteratorCloses != 1 {
				t.Fatalf("ownership: source=%d iterator=%d", sourceCloses, iteratorCloses)
			}
		})
	}
}

func TestIteratorBorrowsNoncomparableResourceAliases(t *testing.T) {
	sourceCloses, iteratorCloses := 0, 0
	iterator := identifiedIterator{acquiredIterator: acquiredIterator{marker: []int{1}, closes: &iteratorCloses}, id: 1}
	source := identifiedIterator{acquiredIterator: acquiredIterator{iterator: iterator, marker: []int{2}, closes: &sourceCloses}, id: 1}

	handle, err := codecutil.NewIterator(t.Context(), source)
	if err != nil {
		t.Fatal(err)
	}

	if err := handle.Close(); err != nil || sourceCloses != 0 || iteratorCloses != 0 {
		t.Fatalf("borrowed identity: source=%d iterator=%d err=%v", sourceCloses, iteratorCloses, err)
	}
}

func TestIteratorAcquisitionFailureDoesNotOwnReturnedIterator(t *testing.T) {
	closes := 0
	failure := errors.New("acquisition failed")
	source := acquiredIterator{iterator: acquiredIterator{closes: &closes}, err: failure}

	handle, err := codecutil.NewIterator(t.Context(), source)
	if !errors.Is(err, failure) {
		t.Fatalf("lost acquisition error: %v", err)
	}

	if err := handle.Close(); err != nil || closes != 0 {
		t.Fatalf("failed acquisition took ownership: closes=%d err=%v", closes, err)
	}
}

func TestIteratorManagedResourceIdentity(t *testing.T) {
	for _, pair := range []string{"managed-source", "managed-iterator", "managed-alias", "independent-managed"} {
		t.Run(pair, func(t *testing.T) {
			var sourceCloses, iteratorCloses int
			sourceHandle := runtime.NewAcquisition(func() error { sourceCloses++; return nil })
			iterHandle := runtime.NewAcquisition(func() error { iteratorCloses++; return nil })
			wantIteratorCloses := 1

			var iter runtime.Iterator = managedIterator{handle: iterHandle}
			switch pair {
			case "managed-source":
				iter = identifiedIterator{acquiredIterator: acquiredIterator{closes: &iteratorCloses}, id: sourceHandle.ResourceID()}
			case "managed-alias":
				copied := *sourceHandle
				iter = managedIterator{handle: &copied}
				wantIteratorCloses = 0
			}

			sourceIter := acquiredIterator{iterator: iter, closes: &sourceCloses}
			var source runtime.Iterable = managedIterator{acquiredIterator: sourceIter, handle: sourceHandle}
			if pair == "managed-iterator" {
				source = identifiedIterator{acquiredIterator: sourceIter, id: iterHandle.ResourceID()}
			}

			handle, err := codecutil.NewIterator(t.Context(), source)
			if err != nil {
				t.Fatal(err)
			}

			for range 2 {
				if err := handle.Close(); err != nil {
					t.Fatal(err)
				}
			}

			if sourceCloses != 0 || iteratorCloses != wantIteratorCloses {
				t.Fatalf("source closes=%d, iterator closes=%d, want 0 and %d", sourceCloses, iteratorCloses, wantIteratorCloses)
			}
		})
	}
}

// Explicit traversal honors the producer's grant: a borrowed cursor and an
// undeclared iterator are loans, and a fresh cursor is reserved against the
// operation's issued authority before its factory runs, then settled once at
// handle close. The visitor context reaches the producer without authority.
func TestExplicitOpenIteratorHonorsCursorGrants(t *testing.T) {
	owner, err := ownership.NewExecution(1)
	if err != nil {
		t.Fatal(err)
	}
	visitor := context.WithValue(t.Context(), struct{}{}, "visitor")
	var legacyCloses, borrowedCloses, freshCloses, rejectedCloses int
	legacy := acquiredIterator{iterator: acquiredIterator{closes: &legacyCloses}, closes: &legacyCloses}
	borrowed := &grantedIterable{grant: func(context.Context) (runtime.CursorGrant, error) {
		return runtime.BorrowedCursor(acquiredIterator{closes: &borrowedCloses}), nil
	}}
	var factoryCtx context.Context
	opens := 0
	fresh := &grantedIterable{grant: func(context.Context) (runtime.CursorGrant, error) {
		return runtime.FreshCursor(func(ctx context.Context) (runtime.Iterator, error) {
			opens++
			factoryCtx = ctx

			return acquiredIterator{closes: &freshCloses}, nil
		}), nil
	}}
	rejected := &grantedIterable{grant: func(context.Context) (runtime.CursorGrant, error) {
		return runtime.FreshCursor(func(context.Context) (runtime.Iterator, error) {
			t.Fatal("factory ran without capacity")

			return acquiredIterator{closes: &rejectedCloses}, nil
		}), nil
	}}

	marked := encodingownership.WithExplicitTraversal(t.Context())
	_, err = invocation.Invoke(marked, owner, func(call runtime.CallContext) (runtime.Value, error) {
		op, err := codecutil.NewOperation(call, "input", "input")
		if err != nil {
			return nil, err
		}
		op.BindTraversal()

		handle, err := op.OpenIterator(visitor, legacy)
		if err != nil {
			return nil, err
		}
		if err := handle.Close(); err != nil || legacyCloses != 0 {
			t.Fatalf("undeclared iterator released: closes=%d err=%v", legacyCloses, err)
		}

		handle, err = op.OpenIterator(visitor, borrowed)
		if err != nil {
			return nil, err
		}
		if err := handle.Close(); err != nil || borrowedCloses != 0 || borrowed.grantCtx != visitor {
			t.Fatalf("borrowed grant: closes=%d err=%v visitor=%t", borrowedCloses, err, borrowed.grantCtx == visitor)
		}

		handle, err = op.OpenIterator(visitor, fresh)
		if err != nil {
			return nil, err
		}
		if _, ok := factoryCtx.(runtime.CallContext); ok || factoryCtx != visitor {
			t.Fatal("factory received admission authority or lost the visitor context")
		}

		// The result account holds the open cursor; another fresh grant is
		// refused before its factory runs.
		if _, err := op.OpenIterator(visitor, rejected); !errors.Is(err, runtime.ErrAcquisitionLimit) {
			t.Fatalf("second fresh cursor = %v", err)
		}

		for range 2 {
			if err := handle.Close(); err != nil {
				t.Fatal(err)
			}
		}
		if opens != 1 || freshCloses != 1 {
			t.Fatalf("fresh cursor opens=%d closes=%d", opens, freshCloses)
		}

		// Settlement returned the slot.
		handle, err = op.OpenIterator(visitor, fresh)
		if err != nil {
			return nil, err
		}

		return runtime.None, handle.Close()
	})
	if err != nil {
		t.Fatal(err)
	}

	if opens != 2 || freshCloses != 2 || rejectedCloses != 0 {
		t.Fatalf("opens=%d fresh closes=%d rejected closes=%d", opens, freshCloses, rejectedCloses)
	}

	if err := owner.Drain(); err != nil {
		t.Fatal(err)
	}
}

// The operation's issued context alone decides admission for explicit
// traversal. A replacement visitor context, whether unrelated to the operation
// or derived from it, reaches the producer unchanged but cannot hide the
// operation's cancellation, outlive its invocation or open a second budget.
func TestExplicitOpenIteratorKeepsOperationAuthority(t *testing.T) {
	type presentation struct{}
	cause := errors.New("operation canceled")
	owner, err := ownership.NewExecution(1)
	if err != nil {
		t.Fatal(err)
	}
	var borrowedCloses, freshCloses, opens int
	var factoryCtx context.Context
	borrowed := &grantedIterable{grant: func(context.Context) (runtime.CursorGrant, error) {
		return runtime.BorrowedCursor(acquiredIterator{closes: &borrowedCloses}), nil
	}}
	fresh := &grantedIterable{grant: func(context.Context) (runtime.CursorGrant, error) {
		return runtime.FreshCursor(func(ctx context.Context) (runtime.Iterator, error) {
			opens++
			factoryCtx = ctx

			return acquiredIterator{closes: &freshCloses}, nil
		}), nil
	}}
	replacement := context.WithValue(context.Background(), presentation{}, "replacement")
	parent, cancel := context.WithCancelCause(encodingownership.WithExplicitTraversal(t.Context()))
	defer cancel(nil)

	var op codecutil.Operation
	_, err = invocation.Invoke(parent, owner, func(call runtime.CallContext) (runtime.Value, error) {
		var err error
		if op, err = codecutil.NewOperation(call, "input", "input"); err != nil {
			return nil, err
		}
		op.BindTraversal()

		for name, visitor := range map[string]context.Context{
			"replacement": replacement,
			"derived":     context.WithValue(call, presentation{}, "derived"),
		} {
			handle, err := op.OpenIterator(visitor, fresh)
			if err != nil {
				return nil, err
			}
			if factoryCtx != visitor || factoryCtx.Value(presentation{}) != name || fresh.grantCtx != visitor {
				t.Fatalf("%s visitor: producer lost its presentation context", name)
			}

			// The fresh cursor is charged to the operation's account, not to
			// one the visitor context could bring.
			if _, err := op.OpenIterator(visitor, fresh); !errors.Is(err, runtime.ErrAcquisitionLimit) {
				t.Fatalf("%s visitor: second fresh cursor = %v", name, err)
			}
			if err := handle.Close(); err != nil {
				return nil, err
			}
		}
		if opens != 2 || freshCloses != 2 {
			t.Fatalf("fresh cursor opens=%d closes=%d", opens, freshCloses)
		}

		cancel(cause)
		if _, err := op.OpenIterator(replacement, fresh); !errors.Is(err, context.Canceled) || !errors.Is(err, cause) {
			t.Fatalf("canceled operation with an uncanceled visitor = %v", err)
		}

		handle, err := op.OpenIterator(replacement, borrowed)
		if err != nil {
			return nil, err
		}

		return runtime.None, handle.Close()
	})
	if err != nil {
		t.Fatal(err)
	}

	// The invocation returned: fresh admission is unavailable, while a loan
	// still needs none.
	if _, err := op.OpenIterator(replacement, fresh); !errors.Is(err, runtime.ErrOwnershipUnavailable) {
		t.Fatalf("fresh cursor after the operation's invocation = %v", err)
	}

	handle, err := op.OpenIterator(replacement, borrowed)
	if err != nil {
		t.Fatal(err)
	}
	if err := handle.Close(); err != nil || borrowedCloses != 0 || opens != 2 || freshCloses != 2 {
		t.Fatalf("after return: err=%v borrowed closes=%d opens=%d fresh closes=%d", err, borrowedCloses, opens, freshCloses)
	}

	if err := owner.Drain(); err != nil {
		t.Fatal(err)
	}
}
