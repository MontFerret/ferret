package collections_test

import (
	"context"
	"errors"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/internal/invocation"
	"github.com/MontFerret/ferret/v2/pkg/internal/ownership"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/stdlib/collections"
)

type (
	requestLoan       struct{ *scanSource }
	measuredRequest   struct{ *requestLoan }
	membershipRequest struct{ *requestLoan }
)

func (s *requestLoan) Iterate(ctx context.Context) (runtime.Iterator, error) {
	if _, _, err := invocation.Authority(ctx); !errors.Is(err, ownership.ErrMissing) {
		return nil, errors.New("Iterate received host authority")
	}

	return s.scanSource.Iterate(ctx)
}

func (s measuredRequest) Length(ctx context.Context) (runtime.Int, error) {
	if _, _, err := invocation.Authority(ctx); !errors.Is(err, ownership.ErrMissing) {
		return 0, errors.New("Length received host authority")
	}

	return 37, nil
}

func (s membershipRequest) Contains(ctx context.Context, _ runtime.Value) (runtime.Boolean, error) {
	if _, _, err := invocation.Authority(ctx); !errors.Is(err, ownership.ErrMissing) {
		return false, errors.New("Contains received host authority")
	}

	return true, nil
}

func TestCountDerivedRequest(t *testing.T) {
	owner, err := ownership.NewExecution(1)
	if err != nil {
		t.Fatal(err)
	}
	parent := invocation.Isolate(t.Context())
	permit := owner.PermitContext(parent)
	issued := invocation.BindExecution(parent, permit, nil)
	request, cancel := context.WithCancel(issued)
	defer cancel()

	backing := []byte("live")
	loan := &requestLoan{&scanSource{onClose: func() { clear(backing) }}}
	if n, err := collections.Count(request, measuredRequest{loan}); err != nil || n != runtime.Int(37) || loan.iterations != 0 {
		t.Errorf("measured count=%v error=%v iterations=%d", n, err, loan.iterations)
	}
	if n, err := collections.Count(request, loan); err != nil || n != runtime.ZeroInt {
		t.Errorf("count=%v error=%v", n, err)
	}
	permit.Seal()
	if err := owner.Drain(); err != nil {
		t.Fatal(err)
	}
	if loan.iterations != 1 || loan.nexts != 1 || loan.closes != 0 || string(backing) != "live" {
		t.Fatalf("iterations=%d reads=%d closes=%d bytes=%q", loan.iterations, loan.nexts, loan.closes, backing)
	}
}
