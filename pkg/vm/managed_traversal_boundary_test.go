package vm

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/bytecode"
	"github.com/MontFerret/ferret/v2/pkg/bytecode/artifact"
	"github.com/MontFerret/ferret/v2/pkg/compiler"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/stdlib"
)

// The compiler also uses ITER/ITNEXT/CLOSE for projections. Neither those
// nor unrelated users of ForEach gain permission to run a fresh factory.
func TestManagedTraversalScope(t *testing.T) {
	for _, tc := range []struct{ name, query string }{
		{"projection", "RETURN @src[*]"},
		{"unmarked", "RETURN (FOR x IN @src RETURN x)"},
		{"includes", "RETURN collections::includes(@src, 10)"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			traversalModes(t, func(t *testing.T, level compiler.OptimizationLevel, policy PanicPolicy) {
				p := mustCompileAt(t, level, tc.query)
				if tc.name == "unmarked" {
					p.Metadata.ManagedLoops = nil
				}

				m := mustNewVM(t, p, WithResourceLimit(2), WithPanicPolicy(policy))
				run := func(src runtime.Value) (*Result, error) {
					return m.Run(t.Context(), mustNewEnvironment(t, WithNamespace(stdlib.New()), WithParam("src", src)))
				}

				src := &traversalSource{Value: runtime.String("A"), trace: &strings.Builder{}}
				out, err := run(src)
				if out != nil || err == nil || src.starts != 0 || src.grants != 1 {
					t.Fatalf("output=%v error=%v grants=%d starts=%d", out, err, src.grants, src.starts)
				}

				if tc.name == "includes" {
					if !errors.Is(err, runtime.ErrOwnershipUnavailable) {
						t.Fatalf("unexpected admission error: %v", err)
					}
				} else if !strings.Contains(err.Error(), "fresh grant bypassed") {
					t.Fatalf("expected legacy Iterate error, got %v", err)
				}

				// These consumers retain the alpha rule for undeclared cursors.
				loan := &selfIterableSource{values: []runtime.Value{runtime.Int(10), runtime.Int(20)}}
				out, err = run(loan)
				requireManaged(t, err)
				if tc.name != "includes" {
					requireTraversalRows(t, out)
				} else if out.Root() != runtime.True {
					t.Fatalf("membership = %v", out.Root())
				}

				requireManaged(t, out.Close())
				requireManaged(t, m.Close())
				if loan.closes != 1 {
					t.Fatalf("legacy release count = %d", loan.closes)
				}
			})
		})
	}
}

func TestManagedTraversalRethrow(t *testing.T) {
	for _, condition := range []string{"count(@src) > 0", "(FOR x IN @src RETURN x) == []"} {
		for _, action := range []string{"rethrow", "catch", "interrupted", "interruptedClean"} {
			t.Run(condition+"/"+action, func(t *testing.T) {
				traversalModes(t, func(t *testing.T, level compiler.OptimizationLevel, policy PanicPolicy) {
					ctx, cancel := context.WithCancelCause(t.Context())
					defer cancel(nil)
					work, fault, cause := errors.New("read"), errors.New("release"), errors.New("stop")
					var trace strings.Builder
					src := &traversalSource{Value: runtime.String("A"), trace: &trace}
					src.onRead = func(int) error { return work }
					src.onRelease = func(int) error {
						if action == "interruptedClean" {
							cancel(cause)

							return nil
						}
						if action == "interrupted" {
							cancel(cause)
						}

						return fault
					}

					query := "RETURN WAITFOR EVENT 'tick' IN @obs WHEN " + condition + " TRIGGER ()"
					if action == "catch" {
						query += " ON ERROR RETURN 9"
					}

					var reports []error
					// Rethrow needs the predicate's fresh cursor inside the live wait.
					m := mustNewVM(t, mustCompileAt(t, level, query), WithResourceLimit(2), WithPanicPolicy(policy),
						WithCleanupReporter(func(err error) { reports = append(reports, err) }))
					obs := newStrictObservable(runtime.NewValueMessage(runtime.Int(5)))
					out, err := m.Run(ctx, mustNewEnvironment(t, WithNamespace(stdlib.New()), WithParam("src", src), WithParam("obs", obs)))
					requireManaged(t, m.Close())
					if trace.String() != "+A-A" {
						t.Fatalf("physical trace = %s", trace.String())
					}

					if action == "catch" {
						requireManaged(t, err)
						if out.Root() != runtime.Int(9) || len(reports) != 1 || reports[0] != fault {
							t.Fatalf("fallback=%v reports=%v", out.Root(), reports)
						}
						requireManaged(t, out.Close())

						return
					}

					if out != nil || errors.Is(err, fault) != (action != "interruptedClean") || len(reports) != 0 {
						t.Fatalf("out=%v error=%v reports=%v", out, err, reports)
					}
					var diag *RuntimeError
					if !errors.As(err, &diag) || !errors.Is(diag, work) {
						t.Fatalf("lost read diagnostic: %v", err)
					}

					if (action == "interrupted" || action == "interruptedClean") && (!errors.Is(err, cause) || !errors.Is(err, context.Canceled)) {
						t.Fatalf("lost cancellation: %v", err)
					}
				})
			})
		}
	}
}

func TestManagedTraversalCloseCancellation(t *testing.T) {
	for _, expr := range []string{"count(@src)", "(FOR x IN @src RETURN x)"} {
		for _, tc := range []struct {
			fault  error
			name   string
			cancel bool
		}{
			{name: "sentinel", fault: context.Canceled},
			{name: "deadline", fault: context.DeadlineExceeded},
			{name: "canceled request", fault: errors.New("close"), cancel: true},
		} {
			t.Run(expr+"/"+tc.name, func(t *testing.T) {
				traversalModes(t, func(t *testing.T, level compiler.OptimizationLevel, policy PanicPolicy) {
					ctx, cancel := context.WithCancelCause(t.Context())
					defer cancel(nil)
					cause := errors.New("stop at release")
					var trace strings.Builder
					src := &traversalSource{Value: runtime.String("A"), trace: &trace}
					src.onRelease = func(int) error {
						if tc.cancel {
							cancel(cause)
						}

						return tc.fault
					}
					var reports []error
					m := mustNewVM(t, mustCompileAt(t, level, "RETURN "+expr+" ON ERROR RETURN 9"),
						WithResourceLimit(1), WithPanicPolicy(policy), WithCleanupReporter(func(err error) { reports = append(reports, err) }))
					out, err := m.Run(ctx, mustNewEnvironment(t, WithNamespace(stdlib.New()), WithParam("src", src)))
					requireManaged(t, m.Close())
					if trace.String() != "+A-A" {
						t.Fatalf("physical trace = %s", trace.String())
					}

					if tc.cancel {
						if out != nil || !errors.Is(err, context.Canceled) || !errors.Is(err, cause) ||
							!errors.Is(err, tc.fault) || len(reports) != 0 {
							t.Fatalf("output=%v error=%v reports=%v", out, err, reports)
						}

						return
					}

					requireManaged(t, err)
					if ctx.Err() != nil || out.Root() != runtime.Int(9) || len(reports) != 1 || reports[0] != tc.fault {
						t.Fatalf("context=%v fallback=%v reports=%v", ctx.Err(), out.Root(), reports)
					}
					requireManaged(t, out.Close())
				})
			})
		}
	}
}

// Full optimization can give these queries identical instructions. Observe
// the actual consumer and the lender on both sides of the opt-in boundary.
func TestManagedTraversalCompilerMarkers(t *testing.T) {
	for _, tc := range []struct {
		name       string
		query      string
		wantCloses int
	}{
		{"source", "RETURN (FOR x IN @src RETURN x)", 0},
		{"projection", "RETURN @src[*]", 1},
		{"ordinary", "RETURN (FOR x IN @src RETURN x)", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			traversalModes(t, func(t *testing.T, level compiler.OptimizationLevel, policy PanicPolicy) {
				program := mustCompileAt(t, level, tc.query)
				for _, format := range []struct {
					name string
					id   artifact.FormatID
				}{{"direct", 0}, {"json", artifact.FormatJSON}, {"msgpack", artifact.FormatMsgPack}} {
					t.Run(format.name, func(t *testing.T) {
						loaded := program
						if format.id != 0 {
							payload, err := artifact.Marshal(program, artifact.WithFormat(format.id))
							requireManaged(t, err)
							loaded, err = artifact.Unmarshal(payload)
							requireManaged(t, err)
						}

						if compiler.OptimizationLevel(loaded.Metadata.OptimizationLevel) != level {
							t.Fatal("artifact changed optimization level")
						}

						opts := []Option{WithPanicPolicy(policy)}
						if tc.name != "ordinary" {
							opts = append(opts, WithResourceLimit(1))
						}

						m := mustNewVM(t, loaded, opts...)
						var calls []string
						var managedRun bool
						loan := &selfIterableSource{
							values: []runtime.Value{runtime.Int(10), runtime.Int(20)},
							onOpen: func(method string) {
								managedRun = m.state.execution.active()
								calls = append(calls, cursorConsumer()+":"+method)
							},
						}
						out, err := m.Run(t.Context(), mustNewEnvironment(t, WithParam("src", loan)))
						requireManaged(t, err)
						rows := requireTraversalRows(t, out)
						requireManaged(t, out.Close())
						requireManaged(t, m.Close())

						route, duty := "unknown", "unknown"
						switch strings.Join(calls, ",") {
						case "scoped:Iterate":
							route = "managed"
						case "loop:Iterate":
							route = "legacy"
						}

						switch loan.closes {
						case 0:
							duty = "borrowed"
						case 1:
							duty = "iterator"
						}

						t.Logf("OWN.X3 %s %s managed-run=%t opens=%v rows=%v reads=%d closes=%d", route, duty, managedRun, calls, rows, loan.reads, loan.closes)
						if loan.reads != 3 || loan.closes != tc.wantCloses || managedRun != (tc.name != "ordinary") ||
							route == "unknown" || (route == "managed") != (tc.name == "source") {
							t.Fatalf("opens=%v reads=%d closes=%d want=%d", calls, loan.reads, loan.closes, tc.wantCloses)
						}
					})
				}
			})
		})
	}
}

// Labels are debug names only. Stripping them keeps a source loop managed,
// and a hand-written loop label cannot make a projection managed.
func TestManagedTraversalIgnoresLabels(t *testing.T) {
	for _, tc := range []struct {
		edit       func(*bytecode.Program)
		name       string
		query      string
		wantCloses int
	}{
		{name: "stripped", query: "RETURN (FOR x IN @src RETURN x)", edit: func(p *bytecode.Program) { p.Metadata.Labels = nil }},
		{name: "forged", query: "RETURN @src[*]", wantCloses: 1, edit: func(p *bytecode.Program) {
			labels := make(map[int]string, len(p.Metadata.Labels))
			for pc, inst := range p.Bytecode {
				if inst.Opcode == bytecode.OpIterNext {
					labels[pc] = "for.in.forged.cond"
				}
			}
			p.Metadata.Labels = labels
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			traversalModes(t, func(t *testing.T, level compiler.OptimizationLevel, policy PanicPolicy) {
				program := mustCompileAt(t, level, tc.query)
				tc.edit(program)
				loan := &selfIterableSource{values: []runtime.Value{runtime.Int(10), runtime.Int(20)}}
				m := mustNewVM(t, program, WithResourceLimit(1), WithPanicPolicy(policy))
				out, err := m.Run(t.Context(), mustNewEnvironment(t, WithParam("src", loan)))
				requireManaged(t, err)
				requireTraversalRows(t, out)
				requireManaged(t, out.Close())
				requireManaged(t, m.Close())
				if loan.closes != tc.wantCloses {
					t.Fatalf("closes=%d", loan.closes)
				}
			})
		})
	}
}

// A managed VM refuses markers that do not name the instructions they claim.
func TestManagedTraversalRejectsInvalidMarkers(t *testing.T) {
	program := mustCompileAt(t, compiler.None, "RETURN (FOR x IN @src RETURN x)")
	if len(program.Metadata.ManagedLoops) != 1 {
		t.Fatalf("loops=%v", program.Metadata.ManagedLoops)
	}

	program.Metadata.ManagedLoops[0].Close--
	if _, err := NewWith(program, WithResourceLimit(1)); !errors.Is(err, bytecode.ErrInvalidProgram) {
		t.Fatalf("managed VM accepted an invalid marker: %v", err)
	}

	// Default execution ignores the markers.
	m, err := NewWith(program)
	requireManaged(t, err)
	requireManaged(t, m.Close())
}
