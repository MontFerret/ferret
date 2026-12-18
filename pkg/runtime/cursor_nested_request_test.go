package runtime_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/MontFerret/ferret/v2/pkg/internal/invocation"
	"github.com/MontFerret/ferret/v2/pkg/internal/ownership"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

// Generic bindings are used by result conversion and standalone SDK owners.
// Neither they nor an independent call should inherit an enclosing VM scan.
func TestManagedCursorRequestNestedBoundaries(t *testing.T) {
	owner := newExecution(t, 1)
	parent := invocation.Isolate(afterFuncContext{t.Context()})
	permit := owner.PermitContext(parent)
	issued := invocation.BindExecution(parent, permit, nil)
	bound, other := invocation.Bind(issued, owner, nil)
	defer func() {
		other.Seal()
		permit.Seal()
		if err := owner.Drain(); err != nil {
			t.Error(err)
		}
	}()

	check := func(ctx context.Context, wantManaged bool) {
		t.Helper()
		for _, req := range []context.Context{ctx, context.WithValue(ctx, presentationKey{}, 42)} {
			if got, managed := ownership.ManagedCursorRequest(req); managed != wantManaged || got != req {
				t.Fatalf("%T: managed=%t, request replaced=%t", ctx, managed, got != req)
			}
		}
	}
	check(parent, true)
	check(ownership.CursorRequest(issued), true)
	check(runtime.NewDirectCallContext(parent), false)
	check(bound, false)
	invoke(t, issued, owner, func(call runtime.CallContext) {
		check(call, false)
	})
}

func TestExecutionCursorPrivateRequest(t *testing.T) {
	owner := newExecution(t, 1)
	deadline := time.Now().Add(time.Hour)
	base, stop := context.WithDeadline(t.Context(), deadline)
	defer stop()
	parent := invocation.Isolate(afterFuncContext{base})
	permit := owner.PermitContext(parent)
	issued := invocation.BindExecution(parent, permit, nil)
	defer func() {
		permit.Seal()
		if err := owner.Drain(); err != nil {
			t.Error(err)
		}
	}()

	op, err := permit.Private()
	if err != nil {
		t.Fatal(err)
	}
	private, inner := invocation.BindPrivate(issued, op, nil)
	defer func() {
		inner.Seal()
		if err := op.Drain(); err != nil {
			t.Error(err)
		}
	}()

	if ownership.CursorRequest(private) != parent {
		t.Fatal("private binding did not reuse the isolated run request")
	}
	for _, ctx := range []context.Context{private, ownership.CursorRequest(private)} {
		if _, ok := ctx.(interface{ AfterFunc(func()) func() bool }); !ok {
			t.Fatalf("%T lost AfterFunc", ctx)
		}
	}
	request, cancel := context.WithCancelCause(context.WithValue(private, presentationKey{}, 42))
	defer cancel(nil)
	check := func(t *testing.T, ctx context.Context) {
		t.Helper()
		if _, _, err := invocation.Authority(ctx); !errors.Is(err, ownership.ErrMissing) {
			t.Fatalf("callback inherited private authority: %v", err)
		}
		if d, ok := ctx.Deadline(); !ok || d != deadline || ctx.Done() != request.Done() {
			t.Fatal("callback lost the private request lifetime")
		}
		if again, managed := ownership.ManagedCursorRequest(ctx); !managed || again != ctx || ctx.Value(presentationKey{}) != 42 {
			t.Fatal("callback lost its request or borrowing rules")
		}
	}
	for name, traverse := range traversals(asList) {
		t.Run(name, func(t *testing.T) {
			loan := &requestCursor{countingCursor: &countingCursor{values: ints(10)}, check: func(ctx context.Context) { check(t, ctx) }}
			src := &grantSource{grant: func(ctx context.Context) (runtime.CursorGrant, error) {
				check(t, ctx)

				return runtime.BorrowedCursor(loan), nil
			}}
			if err := traverse(request, src); err != nil || src.grants != 1 || loan.reads == 0 || loan.closes != 0 {
				t.Fatalf("err=%v grants=%d reads=%d closes=%d", err, src.grants, loan.reads, loan.closes)
			}
		})
	}

	c := &countingCursor{}
	starts := 0
	fresh := &grantSource{grant: func(ctx context.Context) (runtime.CursorGrant, error) {
		check(t, ctx)

		return runtime.FreshCursor(func(ctx context.Context) (runtime.Iterator, error) {
			check(t, ctx)
			starts++

			return c, nil
		}), nil
	}}
	for _, scope := range []context.Context{private, request, ownership.CursorRequest(request)} {
		if _, err := runtime.OpenScopedCursor(scope, request, fresh); !errors.Is(err, runtime.ErrOwnershipUnavailable) || starts != 0 {
			t.Fatalf("scope=%T err=%v starts=%d", scope, err, starts)
		}
	}
	cursor, err := runtime.OpenScopedCursor(issued, request, fresh)
	if err != nil || starts != 1 {
		t.Fatalf("explicit issuer: err=%v starts=%d", err, starts)
	}
	if err := cursor.Close(); err != nil || c.closes != 1 {
		t.Fatalf("err=%v releases=%d", err, c.closes)
	}
	if got, _, err := invocation.Authority(request); err != nil || got != inner {
		t.Fatal("operation lost its private authority")
	}

	isolated := ownership.CursorRequest(request)
	cause := errors.New("cancel private scan")
	cancel(cause)
	if context.Cause(isolated) != cause {
		t.Fatal("isolated callback lost cancellation cause")
	}
}
