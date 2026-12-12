package ownx1_test

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/compiler"
	"github.com/MontFerret/ferret/v2/pkg/file"
	fr "github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/vm"
)

func TestLifecycle(t *testing.T) {
	const n, limit = 4096, 32

	for _, mode := range []string{"Caller", "Scope", "Local"} {
		t.Run(mode, func(t *testing.T) {
			x := lifetimeTrial(t, mode, n)
			consume := func(result fr.Value) error {
				return checkRows(result, x.f, n)
			}

			err := x.run(consume)
			if err != nil {
				t.Fatal(err)
			}

			checkLifetime(t, x.f, n, n)
			t.Logf("uncapped issued=%d peak=%d attempts=%d open=%d", x.f.issued, x.f.peak, x.f.attempts, x.f.open)

			x.f.source = source{limit: limit}
			err = x.run(consume)
			if mode == "Local" {
				if err != nil {
					t.Fatal(err)
				}

				checkLifetime(t, x.f, n, n)
			} else {
				if !errors.Is(err, errUnavailable) {
					t.Fatalf("expected acquisition %d to fail with %v, got %v", limit+1, errUnavailable, err)
				}

				checkLifetime(t, x.f, limit, limit)
			}

			t.Logf("limit=%d issued=%d peak=%d attempts=%d open=%d", limit, x.f.issued, x.f.peak, x.f.attempts, x.f.open)
		})
	}
}

func BenchmarkLifetime(b *testing.B) {
	for _, n := range []int{1, 16, 1024} {
		for _, mode := range []string{"Caller", "Scope", "Local"} {
			b.Run(fmt.Sprintf("N%d/%s", n, mode), func(b *testing.B) {
				x := lifetimeTrial(b, mode, n)
				b.ReportAllocs()
				b.ResetTimer()

				for i := 0; i < b.N; i++ {
					if err := x.run(nil); err != nil {
						b.Fatal(err)
					}
				}

				b.StopTimer()
				checkLifetime(b, x.f, b.N*n, n)
			})
		}
	}
}

func lifetimeTrial(t testing.TB, mode string, n int) *trial {
	t.Helper()

	query := fmt.Sprintf("FOR i IN 1..%d RETURN [TAKEX(i)]", n)
	prog, err := compiler.New(compiler.WithOptimizationLevel(compiler.O1)).Compile(file.NewSource("lifetime", query))
	if err != nil {
		t.Fatal(err)
	}

	f := &factory{mode: mode}
	fns := fr.NewFunctionsBuilder()
	fns.A1().Add("TAKEX", f.make)

	env, err := vm.NewEnvironment([]vm.EnvironmentOption{vm.WithFunctionsBuilder(fns)})
	if err != nil {
		t.Fatal(err)
	}

	return &trial{f: f, machine: vm.New(prog), env: env}
}

func checkLifetime(t testing.TB, f *factory, total, peak int) {
	t.Helper()

	if f.mode == "Local" {
		peak = 1
	}

	if f.issued != total || f.attempts != total || f.open != 0 || f.peak != peak {
		t.Fatalf("want issued=attempts=%d open=0 peak=%d, got %+v", total, peak, f.source)
	}
}

func checkRows(result fr.Value, f *factory, n int) error {
	ctx := context.Background()
	rows := result.(fr.List)
	size, err := rows.Length(ctx)
	if err != nil || size != fr.Int(n) {
		return fmt.Errorf("expected %d rows, got %d (err=%v)", n, size, err)
	}

	for i := 0; i < n; i++ {
		row, err := rows.At(ctx, fr.Int(i))
		if err != nil {
			return err
		}

		v, err := row.(fr.List).At(ctx, 0)
		if err != nil {
			return err
		}

		if f.mode == "Local" {
			if v != fr.True || f.open != 0 {
				return fmt.Errorf("row %d expected true with no live leases, got %v with %d open", i, v, f.open)
			}

			continue
		}

		l, ok := v.(*lease)
		if !ok || l.closed || !l.registered || l.src != &f.source || l.Int != fr.Int(f.issued-n+i+1) {
			return fmt.Errorf("row %d expected live lease %d, got %T (%v)", i, f.issued-n+i+1, v, v)
		}
	}

	return nil
}
