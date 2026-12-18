package collections_test

import (
	"context"
	"errors"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/internal/invocation"
	"github.com/MontFerret/ferret/v2/pkg/internal/ownership"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/sdk"
	"github.com/MontFerret/ferret/v2/pkg/stdlib/collections"
)

type countProvider struct {
	*scanSource
	grants int
}

func (s *countProvider) CursorGrant(ctx context.Context) (runtime.CursorGrant, error) {
	s.grants++
	if s.expected != ctx {
		return runtime.CursorGrant{}, errors.New("grant did not receive isolated I/O context")
	}

	return runtime.FreshCursor(s.scanSource.Iterate), nil
}

func TestManagedCountAdmission(t *testing.T) {
	request := invocation.Isolate(t.Context())
	owner, err := ownership.NewExecution(1)
	if err != nil {
		t.Fatal(err)
	}
	permit := owner.PermitContext(request)
	ctx := invocation.BindExecution(request, permit, nil)
	src := &countProvider{scanSource: &scanSource{expected: request, values: []runtime.Value{runtime.Int(17)}}}
	src.onClose = func() {
		if _, err := permit.Reserve(); !errors.Is(err, sdk.ErrResourceLimit) {
			t.Errorf("slot released before close finished: %v", err)
		}
	}

	wrapped := sdk.NewIterableValue(sdk.NewIterableValue(src))
	if v, err := collections.Count(ctx, wrapped); v != runtime.Int(1) || err != nil || src.grants != 1 ||
		src.iterations != 1 || src.nexts != 2 || src.closes != 1 || src.sourceCloses != 0 {
		t.Fatalf("scan=%v err=%v grants=%d source=%+v", v, err, src.grants, src.scanSource)
	}

	ticket, err := permit.Reserve()
	if err != nil {
		t.Fatal(err)
	}

	if v, err := collections.Count(ctx, wrapped); !errors.Is(err, sdk.ErrResourceLimit) || v != runtime.ZeroInt ||
		src.grants != 2 || src.iterations != 1 || src.closes != 1 {
		t.Fatalf("refusal=%v err=%v grants=%d source=%+v", v, err, src.grants, src.scanSource)
	}

	loan := &scanSource{expected: request, values: []runtime.Value{runtime.True}}
	if v, err := collections.Count(ctx, sdk.NewIterableValue(loan)); err != nil || v != runtime.Int(1) ||
		loan.iterations != 1 || loan.closes != 0 || loan.sourceCloses != 0 {
		t.Fatalf("loan=%v err=%v source=%+v", v, err, loan)
	}

	measured := &measuredSource{scanSource: &scanSource{expected: request}, length: 37}
	if v, err := collections.Count(ctx, measured); err != nil || v != runtime.Int(37) ||
		measured.lengthCalls != 1 || measured.iterations != 0 {
		t.Fatalf("measurement=%v err=%v source=%+v", v, err, measured)
	}

	if err := ticket.Cancel(); err != nil {
		t.Fatal(err)
	}
	permit.Seal()
	if err := owner.Drain(); err != nil {
		t.Fatal(err)
	}

	// Ordinary calls still apply ForEach's legacy release rule.
	loan.expected = t.Context()
	if _, err := collections.Count(t.Context(), loan); err != nil || loan.closes != 1 || loan.sourceCloses != 0 {
		t.Fatalf("standalone count: %v source=%+v", err, loan)
	}
}

func TestManagedCountGoPanic(t *testing.T) {
	work, fault := errors.New("work"), errors.New("cleanup")
	owner, err := ownership.NewExecution(1)
	if err != nil {
		t.Fatal(err)
	}
	request := invocation.Isolate(t.Context())
	permit := owner.PermitContext(request)
	var reports []error
	ctx := invocation.BindExecution(request, permit, func(err error) { reports = append(reports, err) })
	src := &countProvider{scanSource: &scanSource{
		expected: request,
		onNext:   func(int) { panic(work) },
		closeErr: fault,
	}}

	var payload any
	func() {
		defer func() { payload = recover() }()
		_, _ = collections.Count(ctx, src)
	}()

	permit.Seal()
	if err := owner.Drain(); err != nil {
		t.Fatal(err)
	}
	if payload != work || len(reports) != 1 || reports[0] != fault || src.closes != 1 {
		t.Fatalf("panic=%v reports=%v closes=%d", payload, reports, src.closes)
	}
}
