package vm

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/compiler"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/stdlib"
)

// These are the one-slot counterparts of the traversal cleanup fixtures.
// Refusal must not start a cursor or a nested subscription, even on retry.
func TestManagedWaitRefusal(t *testing.T) {
	for _, tc := range []struct {
		name, tail string
		attempts   int
		caught     bool
	}{
		{"count", "WHEN count(@src) > 0 TRIGGER ()", 1, false},
		{"FOR", "WHEN (FOR x IN @src RETURN x) == [] TRIGGER () ON ERROR RETURN 9", 1, true},
		{"retry", "WHEN count(@src) > 0 TRIGGER () ON ERROR RETRY 1 DELAY 0s OR RETURN 9", 2, true},
		{"inner", "TRIGGER (WAITFOR EVENT 'b' IN @b)", 1, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			traversalModes(t, func(t *testing.T, level compiler.OptimizationLevel, policy PanicPolicy) {
				var trace strings.Builder
				src := &traversalSource{Value: runtime.String("cursor"), trace: &trace}
				b := newStrictObservable(runtime.NewValueMessage(runtime.Int(1)))
				var outer []*strictObservable
				observe := WithFunction("obsx", func(context.Context, ...runtime.Value) (runtime.Value, error) {
					if len(outer) > 0 && outer[len(outer)-1].stream.closeCount() != 1 {
						t.Error("previous subscription still live on retry")
					}

					obs := newStrictObservable(runtime.NewValueMessage(runtime.Int(5)))
					outer = append(outer, obs)

					return obs, nil
				})
				query := "RETURN WAITFOR EVENT 'tick' IN obsx() " + tc.tail
				m := mustNewVM(t, mustCompileAt(t, level, query), WithResourceLimit(1), WithPanicPolicy(policy),
					WithCleanupReporter(func(err error) { t.Errorf("unexpected cleanup: %v", err) }))
				out, err := m.Run(t.Context(), mustNewEnvironment(t, WithNamespace(stdlib.New()), observe, WithParam("src", src), WithParam("b", b)))
				requireManaged(t, m.Close())
				if tc.caught {
					requireManaged(t, err)
					if out.Root() != runtime.Int(9) {
						t.Fatalf("fallback=%v", out.Root())
					}

					requireManaged(t, out.Close())
				} else if out != nil || !errors.Is(err, runtime.ErrAcquisitionLimit) {
					t.Fatalf("out=%v err=%v", out, err)
				}

				if len(outer) != tc.attempts || src.starts != 0 || trace.Len() != 0 || b.subscriptions != 0 || b.stream.closeCount() != 0 {
					t.Fatalf("attempts=%d cursor=%d trace=%s inner starts=%d", len(outer), src.starts, trace.String(), b.subscriptions)
				}

				for i, obs := range outer {
					if obs.subscriptions != 1 || obs.stream.closeCount() != 1 {
						t.Fatalf("attempt %d starts=%d closes=%d", i, obs.subscriptions, obs.stream.closeCount())
					}
				}
			})
		})
	}
}

// An untriggered inner wait can leave through the outer cleanup handler.
// A catch inside the trigger must instead keep the outer wait readable.
func TestManagedWaitNestedRecovery(t *testing.T) {
	for _, path := range []string{"rethrow", "outer catch", "inner catch", "protected UDF"} {
		t.Run(path, func(t *testing.T) {
			traversalModes(t, func(t *testing.T, level compiler.OptimizationLevel, policy PanicPolicy) {
				work, inner, outer := errors.New("inner read"), errors.New("inner close"), errors.New("outer close")
				var trace strings.Builder
				a := &traversalObservable{newStrictObservable(runtime.NewValueMessage(runtime.Int(5))), func() error {
					trace.WriteString("A")
					if path == "inner catch" || path == "protected UDF" {
						return nil
					}

					return outer
				}}
				a.stream.onRead = func(context.Context) { trace.WriteString("R") }
				b := &traversalObservable{newStrictObservable(runtime.NewErrorMessage(work)), func() error {
					trace.WriteString("B")

					return inner
				}}
				var reports []error
				prefix, body, suffix := "", "WAITFOR EVENT 'b' IN @b", ""
				switch path {
				case "outer catch":
					suffix = " ON ERROR RETURN 9"
				case "inner catch":
					body += " ON ERROR RETURN 9"
				case "protected UDF":
					prefix = "FUNC innerx(v) => (WAITFOR EVENT 'b' IN v) "
					body = "LET v = innerx(@b)?"
				}

				query := prefix + "RETURN WAITFOR EVENT 'a' IN @a TRIGGER (" + body + ")" + suffix
				m := mustNewVM(t, mustCompileAt(t, level, query), WithResourceLimit(2), WithPanicPolicy(policy),
					WithCleanupReporter(func(err error) { reports = append(reports, traversalCauses(err)...) }))
				out, err := m.Run(t.Context(), mustNewEnvironment(t, WithParam("a", a), WithParam("b", b)))
				requireManaged(t, m.Close())
				if a.stream.closeCount() != 1 || b.stream.closeCount() != 1 {
					t.Fatalf("closes=%d/%d", a.stream.closeCount(), b.stream.closeCount())
				}

				if path == "rethrow" {
					var diag *RuntimeError
					if out != nil || trace.String() != "BA" || len(reports) != 0 || !errors.As(err, &diag) ||
						diag.Message != work.Error() || len(diag.Spans) == 0 || !slices.Equal(traversalCauses(err), []error{work, inner, outer}) {
						t.Fatalf("trace=%s err=%v causes=%v reports=%v", trace.String(), err, traversalCauses(err), reports)
					}

					return
				}

				requireManaged(t, err)
				want, order, faults := runtime.Int(5), "BRA", []error{inner}
				if path == "outer catch" {
					want, order, faults = 9, "BA", []error{inner, outer}
				}

				if out.Root() != want || trace.String() != order || !slices.Equal(reports, faults) {
					t.Fatalf("result=%v trace=%s reports=%v", out.Root(), trace.String(), reports)
				}

				requireManaged(t, out.Close())
			})
		})
	}
}

func TestManagedWaitPanicSpanAfterCatch(t *testing.T) {
	for _, group := range []string{"'a' IN @a", "ANY { 'a' IN @a 'b' IN @b }"} {
		for _, level := range optimizationLevels {
			t.Run(group+"/"+level.String(), func(t *testing.T) {
				query := "LET failed = failx()? RETURN WAITFOR EVENT " + group + " TRIGGER ()"
				work := errors.New("setup panic")
				a := &streamGroupSetupObservable{subscribeFn: func(context.Context) (runtime.Stream, error) {
					panic(work)
				}}
				env := mustNewEnvironment(t, WithParam("a", a), WithParam("b", newOpenStrictObservable(nil)),
					WithFunction("failx", func(context.Context, ...runtime.Value) (runtime.Value, error) {
						return nil, errors.New("earlier failure")
					}))
				m := mustNewVM(t, mustCompileAt(t, level, query), WithResourceLimit(2))
				out, err := m.Run(t.Context(), env)
				requireManaged(t, m.Close())
				var diag *RuntimeError
				if out != nil || !errors.Is(err, work) || !errors.As(err, &diag) || len(diag.Spans) == 0 ||
					diag.Spans[0].Span.Start < strings.Index(query, "WAITFOR") {
					t.Fatalf("panic attributed outside wait: out=%v err=%v diagnostic=%+v", out, err, diag)
				}
			})
		}
	}
}
