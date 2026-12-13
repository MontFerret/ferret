package other

import (
	"context"
	"errors"
	"testing"

	lab "example.org/ownx2c"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/sdk"
)

func TestCustom(t *testing.T) {
	p := &provider{loan: &application{Value: runtime.String("loan")}}
	fn := sdk.Bind1(func(ctx context.Context, id runtime.Int) (runtime.Value, error) { return indirect(ctx, p, id) })
	if _, err := fn(t.Context(), runtime.Int(1)); !errors.Is(err, lab.ErrMissing) {
		t.Fatal(err)
	}

	result, err := lab.Run(t.Context(), 1, nil, func(ctx context.Context) error {
		for _, n := range []runtime.Int{0, 1, 0, 1} {
			v, err := fn(ctx, n)
			if n == 0 && (v != p.loan || err != nil) {
				t.Fatal("lost loan")
			}

			if n == 1 && p.starts == 1 && err != nil {
				if !errors.Is(err, lab.ErrFull) {
					t.Fatal(err)
				}

				return nil
			}

			if err != nil || n == 1 && v != runtime.String("fresh") {
				t.Fatal(v, err)
			}
		}

		return errors.New("no refusal")
	})
	if err != nil {
		t.Fatal(err)
	}

	if p.starts != 1 || p.closes != 0 || p.loan.closes != 0 {
		t.Fatal(p)
	}

	if err = result.Close(); err != nil || p.closes != 1 || p.loan.closes != 0 {
		t.Fatal(p, err)
	}
}

func indirect(ctx context.Context, c catalog, id runtime.Int) (runtime.Value, error) {
	child, cancel := context.WithCancel(ctx)
	defer cancel()

	return c.Resolve(child, id)
}
