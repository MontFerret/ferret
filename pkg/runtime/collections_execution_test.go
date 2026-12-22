package runtime_test

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"

	"github.com/MontFerret/ferret/v2/pkg/internal/invocation"
	"github.com/MontFerret/ferret/v2/pkg/internal/ownership"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

func TestExecutionConstructionClaims(t *testing.T) {
	owner, lender := newExecution(t, 1), newExecution(t, 1)
	request := invocation.Isolate(t.Context())
	permit := owner.PermitContext(request)
	issued := invocation.BindExecution(request, permit, nil)
	scope := invocation.NewConstructionScope(issued)
	var foreignCloses, releases int
	foreign := runtime.NewAcquisition(func() error {
		foreignCloses++

		return nil
	})
	if err := lender.Permit().Adopt(foreign); err != nil {
		t.Fatal(err)
	}

	settled := runtime.NewAcquisition(func() error { return nil })
	if err := settled.Close(); err != nil {
		t.Fatal(err)
	}

	fresh := runtime.NewAcquisition(func() error {
		releases++

		return nil
	})
	for _, tc := range []struct {
		handle *runtime.Acquisition
		want   error
	}{
		{foreign, runtime.ErrAcquisitionOwned},
		{settled, runtime.ErrAcquisitionSettled},
		{nil, runtime.ErrInvalidAcquisition},
		{fresh, nil},
	} {
		calls := 0
		list := &claimedList{runtime.NewArray(1), tc.handle}
		factory := declaredListFactory{declare: func(ctx context.Context) runtime.DestinationGrant[runtime.List] {
			calls++
			if ctx != request {
				t.Error("declaration received the admission scope")
			}

			return runtime.ManagedDestination(func(c context.Context) (runtime.List, error) {
				if c != request {
					t.Error("opener received the admission scope")
				}

				return list, nil
			})
		}}
		out, err := runtime.BuildCollection(scope, factory, func(ctx context.Context, dst runtime.List) error {
			if tc.want != nil || ctx != request || dst != list {
				t.Fatal("unexpected population")
			}

			return dst.Append(ctx, runtime.Int(1))
		})
		if calls != 1 || !errors.Is(err, tc.want) || (tc.want != nil && out != nil) || (tc.want == nil && out != list) {
			t.Fatalf("declarations=%d result=%T err=%v, want %v", calls, out, err, tc.want)
		}
	}

	if err := fresh.Close(); !errors.Is(err, runtime.ErrAcquisitionOwned) {
		t.Fatalf("lost canonical claim: %v", err)
	}

	permit.Seal()
	if err := owner.Drain(); err != nil || foreignCloses != 0 || releases != 1 {
		t.Fatalf("drain=%v foreign=%d releases=%d", err, foreignCloses, releases)
	}

	if err := lender.Drain(); err != nil || foreignCloses != 1 {
		t.Fatalf("lender drain=%v foreign=%d", err, foreignCloses)
	}
}

func TestExecutionConstructionIsolation(t *testing.T) {
	owner := newExecution(t, 1)
	request := invocation.Isolate(t.Context())
	permit := owner.PermitContext(request)
	issued := invocation.BindExecution(request, permit, nil)
	derived := context.WithValue(issued, presentationKey{}, 42)
	opened, declared := 0, 0
	factory := declaredListFactory{declare: func(ctx context.Context) runtime.DestinationGrant[runtime.List] {
		declared++
		if _, _, err := invocation.Authority(ctx); !errors.Is(err, ownership.ErrMissing) {
			t.Fatalf("declaration authority: %v", err)
		}

		return runtime.ManagedDestination(func(context.Context) (runtime.List, error) {
			opened++

			return nil, errors.New("unexpected open")
		})
	}}
	for _, scope := range []context.Context{issued, derived, invocation.NewConstructionScope(derived), request} {
		if _, err := runtime.BuildCollection(scope, factory, fill()); !errors.Is(err, runtime.ErrOwnershipUnavailable) {
			t.Fatalf("implicit scope %T: %v", scope, err)
		}
	}

	permit.Seal()
	if _, err := runtime.BuildCollection(invocation.NewConstructionScope(issued), factory, fill()); !errors.Is(err, runtime.ErrOwnershipUnavailable) {
		t.Fatalf("sealed scope: %v", err)
	}

	if err := owner.Drain(); err != nil || opened != 0 || declared != 5 {
		t.Fatalf("drain=%v opens=%d declarations=%d", err, opened, declared)
	}
}

// A direct build under a VM host's binding hands every callback the run's
// isolated request, even for a plain destination. Presentation values and
// cancellation survive; SDK authority does not.
func TestExecutionConstructionPlainIsolation(t *testing.T) {
	owner := newExecution(t, 1)
	request := invocation.Isolate(t.Context())
	issued := invocation.BindExecution(request, owner.PermitContext(request), nil)
	var presented any
	isolated := func(stage string, ctx context.Context) {
		t.Helper()
		if _, _, err := invocation.Authority(ctx); !errors.Is(err, ownership.ErrMissing) {
			t.Fatalf("%s authority: %v", stage, err)
		}

		if ctx.Value(presentationKey{}) != presented || ctx.Done() != request.Done() {
			t.Fatalf("%s did not receive the isolated request", stage)
		}
	}
	factory := declaredListFactory{declare: func(ctx context.Context) runtime.DestinationGrant[runtime.List] {
		isolated("declaration", ctx)

		return runtime.PlainDestination(func(ctx context.Context) (runtime.List, error) {
			isolated("opener", ctx)

			return runtime.NewArray(1), nil
		})
	}}
	populate := func(ctx context.Context, list runtime.List) error {
		isolated("population", ctx)

		return list.Append(ctx, runtime.Int(7))
	}
	for name, scope := range map[string]context.Context{
		"issued":  issued,
		"derived": context.WithValue(issued, presentationKey{}, 42),
	} {
		presented = scope.Value(presentationKey{})
		list, err := runtime.BuildCollection(scope, factory, populate)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}

		if length, err := list.Length(t.Context()); err != nil || length != 1 {
			t.Fatalf("%s length=%d err=%v", name, length, err)
		}
	}

	if err := owner.Drain(); err != nil {
		t.Fatal(err)
	}
}

func TestExecutionConstructionSealJoinsRollback(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		owner := newExecution(t, 1)
		request := invocation.Isolate(t.Context())
		permit := owner.PermitContext(request)
		scope := invocation.NewConstructionScope(invocation.BindExecution(request, permit, nil))
		src := newBlockedSource()
		done := make(chan error, 1)
		go func() {
			_, err := runtime.BuildCollection(scope, gatedDestination{src}, fill(runtime.Int(7)))
			done <- err
		}()

		synctest.Wait()
		if len(src.entered) != 1 || src.seen != request {
			t.Fatal("opener did not receive the isolated request")
		}

		expectExecutionCharged(t, owner, "opening")
		sealed := make(chan struct{}, 1)
		go func() {
			permit.Seal()
			sealed <- struct{}{}
		}()
		synctest.Wait()
		close(src.resume)
		synctest.Wait()
		if len(src.releasing) != 1 || len(sealed) != 0 || len(done) != 0 {
			t.Fatal("seal or construction completed before rollback")
		}

		expectExecutionCharged(t, owner, "rolling back")
		close(src.release)
		<-sealed
		if err := <-done; !errors.Is(err, runtime.ErrOwnershipUnavailable) || src.releases.Load() != 1 {
			t.Fatalf("rejected commit = %v, releases=%d", err, src.releases.Load())
		}

		probe, err := owner.Permit().Reserve()
		if err != nil {
			t.Fatal("slot not refunded", err)
		}

		if err := probe.Cancel(); err != nil {
			t.Fatal(err)
		}

		if err := owner.Drain(); err != nil {
			t.Fatal(err)
		}
	})
}

func TestExecutionConstructionRevokedOpenerAttribution(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		owner := newExecution(t, 1)
		request := invocation.Isolate(t.Context())
		permit := owner.PermitContext(request)
		scope := invocation.NewConstructionScope(invocation.BindExecution(request, permit, nil))
		attribution := &ownership.ConstructionAttribution{Context: scope}
		work := errors.New("opener failed")
		opened, resume := make(chan struct{}), make(chan struct{})
		factory := declaredListFactory{declare: func(context.Context) runtime.DestinationGrant[runtime.List] {
			return runtime.ManagedDestination(func(context.Context) (runtime.List, error) {
				close(opened)
				<-resume

				return nil, work
			})
		}}
		done := make(chan error, 1)
		go func() {
			_, err := runtime.BuildCollection(attribution, factory, fill())
			done <- err
		}()

		<-opened
		sealed := make(chan struct{})
		go func() {
			permit.Seal()
			close(sealed)
		}()
		synctest.Wait()
		close(resume)
		err := <-done
		<-sealed
		if !attribution.SourceFailed || !errors.Is(err, work) || !errors.Is(err, runtime.ErrOwnershipUnavailable) {
			t.Fatalf("source failure=%t, error=%v", attribution.SourceFailed, err)
		}

		if err := owner.Drain(); err != nil {
			t.Fatal(err)
		}
	})
}
