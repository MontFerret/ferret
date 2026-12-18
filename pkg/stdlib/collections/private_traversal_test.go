package collections_test

import (
	"context"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/internal/invocation"
	"github.com/MontFerret/ferret/v2/pkg/internal/ownership"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/sdk"
	"github.com/MontFerret/ferret/v2/pkg/stdlib/collections"
)

func TestPrivateTraversalConsumers(t *testing.T) {
	owner, err := ownership.NewExecution(1)
	if err != nil {
		t.Fatal(err)
	}
	parent := invocation.Isolate(t.Context())
	permit := owner.PermitContext(parent)
	issued := invocation.BindExecution(parent, permit, nil)
	defer func() {
		permit.Seal()
		if err := owner.Drain(); err != nil {
			t.Error(err)
		}
	}()

	// Derive before and after the private binding. The operation keeps its
	// own authority, but even callbacks that bypass iteration must not see it.
	err = sdk.WithPrivate(context.WithoutCancel(issued), func(private context.Context) error {
		ctx, cancel := context.WithCancel(private)
		defer cancel()
		loan := &requestLoan{&scanSource{}}
		if n, err := collections.Count(ctx, measuredRequest{loan}); err != nil || n != runtime.Int(37) {
			t.Errorf("measured count=%v err=%v", n, err)
		}
		if ok, err := collections.Includes(ctx, membershipRequest{loan}, runtime.True); err != nil || ok != runtime.True {
			t.Errorf("membership=%v err=%v", ok, err)
		}
		if loan.iterations != 0 {
			t.Error("measurement or delegated membership opened a cursor")
		}
		if n, err := collections.Count(ctx, loan); err != nil || n != runtime.ZeroInt || loan.closes != 0 {
			t.Errorf("count=%v err=%v closes=%d", n, err, loan.closes)
		}
		if n, err := collections.CountDistinct(ctx, loan); err != nil || n != runtime.ZeroInt || loan.closes != 1 {
			t.Errorf("distinct=%v err=%v closes=%d", n, err, loan.closes)
		}
		var rows []int
		if err := sdk.Decode(ctx, loan, &rows); err != nil || loan.closes != 2 || loan.nexts != 3 {
			t.Errorf("decode=%v closes=%d reads=%d", err, loan.closes, loan.nexts)
		}

		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	// A standalone scope also cuts off a managed VM parent. Its legacy
	// iterator receives the original private context and is closed once.
	standalone, end, err := sdk.Standalone(issued, 1)
	if err != nil {
		t.Fatal(err)
	}
	err = sdk.WithPrivate(standalone, func(private context.Context) error {
		loan := &scanSource{expected: private}
		if n, err := collections.Count(private, loan); err != nil || n != runtime.ZeroInt || loan.nexts != 1 || loan.closes != 1 {
			t.Errorf("standalone count=%v err=%v reads=%d closes=%d", n, err, loan.nexts, loan.closes)
		}
		_, _, err := invocation.Authority(private)

		return err
	})
	if endErr := end(); err != nil || endErr != nil {
		t.Fatalf("private=%v end=%v", err, endErr)
	}
}
