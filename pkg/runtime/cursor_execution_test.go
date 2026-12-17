package runtime_test

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"github.com/MontFerret/ferret/v2/pkg/internal/invocation"
	"github.com/MontFerret/ferret/v2/pkg/internal/ownership"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

// Probe through both families that use openPrivate. Neither must get
// independent capacity while the cursor is opening or rolling back.
func expectExecutionCharged(t *testing.T, owner ownership.Owner, when string) {
	t.Helper()

	for _, op := range privateOperations {
		expectCharged(t, op, owner, when)
	}
}

func TestExecutionCursorPendingOpen(t *testing.T) {
	for _, phase := range []string{"issuer cancellation", "request cancellation", "seal"} {
		t.Run(phase, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				owner := newExecution(t, 1)
				parent, stop := context.WithCancelCause(t.Context())
				defer stop(nil)
				permit := owner.PermitContext(parent)
				issued := invocation.BindExecution(invocation.Isolate(parent), permit, nil)
				request, cancel := context.WithCancelCause(context.WithoutCancel(issued))
				defer cancel(nil)
				cause := errors.New("abort open")
				src := newBlockedSource()
				done := make(chan error, 1)
				go func() {
					c, err := runtime.OpenScopedCursor(issued, request, src)
					if c.Iterator() != nil {
						t.Error("late cursor escaped")
						_ = c.Close()
					}
					done <- err
				}()

				synctest.Wait()
				if len(src.entered) != 1 {
					t.Fatal("factory did not start")
				}

				expectExecutionCharged(t, owner, "pending factory")
				sealed := make(chan struct{})
				switch phase {
				case "seal":
					go func() {
						permit.Seal()
						close(sealed)
					}()
					synctest.Wait()
				case "issuer cancellation":
					stop(cause)
				default:
					cancel(cause)
				}

				close(src.resume)
				synctest.Wait()
				if len(src.releasing) != 1 || len(done) != 0 {
					t.Fatalf("rollback=%d completed=%d", len(src.releasing), len(done))
				}
				select {
				case <-sealed:
					t.Fatal("seal returned during rollback")
				default:
				}

				expectExecutionCharged(t, owner, "blocked rollback")
				close(src.release)
				err := <-done
				if phase == "seal" {
					<-sealed
					if !errors.Is(err, runtime.ErrOwnershipUnavailable) {
						t.Fatalf("revoked commit = %v", err)
					}
				} else if !errors.Is(err, context.Canceled) || !errors.Is(err, cause) {
					t.Fatalf("canceled commit = %v", err)
				}

				permit.Seal()
				if src.starts.Load() != 1 || src.releases.Load() != 1 {
					t.Fatalf("starts=%d releases=%d", src.starts.Load(), src.releases.Load())
				}

				probe, err := owner.Permit().Reserve()
				if err != nil {
					t.Fatal("slot was not refunded after rollback", err)
				}

				if err := probe.Cancel(); err != nil {
					t.Fatal(err)
				}

				if err := owner.Drain(); err != nil {
					t.Fatal(err)
				}
			})
		})
	}
}

func TestExecutionCursorScope(t *testing.T) {
	owner := newExecution(t, 1)
	deadline := time.Now().Add(time.Hour)
	parent, cancel := context.WithDeadline(t.Context(), deadline)
	defer cancel()
	permit := owner.PermitContext(parent)
	issued := invocation.BindExecution(invocation.Isolate(parent), permit, nil)
	visitor := context.WithValue(issued, presentationKey{}, 42)
	check := func(ctx context.Context) {
		t.Helper()
		if d, ok := ctx.Deadline(); !ok || d != deadline || ctx.Done() != visitor.Done() || ctx.Value(presentationKey{}) != 42 {
			t.Fatal("producer lost its request")
		}

		if _, _, err := invocation.Authority(ctx); !errors.Is(err, ownership.ErrMissing) || !ownership.DerivesFromManaged(ctx) {
			t.Fatal("producer gained SDK authority or lost managed origin")
		}
	}
	c := &countingCursor{}
	source := &grantSource{grant: func(ctx context.Context) (runtime.CursorGrant, error) {
		check(ctx)
		return runtime.FreshCursor(func(ctx context.Context) (runtime.Iterator, error) {
			check(ctx)
			return c, nil
		}), nil
	}}
	cur, err := runtime.OpenScopedCursor(issued, visitor, source)
	if err != nil {
		t.Fatal(err)
	}

	expectExecutionCharged(t, owner, "live cursor")
	if err := cur.Close(); err != nil || c.closes != 1 {
		t.Fatalf("close=%v releases=%d", err, c.closes)
	}

	other := &gatedSource{}
	if _, err := runtime.OpenStream(issued, other, tick); !errors.Is(err, runtime.ErrOwnershipUnavailable) {
		t.Fatalf("cursor admission enabled streams: %v", err)
	}

	if _, err := runtime.BuildCollection(issued, runtime.Factory[runtime.List](gatedDestination{source: other}), fill()); !errors.Is(err, runtime.ErrOwnershipUnavailable) {
		t.Fatalf("cursor admission enabled construction: %v", err)
	}

	if _, err := runtime.OpenCursor(issued, other); !errors.Is(err, runtime.ErrOwnershipUnavailable) || other.starts.Load() != 0 {
		t.Fatalf("implicit scope=%v factory starts=%d", err, other.starts.Load())
	}

	permit.Seal()
	if _, err := runtime.OpenScopedCursor(issued, issued, other); !errors.Is(err, runtime.ErrOwnershipUnavailable) || other.starts.Load() != 0 {
		t.Fatalf("stale scope=%v factory starts=%d", err, other.starts.Load())
	}

	if err := owner.Drain(); err != nil {
		t.Fatal(err)
	}
}

func TestExecutionCursorRefusesConflictingClaims(t *testing.T) {
	owner, lender := newExecution(t, 1), newExecution(t, 1)
	permit := owner.PermitContext(t.Context())
	issued := invocation.BindExecution(invocation.Isolate(t.Context()), permit, nil)
	foreign, settled := newManagedCursor(&countingCursor{}), newManagedCursor(&countingCursor{})
	if err := lender.Permit().Adopt(foreign); err != nil {
		t.Fatal(err)
	}

	if err := settled.Close(); err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		cursor runtime.Iterator
		want   error
	}{
		{foreign, runtime.ErrAcquisitionOwned},
		{settled, runtime.ErrAcquisitionSettled},
		{(*managedCursor)(nil), runtime.ErrInvalidAcquisition},
	} {
		src := &grantSource{grant: func(context.Context) (runtime.CursorGrant, error) {
			return runtime.FreshCursor(func(context.Context) (runtime.Iterator, error) { return tc.cursor, nil }), nil
		}}
		cur, err := runtime.OpenScopedCursor(issued, issued, src)
		if !errors.Is(err, tc.want) || cur.Iterator() != nil || src.grants != 1 {
			t.Fatalf("grant=%d cursor=%v err=%v, want %v", src.grants, cur.Iterator(), err, tc.want)
		}
	}

	next, err := runtime.OpenScopedCursor(issued, issued, &gatedSource{})
	if err != nil {
		t.Fatal("slot lost on refusal", err)
	}

	if err := next.Close(); err != nil {
		t.Fatal(err)
	}

	permit.Seal()
	if err := owner.Drain(); err != nil || foreign.closes != 0 || settled.closes != 1 {
		t.Fatalf("invalid release: foreign=%d settled=%d err=%v", foreign.closes, settled.closes, err)
	}

	if err := lender.Drain(); err != nil || foreign.closes != 1 {
		t.Fatalf("lender release=%d err=%v", foreign.closes, err)
	}
}

type requestCursor struct {
	*countingCursor
	check func(context.Context)
}

func (c *requestCursor) Next(ctx context.Context) (runtime.Value, runtime.Value, error) {
	c.check(ctx)

	return c.countingCursor.Next(ctx)
}

func TestExecutionCursorImplicitRequest(t *testing.T) {
	owner := newExecution(t, 1)
	request := invocation.Isolate(context.WithValue(t.Context(), presentationKey{}, 42))
	permit := owner.PermitContext(request)
	issued := invocation.BindExecution(request, permit, nil)
	check := func(ctx context.Context) {
		t.Helper()
		if ctx != request || ctx.Value(presentationKey{}) != 42 || ctx.Done() != issued.Done() {
			t.Fatal("lost the original isolated request")
		}
		if _, _, err := invocation.Authority(ctx); !errors.Is(err, ownership.ErrMissing) {
			t.Fatal("callback inherited the registered function's SDK authority")
		}
	}
	c := &requestCursor{countingCursor: &countingCursor{values: ints(10, 20)}, check: check}
	source := &grantSource{grant: func(ctx context.Context) (runtime.CursorGrant, error) {
		check(ctx)

		return runtime.BorrowedCursor(c), nil
	}}
	visits := 0
	visit := func(ctx context.Context, _, _ runtime.Value) (runtime.Boolean, error) {
		check(ctx)
		visits++

		return false, nil
	}
	if err := runtime.ForEach(issued, source, visit); err != nil {
		t.Fatal(err)
	}
	if err := runtime.ForEachIter(issued, c, visit); err != nil {
		t.Fatal(err)
	}
	if source.grants != 1 || c.reads != 2 || visits != 2 || c.closes != 0 {
		t.Fatalf("grants=%d reads=%d visits=%d closes=%d", source.grants, c.reads, visits, c.closes)
	}

	permit.Seal()
	if err := owner.Drain(); err != nil {
		t.Fatal(err)
	}
}

// A derived request still belongs to the host, but its callbacks get only
// the request lifetime and values. Only the original issuer can open fresh.
func TestExecutionCursorDerivedRequest(t *testing.T) {
	owner := newExecution(t, 1)
	parent := invocation.Isolate(t.Context())
	permit := owner.PermitContext(parent)
	defer func() {
		permit.Seal()
		if err := owner.Drain(); err != nil {
			t.Error(err)
		}
	}()

	issued := invocation.BindExecution(parent, permit, nil)
	deadline := time.Now().Add(time.Hour)
	child, stop := context.WithDeadline(context.WithValue(issued, presentationKey{}, 42), deadline)
	defer stop()
	request, cancel := context.WithCancelCause(child)
	defer cancel(nil)
	var callbacks []context.Context
	check := func(ctx context.Context) {
		t.Helper()
		callbacks = append(callbacks, ctx)
		if d, ok := ctx.Deadline(); !ok || d != deadline || ctx.Done() != request.Done() || ctx.Value(presentationKey{}) != 42 {
			t.Error("lost derived request")
		}
		if _, _, err := invocation.Authority(ctx); !errors.Is(err, ownership.ErrMissing) || !ownership.DerivesFromManaged(ctx) {
			t.Error("callback inherited SDK authority or lost managed origin")
		}
	}

	loan := &requestCursor{countingCursor: &countingCursor{values: ints(1, 2)}, check: check}
	source := &grantSource{grant: func(ctx context.Context) (runtime.CursorGrant, error) {
		check(ctx)

		return runtime.BorrowedCursor(loan), nil
	}}
	visit := func(ctx context.Context, _, _ runtime.Value) (runtime.Boolean, error) {
		check(ctx)

		return false, nil
	}
	if err := runtime.ForEach(request, source, visit); err != nil {
		t.Fatal(err)
	}
	if err := runtime.ForEachIter(request, loan, visit); err != nil {
		t.Fatal(err)
	}
	if len(callbacks) != 5 || loan.closes != 0 {
		t.Fatalf("callbacks=%d loan closes=%d", len(callbacks), loan.closes)
	}

	starts := 0
	fresh := &grantSource{grant: func(ctx context.Context) (runtime.CursorGrant, error) {
		check(ctx)

		return runtime.FreshCursor(func(ctx context.Context) (runtime.Iterator, error) {
			check(ctx)
			starts++

			return &countingCursor{}, nil
		}), nil
	}}
	if _, err := runtime.OpenScopedCursor(request, request, fresh); !errors.Is(err, runtime.ErrOwnershipUnavailable) || starts != 0 {
		t.Fatalf("derived scope: error=%v starts=%d", err, starts)
	}
	c, err := runtime.OpenScopedCursor(issued, request, fresh)
	if err != nil || starts != 1 {
		t.Fatalf("explicit scope: error=%v starts=%d", err, starts)
	}
	if err := c.Close(); err != nil {
		t.Fatal(err)
	}
	if p, _, err := invocation.Authority(request); err != nil || p != permit {
		t.Fatal("host lost its original authority")
	}

	// A nested binding, direct call or isolated callback stops the outer
	// host's projection even when a Go wrapper sits above that boundary.
	nested, innerPermit := invocation.Bind(request, owner, nil)
	defer innerPermit.Seal()
	for _, boundary := range []context.Context{nested, runtime.NewDirectCallContext(request), invocation.Isolate(request)} {
		wrapped := context.WithValue(boundary, presentationKey{}, 7)
		if ownership.CursorRequest(wrapped) != wrapped {
			t.Fatal("outer host projection crossed a call boundary")
		}
	}

	cause := errors.New("request ended")
	cancel(cause)
	for _, ctx := range callbacks {
		if ctx.Err() != context.Canceled || context.Cause(ctx) != cause {
			t.Error("lost cancellation cause")
		}
	}
}
