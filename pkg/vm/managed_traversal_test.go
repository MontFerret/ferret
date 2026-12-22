package vm

import (
	"context"
	"errors"
	"io"
	"slices"
	"strings"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/compiler"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/sdk"
	"github.com/MontFerret/ferret/v2/pkg/stdlib"
)

type (
	traversalSource struct {
		runtime.Value
		trace     *strings.Builder
		onRead    func(int) error
		onRelease func(int) error
		starts    int
		grants    int
	}

	traversalReader struct {
		source *traversalSource
		id     int
		pos    int
	}
)

func (s *traversalSource) Copy() runtime.Value { return s }

func (s *traversalSource) Iterate(context.Context) (runtime.Iterator, error) {
	return nil, errors.New("fresh grant bypassed")
}

func (s *traversalSource) CursorGrant(context.Context) (runtime.CursorGrant, error) {
	s.grants++

	return runtime.FreshCursor(func(context.Context) (runtime.Iterator, error) {
		s.starts++
		s.trace.WriteString("+" + s.String())

		return &traversalReader{source: s, id: s.starts}, nil
	}), nil
}

func (r *traversalReader) Next(context.Context) (runtime.Value, runtime.Value, error) {
	if r.source.onRead != nil {
		if err := r.source.onRead(r.id); err != nil {
			return nil, nil, err
		}
	}

	if r.pos == 2 {
		return nil, nil, io.EOF
	}

	r.pos++

	return runtime.Int(10 * r.pos), runtime.Int(r.pos - 1), nil
}

func (r *traversalReader) Close() error {
	r.source.trace.WriteString("-" + r.source.String())
	if r.source.onRelease != nil {
		return r.source.onRelease(r.id)
	}

	return nil
}

func traversalModes(t *testing.T, run func(*testing.T, compiler.OptimizationLevel, PanicPolicy)) {
	t.Helper()

	for _, level := range optimizationLevels {
		for name, policy := range map[string]PanicPolicy{"recover": PanicRecover, "propagate": PanicPropagate} {
			t.Run(level.String()+"/"+name, func(t *testing.T) { run(t, level, policy) })
		}
	}
}

func requireTraversalRows(t *testing.T, out *Result) [2]runtime.Value {
	t.Helper()
	rows, ok := out.Root().(runtime.List)
	if !ok {
		t.Fatalf("expected rows, got %v", out.Root())
	}
	n, err := rows.Length(t.Context())
	requireManaged(t, err)
	if n != 2 {
		t.Fatalf("row count = %d", n)
	}
	var observed [2]runtime.Value
	for i, want := range []runtime.Int{10, 20} {
		v, err := rows.At(t.Context(), runtime.Int(i))
		if err != nil || v != want {
			t.Fatalf("row %d = %v, %v", i, v, err)
		}

		observed[i] = v
	}

	return observed
}

// A protected UDF can discard several frames or replace its caller with a
// tail call. A local catch can revisit the loop's CLOSE after the unwind.
// Both paths must finish the inner release and report before resuming.
func TestManagedTraversalContinuation(t *testing.T) {
	for _, tc := range []struct {
		name   string
		prefix string
		expr   string
	}{
		{"local", "", "(FOR x IN @inner RETURN failx(x))?"},
		{"function", "FUNC scanx(v) => (FOR x IN v RETURN failx(x)) FUNC forwardx(v) => scanx(v) ", "forwardx(@inner)?"},
		{"count", "", "collections::count(@inner)?"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			traversalModes(t, func(t *testing.T, level compiler.OptimizationLevel, policy PanicPolicy) {
				work, fault := errors.New("work"), errors.New("release")
				var trace strings.Builder
				outer := &traversalSource{Value: runtime.String("A"), trace: &trace}
				inner := &traversalSource{Value: runtime.String("B"), trace: &trace}
				inner.onRelease = func(int) error { return fault }
				if tc.name == "count" {
					inner.onRead = func(int) error { return errors.Join(io.EOF, work) }
					// A secondary cancellation cannot turn a caught read into a terminal failure.
					fault = context.Canceled
				}

				query := tc.prefix + "RETURN (FOR y IN @outer LET a = " + tc.expr + " RETURN checkx(y, a))"
				m := mustNewVM(t, mustCompileAt(t, level, query), WithResourceLimit(2), WithPanicPolicy(policy),
					WithCleanupReporter(func(err error) {
						if err != fault {
							t.Errorf("unexpected report: %v", err)
						}
						trace.WriteString("!")
					}))
				if tc.name == "function" {
					assertTailCallCandidate(t, m, level, "forwardx", "scanx", true)
				}

				env := mustNewEnvironment(t, WithNamespace(stdlib.New()), WithParam("outer", outer),
					WithParam("inner", sdk.NewIterableValue(sdk.NewIterableValue(inner))),
					WithFunction("failx", func(context.Context, ...runtime.Value) (runtime.Value, error) {
						return nil, work
					}),
					WithFunction("checkx", func(ctx context.Context, args ...runtime.Value) (runtime.Value, error) {
						if tc.name == "local" {
							n, err := args[1].(runtime.List).Length(ctx)
							if err != nil || n != 0 {
								t.Fatalf("caught list length=%d err=%v", n, err)
							}
						} else if args[1] != runtime.None {
							t.Fatalf("protected result = %v", args[1])
						}

						trace.WriteString("|")

						return args[0], nil
					}))

				out, err := m.Run(t.Context(), env)
				requireManaged(t, err)
				requireTraversalRows(t, out)

				requireManaged(t, out.Close())
				requireManaged(t, m.Close())
				if got := trace.String(); got != "+A+B-B!|+B-B!|-A" || inner.grants != 2 || outer.grants != 1 {
					t.Fatalf("trace=%q outer=%d inner=%d", got, outer.grants, inner.grants)
				}
			})
		})
	}
}

func TestManagedTraversalRetry(t *testing.T) {
	for _, tc := range []struct {
		name string
		expr string
	}{
		{"loop", "(FOR x IN @src RETURN x)"},
		{"count", "count(@src)"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			traversalModes(t, func(t *testing.T, level compiler.OptimizationLevel, policy PanicPolicy) {
				var trace strings.Builder
				src := &traversalSource{Value: runtime.String("A"), trace: &trace}
				work, fault := errors.New("read"), errors.New("release")
				src.onRead = func(id int) error {
					if id == 1 {
						return work
					}

					return nil
				}
				src.onRelease = func(id int) error {
					if id == 1 {
						panic(fault)
					}

					return nil
				}
				query := "RETURN " + tc.expr + " ON ERROR RETRY 1 OR RETURN 9"
				m := mustNewVM(t, mustCompileAt(t, level, query), WithResourceLimit(1), WithPanicPolicy(policy),
					WithCleanupReporter(func(err error) {
						var cp *runtime.CleanupPanic
						if !errors.As(err, &cp) || cp.Payload != fault || len(cp.Stack) == 0 || errors.Is(err, work) {
							t.Errorf("unexpected report: %v", err)
						}
						trace.WriteString("!")
					}))
				env := mustNewEnvironment(t, WithNamespace(stdlib.New()), WithParam("src", src))
				out, err := m.Run(t.Context(), env)
				requireManaged(t, err)
				if tc.name == "loop" {
					requireTraversalRows(t, out)
				} else if out.Root() != runtime.Int(2) {
					t.Fatalf("retry returned %v", out.Root())
				}

				requireManaged(t, out.Close())
				requireManaged(t, m.Close())
				if trace.String() != "+A-A!+A-A" || src.grants != 2 {
					t.Fatalf("trace=%q grants=%d", trace.String(), src.grants)
				}
			})
		})
	}
}

func TestManagedTraversalPanic(t *testing.T) {
	for _, expr := range []string{"count(@inner)", "(FOR x IN @inner RETURN x)"} {
		t.Run(expr, func(t *testing.T) {
			traversalModes(t, func(t *testing.T, level compiler.OptimizationLevel, policy PanicPolicy) {
				var trace strings.Builder
				outer := &traversalSource{Value: runtime.String("A"), trace: &trace}
				inner := &traversalSource{Value: runtime.String("B"), trace: &trace}
				work, fault := errors.New("read panic"), errors.New("release")
				inner.onRead = func(int) error { panic(work) }
				inner.onRelease = func(int) error { panic(fault) }
				outer.onRelease = func(int) error { return fault }
				var reports []error
				query := "RETURN (FOR y IN @outer RETURN " + expr + ")"
				m := mustNewVM(t, mustCompileAt(t, level, query), WithResourceLimit(2), WithPanicPolicy(policy),
					WithCleanupReporter(func(err error) {
						trace.WriteString("!")
						reports = append(reports, err)
						panic("reporter")
					}))
				env := mustNewEnvironment(t, WithNamespace(stdlib.New()), WithParam("inner", inner), WithParam("outer", outer))
				var out *Result
				var err error
				var caught any
				func() {
					defer func() { caught = recover() }()
					out, err = m.Run(t.Context(), env)
				}()
				requireManaged(t, m.Close())
				if out != nil {
					t.Fatal("result after panic")
				}

				if policy == PanicPropagate {
					if caught != work || err != nil || len(reports) != 1 || trace.String() != "+A+B-B-A!" {
						t.Fatalf("panic=%v error=%v reports=%v trace=%s", caught, err, reports, trace.String())
					}

					err = reports[0]
				} else if caught != nil || !errors.Is(err, work) || len(reports) != 0 || trace.String() != "+A+B-B-A" {
					t.Fatalf("panic=%v error=%v reports=%v trace=%s", caught, err, reports, trace.String())
				}

				var cp *runtime.CleanupPanic
				group, ok := err.(interface{ Unwrap() []error })
				if !ok || group.Unwrap()[len(group.Unwrap())-1] != fault || !errors.As(err, &cp) ||
					cp.Payload != fault || len(cp.Stack) == 0 || !errors.Is(cp, fault) {
					t.Fatalf("missing or reordered duplicate release: %v", err)
				}
			})
		})
	}
}

func TestManagedTraversalLoansAtCapacity(t *testing.T) {
	const query = "RETURN (FOR y IN @outer LET n = count(@src) LET a = (FOR x IN @src RETURN x) RETURN n == 2 AND a[1] == 20 ? y : 0)"
	traversalModes(t, func(t *testing.T, level compiler.OptimizationLevel, policy PanicPolicy) {
		var trace strings.Builder
		outer := &traversalSource{Value: runtime.String("A"), trace: &trace}
		m := mustNewVM(t, mustCompileAt(t, level, query), WithResourceLimit(1), WithPanicPolicy(policy))
		src := &selfIterableSource{values: []runtime.Value{runtime.Int(10), runtime.Int(20)}}
		runs := 0
		for _, tc := range []struct {
			lender       runtime.Iterable
			name, method string
		}{{src, "undeclared", "Iterate"}, {declaredSelfIterableSource{src}, "declared", "CursorGrant"}} {
			t.Run(tc.name, func(t *testing.T) {
				runs++
				var full int
				var events []string
				var positions []int
				reads, before := src.reads, trace.Len()
				src.onOpen = func(method string) {
					if accountFull(t, m) {
						full++
					}

					positions = append(positions, src.reads-reads)
					events = append(events, cursorConsumer()+":"+method)
				}
				wrapped := sdk.NewIterableValue(sdk.NewIterableValue(tc.lender))
				env := mustNewEnvironment(t, WithNamespace(stdlib.New()), WithParam("outer", outer), WithParam("src", wrapped))
				out, err := m.Run(t.Context(), env)
				requireManaged(t, err)
				rows := requireTraversalRows(t, out)
				requireManaged(t, out.Close())

				positions = append(positions, src.reads-reads)
				got := strings.Join(events, " ")
				route := "unknown"
				switch {
				case strings.Contains(got, "loop:") || strings.Contains(got, "forEach:"):
					route = "legacy"
				case strings.Count(got, "scoped:") == 4:
					route = "managed"
				}

				duty := "unknown"
				if src.closes == 0 {
					duty = "borrowed"
				}

				outerEvents := trace.String()[before:]
				t.Logf("OWN.X3 %s %s outer=%s events=%s rows=%v reads=%v closes=%d full=%d",
					route, duty, outerEvents, got, rows, positions, src.closes, full)
				scan := "scoped:" + tc.method
				want := []string{scan, scan, scan, scan}
				if !slices.Equal(events, want) || !slices.Equal(positions, []int{0, 3, 6, 9, 12}) ||
					outerEvents != "+A-A" || src.closes != 0 || src.pos != 2 || full != 4 {
					t.Fatalf("loan events=%s reads=%d closes=%d position=%d full=%d", got, src.reads-reads, src.closes, src.pos, full)
				}
			})
		}

		requireManaged(t, m.Close())
		if src.closes != 0 || outer.starts != runs || trace.String() != strings.Repeat("+A-A", runs) {
			t.Fatalf("loan closes=%d position=%d outer=%s", src.closes, src.pos, trace.String())
		}
	})
}

func TestManagedTraversalAssignedClose(t *testing.T) {
	for _, expr := range []string{"count(@src)", "(FOR x IN @src RETURN x)"} {
		t.Run(expr, func(t *testing.T) {
			traversalModes(t, func(t *testing.T, level compiler.OptimizationLevel, policy PanicPolicy) {
				var trace strings.Builder
				fault := errors.New("close after EOF")
				src := &traversalSource{Value: runtime.String("A"), trace: &trace}
				src.onRelease = func(int) error { return fault }
				m := mustNewVM(t, mustCompileAt(t, level, "RETURN "+expr), WithResourceLimit(1),
					WithPanicPolicy(policy), WithCleanupReporter(func(err error) { t.Errorf("duplicate report: %v", err) }))
				env := mustNewEnvironment(t, WithNamespace(stdlib.New()), WithParam("src", src))
				out, err := m.Run(t.Context(), env)
				requireManaged(t, m.Close())
				var diag *RuntimeError
				if out != nil || !errors.As(err, &diag) || !errors.Is(diag, fault) || trace.String() != "+A-A" {
					t.Fatalf("result=%v err=%v trace=%s", out, err, trace.String())
				}
			})
		})
	}
}
