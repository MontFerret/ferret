//go:build ownx2d_managed

// This is a control for #1198 at c99aed82dd381b7eff5e60748b81e2ffeb4a19e9.
// Put it in the disposable Fable experiments/qual tree. S3 should pass.
// With scopes off, the final pre-disposal assertion should catch late cleanup.
// For X2e port the protocol at the producer, preserving observable behavior.
package qual

import (
	"context"
	"fmt"
	"slices"
	"testing"

	"github.com/MontFerret/ferret/v2/docs/maintainers/architecture/own-x2d/experiments/fixture"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/sdk"
)

type x2eSource func(context.Context) (runtime.Iterator, error)

func (s x2eSource) Iterate(ctx context.Context) (runtime.Iterator, error) { return s(ctx) }

// A wrapper with only the released iterator interface. Further optional
// methods of the concrete value are deliberately hidden.
type x2eOpaque struct{ runtime.Iterator }

// Each nested borrow consumes exactly one row and releases no resource.
// No two consumers call Next concurrently.
func TestX2eSettlementRight(t *testing.T) {
	for _, lazy := range []bool{false, true} {
		for _, where := range []string{"borrow-before-return", "borrow-during-use", "opaque-forward"} {
			t.Run(fmt.Sprintf("%s/lazy=%t", where, lazy), func(t *testing.T) {
				ctx, dispose := sdk.Standalone(context.Background())
				t.Cleanup(func() {
					if err := dispose(); err != nil {
						t.Error(err)
					}
				})
				w := fixture.NewWorld()
				src := &fixture.Table{W: w, Name: "cursor", Rows: 4, Lazy: lazy, Closer: true}
				var it runtime.Iterator
				var seen []string
				observe := func(who string, v runtime.Value) error {
					if w.Opens() != 1 || w.Active() != 1 {
						return fmt.Errorf("%s saw a dead or duplicated cursor, events %v", who, w.Events())
					}
					seen = append(seen, who+v.String())
					return nil
				}
				borrow := func(c context.Context) error {
					borrowed := x2eSource(func(context.Context) (runtime.Iterator, error) { return it, nil })
					err := runtime.ForEach(c, borrowed, func(_ context.Context, v, _ runtime.Value) (runtime.Boolean, error) {
						return false, observe("borrow", v)
					})
					if err != nil {
						return err
					}
					if w.Active() != 1 {
						return fmt.Errorf("borrow ended outer lifetime, events %v", w.Events())
					}
					return nil
				}
				outer := x2eSource(func(c context.Context) (runtime.Iterator, error) {
					fresh, err := src.Iterate(c)
					if err != nil {
						return nil, err
					}
					it = fresh
					switch where {
					case "borrow-before-return":
						if err := borrow(c); err != nil {
							return nil, err
						}
					case "opaque-forward":
						return x2eOpaque{fresh}, nil
					}
					return fresh, nil
				})
				n := 0
				err := runtime.ForEach(ctx, outer, func(c context.Context, v, _ runtime.Value) (runtime.Boolean, error) {
					n++
					if err := observe("outer", v); err != nil {
						return false, err
					}
					if n == 1 && where == "borrow-during-use" {
						if err := borrow(c); err != nil {
							return false, err
						}
					}
					return runtime.Boolean(n < 2), nil
				})
				if err != nil {
					t.Fatal(err)
				}
				want := []string{"outer1", "outer2"}
				switch where {
				case "borrow-before-return":
					want = []string{"borrow1", "outer2", "outer3"}
				case "borrow-during-use":
					want = []string{"outer1", "borrow2", "outer3"}
				}
				if !slices.Equal(seen, want) {
					t.Fatalf("rows %v, want %v", seen, want)
				}
				// Measure before root disposal. A result-only release cannot pass.
				if w.Opens() != 1 || w.Released("cursor") != 1 || w.Active() != 0 {
					t.Fatalf("outer exit must close exactly once before disposal, rows %v events %v", seen, w.Events())
				}
				if err := dispose(); err != nil {
					t.Fatal(err)
				}
				if w.Closes() != 1 {
					t.Fatalf("duplicate release, events %v", w.Events())
				}
			})
		}
	}
}
