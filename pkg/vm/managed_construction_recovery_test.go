package vm

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/compiler"
	"github.com/MontFerret/ferret/v2/pkg/rnd"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/sdk"
	"github.com/MontFerret/ferret/v2/pkg/stdlib"
)

func TestManagedConstructionRecovery(t *testing.T) {
	for _, tc := range []struct{ name, suffix string }{
		{"failure", ""},
		{"panic", ""},
		{"retry", " ON ERROR RETRY 1 OR RETURN 9"},
		{"fallback", " ON ERROR RETURN keepx()"},
		{"protected", "?"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			traversalModes(t, func(t *testing.T, level compiler.OptimizationLevel, policy PanicPolicy) {
				checkConstructionRecovery(t, level, policy, tc.name, tc.suffix)
			})
		})
	}
}

func checkConstructionRecovery(t *testing.T, level compiler.OptimizationLevel, policy PanicPolicy, path, suffix string) {
	t.Helper()

	// The earlier catch must not supply the source span for a later panic.
	query := "LET earlier = failx()? RETURN reverse(tapx(@src))" + suffix
	work, rollback := errors.New("append failed"), context.Canceled
	var host context.Context
	var denied, kept slotProbe
	var reports []error
	var trace strings.Builder
	opens := 0
	src := &constructionList{
		List: runtime.NewArrayWith(runtime.Int(5)),
		grant: runtime.ManagedDestination(func(context.Context) (runtime.List, error) {
			trace.WriteString("N")
			opens++
			if opens > 1 {
				return &builtList{runtime.NewArray(1), func() error {
					trace.WriteString("D")

					return nil
				}}, nil
			}

			dst := &hookedDestination{runtime.NewArray(1), func(context.Context) error {
				if path == "panic" {
					panic(work)
				}

				return work
			}}

			return &builtList{dst, func() error {
				trace.WriteString("R")
				if err := denied.acquire(host); !errors.Is(err, sdk.ErrResourceLimit) {
					t.Errorf("slot refunded during rollback: %v", err)
				}

				panic(rollback)
			}}, nil
		}),
	}
	env := mustNewEnvironment(t, WithNamespace(stdlib.New()), WithParam("src", src),
		WithFunction("failx", func(context.Context, ...runtime.Value) (runtime.Value, error) {
			return nil, errors.New("previous failure")
		}),
		WithFunction("tapx", func(c context.Context, args ...runtime.Value) (runtime.Value, error) {
			host = c

			return args[0], nil
		}),
		WithFunction("keepx", func(c context.Context, _ ...runtime.Value) (runtime.Value, error) {
			trace.WriteString("K")

			return runtime.Int(7), kept.acquire(c)
		}))
	m := mustNewVM(t, mustCompileAt(t, level, query), WithResourceLimit(1), WithPanicPolicy(policy),
		WithCleanupReporter(func(e error) {
			trace.WriteString("!")
			reports = append(reports, e)
		}))
	out, payload, err := runWithin(t, t.Context(), m, env)
	fault := err
	wantReports := 1
	switch {
	case path == "panic" && policy == PanicPropagate:
		if payload != work || out != nil || err != nil || trace.String() != "NR!" {
			t.Fatalf("out=%v panic=%v err=%v trace=%s", out, payload, err, trace.String())
		}
	case path == "failure" || path == "panic":
		wantReports = 0
		var diag *RuntimeError
		if out != nil || payload != nil || !errors.As(err, &diag) || !slices.Equal(traversalCauses(err), []error{work, rollback}) || trace.String() != "NR" {
			t.Fatalf("out=%v panic=%v causes=%v trace=%s", out, payload, traversalCauses(err), trace.String())
		}

		start := strings.Index(query, "reverse")
		if len(diag.Spans) == 0 || diag.Spans[0].Span.Start != start || diag.Spans[0].Span.End != start+len("reverse") {
			t.Fatalf("lost construction span: %v, want reverse at %d", diag.Spans, start)
		}
	default:
		if out == nil || payload != nil || err != nil {
			t.Fatalf("out=%v panic=%v err=%v", out, payload, err)
		}

		switch path {
		case "retry":
			list, ok := out.Root().(runtime.List)
			if !ok {
				t.Fatalf("expected successful retry, got %v trace=%s", out.Root(), trace.String())
			}

			v, err := list.At(t.Context(), 0)
			if err != nil || v != runtime.Int(5) || trace.String() != "NR!N" {
				t.Fatalf("retry=%v, %v trace=%s", v, err, trace.String())
			}
		case "fallback":
			if out.Root() != runtime.Int(7) || trace.String() != "NR!K" {
				t.Fatalf("fallback=%v trace=%s", out.Root(), trace.String())
			}
		case "protected":
			if out.Root() != runtime.None || trace.String() != "NR!" {
				t.Fatalf("protected=%v trace=%s", out.Root(), trace.String())
			}
		}

		requireManaged(t, out.Close())
	}

	if wantReports == 1 && len(reports) == 1 {
		fault = reports[0]
	}

	var cleanup *runtime.CleanupPanic
	if !errors.As(fault, &cleanup) || cleanup.Payload != rollback || len(cleanup.Stack) == 0 {
		t.Fatalf("missing rollback panic details: %v", fault)
	}

	// The next run succeeds without replaying any assigned or reported fault.
	trace.Reset()
	next := mustRunResult(t, m, env)
	requireManaged(t, next.Close())
	requireManaged(t, m.Close())
	if trace.String() != "ND" || len(reports) != wantReports || denied.starts != 0 || kept.starts != kept.releases {
		t.Fatalf("reuse trace=%s reports=%v denied=%+v kept=%+v", trace.String(), reports, denied, kept)
	}
}

// A plain factory uses no slot, even when its incomplete result needs cleanup.
// On fallback the work is caught and only the physical rollback is reported.
func TestManagedConstructionPlainRollback(t *testing.T) {
	traversalModes(t, func(t *testing.T, level compiler.OptimizationLevel, policy PanicPolicy) {
		work, fault := errors.New("write"), errors.New("plain rollback")
		var trace strings.Builder
		src := &constructionList{
			List: runtime.NewArrayWith(runtime.Int(5)),
			grant: runtime.PlainDestination(func(context.Context) (runtime.List, error) {
				dst := &hookedDestination{runtime.NewArray(1), func(context.Context) error { return work }}

				return &builtList{dst, func() error {
					trace.WriteString("R")

					return fault
				}}, nil
			}),
		}
		var host slotProbe
		env := mustNewEnvironment(t, WithNamespace(stdlib.New()), WithParam("src", src),
			WithFunction("holdx", func(c context.Context, args ...runtime.Value) (runtime.Value, error) {
				return args[0], host.acquire(c)
			}),
			WithFunction("fallbackx", func(context.Context, ...runtime.Value) (runtime.Value, error) {
				trace.WriteString("F")

				return runtime.Int(9), nil
			}))
		query := "RETURN random::shuffle(holdx(@src)) ON ERROR RETURN fallbackx()"
		m := mustNewVM(t, mustCompileAt(t, level, query), WithResourceLimit(1), WithPanicPolicy(policy),
			WithCleanupReporter(func(err error) {
				trace.WriteString("!")
				if err != fault {
					t.Errorf("reported %v, want %v", err, fault)
				}
			}))
		out, err := m.Run(rnd.WithContext(t.Context(), rnd.NewSeed(42)), env)
		requireManaged(t, err)
		if out.Root() != runtime.Int(9) {
			t.Fatalf("fallback=%v", out.Root())
		}

		requireManaged(t, out.Close())
		requireManaged(t, m.Close())
		if trace.String() != "R!F" || host.starts != 1 || host.releases != 1 {
			t.Fatalf("trace=%s host=%+v", trace.String(), host)
		}
	})
}
