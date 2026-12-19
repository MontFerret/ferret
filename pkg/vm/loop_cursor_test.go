package vm

import (
	"context"
	"io"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/sdk"
)

// A FOR source that declares a borrowed cursor is never closed through the
// loop's iterator. A borrowed parameter stays open; a produced source closes
// exactly once with the result. Undeclared self-iterators keep the alpha
// double release until Task 2.7e removes the loop wrapper.
func TestForLoopHonorsBorrowedCursorDeclarations(t *testing.T) {
	for _, level := range optimizationLevels {
		t.Run(level.String(), func(t *testing.T) {
			for _, tc := range []struct {
				name       string
				query      string
				declared   bool
				wantCloses int
			}{
				{name: "declared parameter", query: "RETURN (FOR item IN @src RETURN item)", declared: true, wantCloses: 0},
				{name: "declared produced", query: "LET src = OPEN() RETURN (FOR item IN src RETURN item)", declared: true, wantCloses: 1},
				{name: "undeclared parameter", query: "RETURN (FOR item IN @src RETURN item)", declared: false, wantCloses: 1},
				{name: "undeclared produced", query: "LET src = OPEN() RETURN (FOR item IN src RETURN item)", declared: false, wantCloses: 2},
			} {
				t.Run(tc.name, func(t *testing.T) {
					source := &selfIterableSource{values: []runtime.Value{runtime.Int(1), runtime.Int(2)}}
					var value runtime.Value = source
					if tc.declared {
						value = declaredSelfIterableSource{source}
					}

					instance := mustNewVM(t, mustCompileAt(t, level, tc.query))
					env := mustNewEnvironment(t, WithParam("src", value), WithFunction("OPEN", func(context.Context, ...runtime.Value) (runtime.Value, error) {
						return value, nil
					}))
					result, err := instance.Run(t.Context(), env)
					if err != nil {
						t.Fatal(err)
					}

					list, ok := result.Root().(runtime.List)
					if !ok {
						t.Fatalf("root = %T", result.Root())
					}

					if length, err := list.Length(t.Context()); err != nil || length != 2 {
						t.Fatalf("length = %d, %v", length, err)
					}

					if err := result.Close(); err != nil {
						t.Fatal(err)
					}

					if err := instance.Close(); err != nil {
						t.Fatal(err)
					}

					if source.closes != tc.wantCloses {
						t.Fatalf("closes = %d, want %d", source.closes, tc.wantCloses)
					}
				})
			}
		})
	}
}

// sdk.IterableValue forwards its target's declaration and nothing else. The
// loop closes an undeclared target's distinct cursor once, exactly as without
// the wrapper, until Task 2.7e; a declared borrowed target stays open.
func TestForLoopSeesThroughIterableValue(t *testing.T) {
	for _, level := range optimizationLevels {
		t.Run(level.String(), func(t *testing.T) {
			run := func(t *testing.T, src runtime.Value) {
				t.Helper()
				instance := mustNewVM(t, mustCompileAt(t, level, "RETURN (FOR item IN @src RETURN item)"))
				result, err := instance.Run(t.Context(), mustNewEnvironment(t, WithParam("src", src)))
				if err != nil {
					t.Fatal(err)
				}

				if err := result.Close(); err != nil {
					t.Fatal(err)
				}

				if err := instance.Close(); err != nil {
					t.Fatal(err)
				}
			}

			t.Run("undeclared distinct cursor", func(t *testing.T) {
				source := &eofCursorSource{nextErr: io.EOF}
				run(t, sdk.NewIterableValue[runtime.Iterable](source))
				if source.cursor == nil || source.cursor.closes != 1 {
					t.Fatalf("cursor = %+v, want one loop release", source.cursor)
				}
			})

			t.Run("declared borrowed target", func(t *testing.T) {
				source := &selfIterableSource{values: []runtime.Value{runtime.Int(1), runtime.Int(2)}}
				run(t, sdk.NewIterableValue[runtime.Iterable](declaredSelfIterableSource{source}))
				if source.closes != 0 || source.pos != 2 {
					t.Fatalf("closes = %d, pos = %d; a forwarded loan is never released", source.closes, source.pos)
				}
			})
		})
	}
}
