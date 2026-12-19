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

// A release error can be the reason a wait stops. If a peer then panics
// while leaving Read, the already attempted release still needs a recipient.
func TestManagedWaitLateReaderPanic(t *testing.T) {
	const inner = " WHEN (WAITFOR EVENT 'x' IN @x) == 7"

	for _, tc := range []struct{ name, group, predicate, suffix string }{
		{"exhausted", "ANY", "", ""},
		{"matched", "ALL", "", ""},
		{"matched rethrow", "ALL", "", " TRIGGER ()"},
		{"matched caught", "ALL", "", " ON ERROR RETURN 9"},
		{"exhausted caught", "ANY", "", " ON ERROR RETURN 9"},
		{"predicate", "ANY", " WHEN count(@src) > 0", ""},
		{"interrupted rethrow", "ANY", " WHEN count(@src) > 0", " TRIGGER ()"},
		{"inner close", "ANY", inner, " TRIGGER ()"},
		{"inner rollback", "ANY", inner, ""},
		{"outer trigger", "ANY", inner, ""},
		{"protected UDF", "ANY", inner, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			traversalModes(t, func(t *testing.T, level compiler.OptimizationLevel, policy PanicPolicy) {
				first, second, work := errors.New("first"), errors.New("second"), errors.New("late panic")
				ctx, cancel := context.WithCancelCause(t.Context())
				defer cancel(nil)
				var trace strings.Builder
				src := &traversalSource{Value: runtime.String("inner"), trace: &trace, onRelease: func(int) error { return first }}
				var x runtime.Value = &traversalObservable{newStrictObservable(runtime.NewValueMessage(runtime.Int(7))), func() error { return first }}
				entered := make(chan struct{})
				a := &traversalObservable{newStrictObservable(), func() error { return first }}
				if tc.group == "ALL" || tc.predicate != "" {
					a.strictObservable = newStrictObservable(runtime.NewValueMessage(runtime.Int(3)))
				}

				if tc.predicate != "" {
					a.close = func() error { return nil }
				}

				a.stream.onRead = func(ctx context.Context) {
					select {
					case <-entered:
					case <-ctx.Done():
					}
				}
				b := &traversalObservable{newOpenStrictObservable(func(ctx context.Context) {
					close(entered)
					<-ctx.Done()
					panic(work)
				}), func() error { return second }}
				var reports []error
				query := "RETURN WAITFOR EVENT " + tc.group + " { 'a' IN @a" + tc.predicate + " 'b' IN @b }" + tc.suffix
				limit := 3
				switch tc.name {
				case "inner rollback":
					x = &streamGroupSetupObservable{subscribeFn: func(context.Context) (runtime.Stream, error) {
						cancel(errors.New("caller"))

						return &waitCanonical{ManagedResource: runtime.NewAcquisition(func() error { return first })}, nil
					}}
				case "interrupted rethrow":
					src.onRead = func(int) error { return errors.New("read") }
					src.onRelease = func(int) error {
						cancel(errors.New("caller"))

						return first
					}
				case "outer trigger":
					limit++
					query = "RETURN WAITFOR EVENT 'outer' IN @outer TRIGGER (" + strings.TrimPrefix(query, "RETURN ") + ")"
				case "protected UDF":
					query = "FUNC childx() => (" + strings.TrimPrefix(query, "RETURN ") + ") RETURN childx()?"
				}

				m := mustNewVM(t, mustCompileAt(t, level, query), WithResourceLimit(limit), WithPanicPolicy(policy),
					WithCleanupReporter(func(err error) { reports = append(reports, err) }))
				env := mustNewEnvironment(t, WithParam("a", a), WithParam("b", b), WithParam("src", src), WithParam("x", x),
					WithParam("outer", newStrictObservable(runtime.NewValueMessage(runtime.Int(5)))), WithNamespace(stdlib.New()))
				out, payload, err := runWithin(t, ctx, m, env)
				requireManaged(t, m.Close())
				if out != nil || a.stream.closeCount() != 1 || b.stream.closeCount() != 1 {
					t.Fatalf("out=%v closes=%d/%d", out, a.stream.closeCount(), b.stream.closeCount())
				}

				if policy == PanicPropagate {
					if err != nil || payload != work || len(reports) != 1 ||
						!slices.Equal(traversalCauses(reports[0]), []error{first, second}) {
						t.Fatalf("err=%v panic=%v reports=%v", err, payload, reports)
					}

					return
				}

				if payload != nil || len(reports) != 0 || !slices.Equal(traversalCauses(err), []error{work, first, second}) {
					t.Fatalf("causes=%v panic=%v reports=%v", traversalCauses(err), payload, reports)
				}

				var diag *RuntimeError
				at := strings.Index(query, "EVENT "+tc.group)
				if !errors.As(err, &diag) || len(diag.Spans) == 0 || diag.Spans[0].Span.Start != at {
					t.Fatalf("reader panic diagnostic = %+v, want group at %d", diag, at)
				}
			})
		})
	}
}
