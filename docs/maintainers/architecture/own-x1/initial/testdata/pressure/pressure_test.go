package ownx1_test

import (
	"context"
	"errors"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/compiler"
	"github.com/MontFerret/ferret/v2/pkg/file"
	fr "github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/vm"
)

// Same FQL and visible result. Each call opens something and then fails.
// FQL absorbs the error. No value escapes, even during the loop.
func TestPressure(t *testing.T) {
	const n = 100000
	const query = "FOR i IN 1..100000 LET discard = REJECTX(i)? FILTER i == 100000 RETURN i"
	p, err := compiler.New(compiler.WithOptimizationLevel(compiler.O1)).Compile(file.NewAnonymousSource(query))
	if err != nil {
		t.Fatal(err)
	}

	failed := errors.New("rejected")
	for _, mode := range []string{"Local", "Scope", "Caller"} {
		for _, limit := range []int{0, 32} {
			f := &factory{mode: mode, source: source{limit: limit}}
			calls, refused := 0, 0
			builder := fr.NewFunctionsBuilder()
			builder.A1().Add("REJECTX", func(ctx context.Context, arg fr.Value) (fr.Value, error) {
				calls++
				v, err := f.make(ctx, arg)
				if err != nil {
					refused++

					return nil, err
				}

				return v, failed
			})
			env, err := vm.NewEnvironment([]vm.EnvironmentOption{vm.WithFunctionsBuilder(builder)})
			if err != nil {
				t.Fatal(err)
			}

			x := &trial{f, vm.New(p), env}
			open := -1
			err = x.run(func(v fr.Value) error {
				open = f.open

				if render(t, v) != "[100000]" {
					t.Fatal("wrong output")
				}

				return nil
			})
			t.Logf("mode=%s cap=%d calls=%d refused=%d peak=%d open_at_delivery=%d attempts=%d after=%d err=%v", mode, limit, calls, refused, f.peak, open, f.attempts, f.open, err)
			want := n
			if mode != "Local" && limit != 0 {
				want = limit
			}
			if err != nil || calls != n || refused != n-want || f.issued != want || f.attempts != want || f.open != 0 {
				t.Fatal("accounting mismatch")
			}
			if (mode == "Local" && (open != 0 || f.peak != 1)) || (mode != "Local" && (open != want || f.peak != want)) {
				t.Fatal("wrong peak or handoff")
			}
		}
	}
}
