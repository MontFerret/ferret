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

type (
	borrowedTraversal struct{ *traversalSource }

	traversalObservable struct {
		*strictObservable
		close func() error
	}

	traversalSubscription struct {
		*strictStream
		close func() error
	}
)

func (s *borrowedTraversal) CursorGrant(context.Context) (runtime.CursorGrant, error) {
	return runtime.BorrowedCursor(&traversalReader{source: s.traversalSource}), nil
}

func (o *traversalObservable) Subscribe(context.Context, runtime.Subscription) (runtime.Stream, error) {
	if o.onSubscribe != nil {
		o.onSubscribe()
	}

	return &traversalSubscription{o.stream, o.close}, nil
}

func (s *traversalSubscription) Close() error {
	if err := s.strictStream.Close(); err != nil {
		return err
	}

	return s.close()
}

func traversalCauses(err error) []error {
	if group, ok := err.(interface{ Unwrap() []error }); ok {
		var causes []error
		for _, child := range group.Unwrap() {
			causes = append(causes, traversalCauses(child)...)
		}

		return causes
	}
	if child := errors.Unwrap(err); child != nil {
		return traversalCauses(child)
	}

	return []error{err}
}

// A subscription fault follows the read even when there is no cursor fault.
// A borrowed cursor has no release at all.
func TestManagedTraversalCleanupOrder(t *testing.T) {
	read, cursor, subscription := errors.New("read"), errors.New("cursor"), errors.New("subscription")
	for _, condition := range []string{"count(@src) > 0", "(FOR x IN @src RETURN x) == []"} {
		for _, tc := range []struct {
			work, release, close error
			name                 string
			caught, borrowed     bool
		}{
			{name: "read", work: read, release: cursor, close: subscription},
			{name: "eof", release: cursor, close: subscription},
			{name: "duplicate", work: read, release: cursor, close: cursor},
			{name: "caught", work: read, release: cursor, close: subscription, caught: true},
			{name: "caught sentinel", release: cursor, close: context.Canceled, caught: true},
			{name: "read alone", work: read},
			{name: "subscription", work: read, close: subscription},
			{name: "caught subscription", work: read, close: subscription, caught: true},
			{name: "loan", work: read, close: subscription, borrowed: true},
			{name: "caught loan", work: read, close: subscription, caught: true, borrowed: true},
		} {
			t.Run(condition+"/"+tc.name, func(t *testing.T) {
				traversalModes(t, func(t *testing.T, level compiler.OptimizationLevel, policy PanicPolicy) {
					query := "RETURN WAITFOR EVENT 'tick' IN @obs WHEN " + condition + " TRIGGER ()"
					if tc.caught {
						query += " ON ERROR RETURN 9"
					}

					var trace strings.Builder
					src := &traversalSource{Value: runtime.String("A"), trace: &trace}
					src.onRead = func(int) error {
						trace.WriteString("R")

						return tc.work
					}
					src.onRelease = func(int) error { return tc.release }

					var input runtime.Value = src
					wantTrace := "+AR-AS"
					if tc.work == nil {
						wantTrace = "+ARRR-AS"
					} else if tc.borrowed {
						input = &borrowedTraversal{src}
						wantTrace = "RS"
					}
					obs := &traversalObservable{
						strictObservable: newStrictObservable(runtime.NewValueMessage(runtime.Int(5))),
						close: func() error {
							trace.WriteString("S")

							return tc.close
						},
					}

					// The fresh subscription stays live throughout the predicate.
					limit := 2
					if tc.borrowed {
						limit = 1
					}

					var reports []error
					m := mustNewVM(t, mustCompileAt(t, level, query), WithResourceLimit(limit), WithPanicPolicy(policy),
						WithCleanupReporter(func(err error) { reports = append(reports, traversalCauses(err)...) }))
					out, err := m.Run(t.Context(), mustNewEnvironment(t, WithNamespace(stdlib.New()), WithParam("src", input), WithParam("obs", obs)))
					requireManaged(t, m.Close())
					if trace.String() != wantTrace || obs.stream.closeCount() != 1 {
						t.Fatalf("trace=%s closes=%d", trace.String(), obs.stream.closeCount())
					}

					var want []error
					if tc.release != nil {
						want = append(want, tc.release)
					}
					if tc.close != nil {
						want = append(want, tc.close)
					}
					if tc.caught {
						requireManaged(t, err)
						if out.Root() != runtime.Int(9) || !slices.Equal(reports, want) {
							t.Fatalf("fallback=%v reports=%v", out.Root(), reports)
						}
						requireManaged(t, out.Close())

						return
					}

					if tc.work != nil {
						want = append([]error{tc.work}, want...)
					}
					var diag *RuntimeError
					if out != nil || len(reports) != 0 || !errors.As(err, &diag) || diag.Message != want[0].Error() ||
						!slices.Equal(traversalCauses(err), want) {
						t.Fatalf("out=%v diagnostic=%v causes=%v want=%v reports=%v", out, err, traversalCauses(err), want, reports)
					}

					if tc.work != nil {
						token := "count"
						if strings.HasPrefix(condition, "(FOR") {
							token = "@src"
						}
						start := strings.Index(query, token)
						if len(diag.Spans) == 0 || diag.Spans[0].Span.Start != start || diag.Spans[0].Span.End != start+len(token) {
							t.Fatalf("read diagnostic lost %s span: %v", token, diag.Spans)
						}
					}
				})
			})
		}
	}
}

// The second attempt reaches the same subscription CLOSE on success.
// Its failure belongs to the normal handler and must select the fallback.
func TestManagedTraversalCleanupRetry(t *testing.T) {
	const query = "RETURN WAITFOR EVENT 'tick' IN obsx() WHEN count(@src) > 0 TRIGGER () ON ERROR RETRY 1 OR RETURN 9"
	traversalModes(t, func(t *testing.T, level compiler.OptimizationLevel, policy PanicPolicy) {
		var trace strings.Builder
		src := &traversalSource{Value: runtime.String("A"), trace: &trace}
		cursor, first, second := errors.New("cursor"), errors.New("first"), errors.New("second")
		src.onRelease = func(attempt int) error {
			if attempt == 1 {
				return cursor
			}

			return nil
		}
		opens := 0
		observe := WithFunction("obsx", func(context.Context, ...runtime.Value) (runtime.Value, error) {
			opens++

			return &traversalObservable{
				strictObservable: newStrictObservable(runtime.NewValueMessage(runtime.Int(5))),
				close: func() error {
					trace.WriteString("S")
					if opens == 1 {
						return first
					}

					return second
				},
			}, nil
		})
		var reports []error
		// Each attempt needs a subscription and a fresh count cursor.
		m := mustNewVM(t, mustCompileAt(t, level, query), WithResourceLimit(2), WithPanicPolicy(policy),
			WithCleanupReporter(func(err error) {
				trace.WriteString("!")
				reports = append(reports, err)
			}))
		run := func(want string, faults ...error) {
			t.Helper()
			trace.Reset()
			opens, reports = 0, nil
			out, err := m.Run(t.Context(), mustNewEnvironment(t, WithNamespace(stdlib.New()), WithParam("src", src), observe))
			requireManaged(t, err)
			if out.Root() != runtime.Int(9) || opens != 2 || trace.String() != want || !slices.Equal(reports, faults) {
				t.Fatalf("result=%v opens=%d trace=%s reports=%v", out.Root(), opens, trace.String(), reports)
			}
			requireManaged(t, out.Close())
		}
		run("+A-A!S!+A-AS", cursor, first)

		// Reuse the VM with just a read failure and then two ordinary
		// subscription failures. Only the read leaves cleanup to report.
		src.onRelease = nil
		src.onRead = func(int) error {
			if opens == 1 {
				return errors.New("read")
			}

			return nil
		}
		run("+A-AS!+A-AS", first)
		src.onRead = nil
		run("+A-AS+A-AS")
		requireManaged(t, m.Close())
	})
}
