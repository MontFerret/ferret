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
	traversalObservable struct {
		*strictObservable
		close func() error
	}

	traversalSubscription struct {
		*strictStream
		close func() error
	}
)

func (o *traversalObservable) Subscribe(context.Context, runtime.Subscription) (runtime.Stream, error) {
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

// The event handler closes its subscription after the cursor has already
// failed to settle. The original diagnostic and both occurrences must survive.
func TestManagedTraversalCleanupOrder(t *testing.T) {
	read, cursor, subscription := errors.New("read"), errors.New("cursor"), errors.New("subscription")
	for _, condition := range []string{"count(@src) > 0", "(FOR x IN @src RETURN x) == []"} {
		for _, tc := range []struct {
			work   error
			close  error
			name   string
			caught bool
		}{
			{name: "read", work: read, close: subscription},
			{name: "eof", close: subscription},
			{name: "duplicate", work: read, close: cursor},
			{name: "caught", work: read, close: subscription, caught: true},
			{name: "caught sentinel", close: context.Canceled, caught: true},
		} {
			t.Run(condition+"/"+tc.name, func(t *testing.T) {
				traversalModes(t, func(t *testing.T, level compiler.OptimizationLevel, policy PanicPolicy) {
					query := "RETURN WAITFOR EVENT 'tick' IN @obs WHEN " + condition + " TRIGGER ()"
					if tc.caught {
						query += " ON ERROR RETURN 9"
					}

					var trace strings.Builder
					src := &traversalSource{Value: runtime.String("A"), trace: &trace}
					src.onRead = func(int) error { return tc.work }
					src.onRelease = func(int) error { return cursor }
					obs := &traversalObservable{
						strictObservable: newStrictObservable(runtime.NewValueMessage(runtime.Int(5))),
						close: func() error {
							trace.WriteString("S")

							return tc.close
						},
					}

					var reports []error
					m := mustNewVM(t, mustCompileAt(t, level, query), WithResourceLimit(1), WithPanicPolicy(policy),
						WithCleanupReporter(func(err error) { reports = append(reports, traversalCauses(err)...) }))
					out, err := m.Run(t.Context(), mustNewEnvironment(t, WithNamespace(stdlib.New()), WithParam("src", src), WithParam("obs", obs)))
					requireManaged(t, m.Close())
					if trace.String() != "+A-AS" || obs.stream.closeCount() != 1 {
						t.Fatalf("trace=%s closes=%d", trace.String(), obs.stream.closeCount())
					}

					want := []error{cursor, tc.close}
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

					if tc.work != nil && (len(diag.Spans) == 0 || diag.Spans[0].Span.Start < strings.Index(query, condition)) {
						t.Fatalf("read diagnostic moved outside the condition: %v", diag.Spans)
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
		m := mustNewVM(t, mustCompileAt(t, level, query), WithResourceLimit(1), WithPanicPolicy(policy),
			WithCleanupReporter(func(err error) {
				trace.WriteString("!")
				reports = append(reports, err)
			}))
		out, err := m.Run(t.Context(), mustNewEnvironment(t, WithNamespace(stdlib.New()), WithParam("src", src), observe))
		requireManaged(t, m.Close())
		requireManaged(t, err)
		if out.Root() != runtime.Int(9) || opens != 2 || trace.String() != "+A-A!S!+A-AS" || !slices.Equal(reports, []error{cursor, first}) {
			t.Fatalf("result=%v opens=%d trace=%s reports=%v", out.Root(), opens, trace.String(), reports)
		}
		requireManaged(t, out.Close())
	})
}
