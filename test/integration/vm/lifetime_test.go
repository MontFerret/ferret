package vm_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/compiler"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/sdk"
	"github.com/MontFerret/ferret/v2/pkg/source"
	"github.com/MontFerret/ferret/v2/pkg/vm"
)

func TestManagedLifetime(t *testing.T) {
	for _, level := range []compiler.OptimizationLevel{compiler.None, compiler.Basic, compiler.Full} {
		t.Run(level.String(), func(t *testing.T) {
			t.Run("borrow", func(t *testing.T) { checkLifetimeLoan(t, level) })

			for _, n := range []int{4, 256} {
				for _, path := range []string{"private", "published", "retained", "one-slot", "refused", "per-open", "whole"} {
					t.Run(fmt.Sprintf("n%d/%s", n, path), func(t *testing.T) {
						checkLifetime(t, level, n, path)
					})
				}
			}
		})
	}
}

func runLifetime(t *testing.T, level compiler.OptimizationLevel, query string, limit int, opts ...vm.EnvironmentOption) (*vm.Result, error) {
	t.Helper()

	c := mustNewCompiler(t, compiler.WithOptimizationLevel(level))
	p, err := c.Compile(t.Context(), source.NewAnonymous(query))
	if err != nil || compiler.OptimizationLevel(p.Metadata.OptimizationLevel) != level {
		t.Fatalf("compile at %s: %v", level, err)
	}

	m, err := vm.NewWith(p, vm.WithResourceLimit(limit))
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		if err := m.Close(); err != nil {
			t.Error(err)
		}
	})

	env, err := vm.NewEnvironment(opts)
	if err != nil {
		t.Fatal(err)
	}

	return m.Run(t.Context(), env)
}

func checkLifetime(t *testing.T, level compiler.OptimizationLevel, n int, path string) {
	t.Helper()

	query := fmt.Sprintf("RETURN FOR i IN 1..%d RETURN workx(i)", n)
	limit, calls, peak, live := n, n, 1, 0
	switch path {
	case "one-slot":
		limit = 1
	case "refused":
		limit, calls = 1, 2
	case "published", "retained":
		peak, live = n, n
	case "per-open", "whole":
		query, calls = "RETURN workx(1)", 1
		if path == "whole" {
			peak = n
		}
	}

	probe := lifetimeProbe{live: make(map[int]bool)}
	var saved []*lifetimeFile
	var invoked int
	work := func(ctx context.Context, _ ...runtime.Value) (runtime.Value, error) {
		invoked++
		var value runtime.Int
		read := func(request context.Context) error {
			f, err := sdk.Acquire(request, probe.open)
			if err != nil {
				return err
			}

			if f.id != probe.starts || !probe.live[f.id] {
				t.Fatalf("expected a fresh live backing, got %d", f.id)
			}

			if path == "retained" {
				saved = append(saved, f)
			}

			value, err = f.read()

			return err
		}
		private := func(request context.Context) error {
			err := sdk.WithPrivate(request, read)
			if len(probe.live) != 0 {
				t.Errorf("private open %d still live on scope exit", probe.starts)
			}

			return err
		}

		op := read
		if path == "private" || path == "one-slot" || path == "per-open" {
			op = private
		}

		if path != "per-open" && path != "whole" {
			err := op(ctx)
			if path == "refused" && invoked == 2 {
				// Refusing a new open must leave the first publication live
				// until the error escapes the callback and terminates the run.
				probe.check(t, 1, 1, 1, false)
			}

			return value, err
		}

		rows := runtime.NewArray(n)
		batch := func(request context.Context) error {
			for i := range n {
				if err := op(request); err != nil {
					return err
				}

				if path == "whole" && len(probe.live) != i+1 {
					t.Fatalf("live after open %d: %v", i+1, probe.live)
				}

				if err := rows.Append(request, value); err != nil {
					return err
				}
			}

			return nil
		}
		if path == "per-open" {
			return rows, batch(ctx)
		}

		err := sdk.WithPrivate(ctx, batch)
		probe.check(t, n, n, 0, true)

		return rows, err
	}

	out, err := runLifetime(t, level, query, limit, vm.WithFunction("workx", work))
	if invoked != calls {
		t.Fatalf("calls=%d, want %d: %v", invoked, calls, err)
	}

	if path == "refused" {
		if out != nil || !errors.Is(err, sdk.ErrResourceLimit) {
			t.Fatalf("result=%v error=%v", out, err)
		}

		probe.check(t, 1, 1, 0, false)

		return
	}

	if err != nil || out == nil {
		t.Fatalf("run: %v", err)
	}
	defer out.Close()

	checkLifetimeRows(t, out.Root(), n)
	reverse := path == "whole" || live > 0
	probe.check(t, n, peak, live, reverse)

	if path == "retained" && len(saved) != n {
		t.Fatalf("saved %d views, want %d", len(saved), n)
	}

	for i, f := range saved {
		if v, err := f.read(); err != nil || v != 65 || f.id != i+1 {
			t.Fatalf("saved view %d: id=%d value=%d error=%v", i, f.id, v, err)
		}
	}

	for range 2 {
		if err := out.Close(); err != nil {
			t.Fatal(err)
		}

		probe.check(t, n, peak, 0, reverse)
		for _, f := range saved {
			if _, err := f.read(); !errors.Is(err, os.ErrClosed) {
				t.Fatalf("view %d after disposal: %v", f.id, err)
			}
		}
	}
}

func checkLifetimeRows(t *testing.T, root runtime.Value, n int) {
	t.Helper()

	rows := root.(runtime.List)
	if count, err := rows.Length(t.Context()); err != nil || count != runtime.Int(n) {
		t.Fatalf("length=%d, want %d: %v", count, n, err)
	}

	for i := range n {
		if value, err := rows.At(t.Context(), runtime.Int(i)); err != nil || value != runtime.Int(65) {
			t.Fatalf("row %d = %v, %v", i, value, err)
		}
	}
}

func checkLifetimeLoan(t *testing.T, level compiler.OptimizationLevel) {
	t.Helper()

	probe := lifetimeProbe{live: make(map[int]bool)}
	loan := &lifetimeFile{}
	publish := func(ctx context.Context, _ ...runtime.Value) (runtime.Value, error) {
		f, err := sdk.Acquire(ctx, probe.open)
		if err != nil {
			return runtime.None, err
		}

		return f.read()
	}
	borrow := func(ctx context.Context, args ...runtime.Value) (runtime.Value, error) {
		probe.check(t, 1, 1, 1, false)
		if _, err := sdk.Acquire(ctx, probe.open); !errors.Is(err, sdk.ErrResourceLimit) {
			t.Fatalf("expected a full account before borrowing: %v", err)
		}

		f := args[0].(*sdk.HostValue[*lifetimeFile]).Target()
		if f != loan {
			t.Fatal("loan replaced")
		}

		return f.read()
	}

	out, err := runLifetime(t, level, "RETURN [publishx(), borrowx(@loan)]", 1,
		vm.WithParam("loan", sdk.NewHostValue(loan)), vm.WithFunction("publishx", publish), vm.WithFunction("borrowx", borrow))
	if err != nil {
		t.Fatal(err)
	}
	defer out.Close()

	checkLifetimeRows(t, out.Root(), 2)
	probe.check(t, 1, 1, 1, false)
	for range 2 {
		if err := out.Close(); err != nil {
			t.Fatal(err)
		}

		probe.check(t, 1, 1, 0, false)
	}

	if v, err := loan.read(); err != nil || v != 65 {
		t.Fatalf("lender read: %d, %v", v, err)
	}

	if err := loan.Close(); err != nil {
		t.Fatal(err)
	}
}
