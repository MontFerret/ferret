package vm

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/compiler"
	"github.com/MontFerret/ferret/v2/pkg/diagnostics"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/source"
	rtdiagnostics "github.com/MontFerret/ferret/v2/pkg/vm/internal/diagnostics"
)

func TestReusedDiagnosticCallers(t *testing.T) {
	for _, mode := range []string{"serial", "concurrent"} {
		t.Run(mode, func(t *testing.T) {
			seed := mustNewVM(t, mustCompileAt(t, compiler.None, "RETURN 1 / @zero"))
			_, cached := seed.Run(t.Context(), mustNewEnvironment(t, WithParam("zero", runtime.ZeroInt)))
			if err := seed.Close(); err != nil {
				t.Fatal(err)
			}

			original, ok := errors.AsType[*RuntimeError](cached)
			if !ok || !errors.Is(cached, runtime.ErrDivisionByZero) || original.Note != "" || len(original.Spans) != 1 {
				t.Fatalf("unexpected seed: %v", cached)
			}

			spans := slices.Clone(original.Spans)
			names := [...]string{"alphax", "betax"}
			var barrier, workers sync.WaitGroup
			var results, hosts [2]error
			var calls [2]func()

			barrier.Add(len(names))
			for i, name := range names {
				m := mustNewVM(t, mustCompileAt(t, compiler.None, "FUNC "+name+"() => FAIL() RETURN "+name+"()"))
				t.Cleanup(func() {
					if err := m.Close(); err != nil {
						t.Error(err)
					}
				})

				hosts[i] = errors.Join(errors.New("work failed"), cached)
				env := mustNewEnvironment(t, WithFunction("FAIL", func(context.Context, ...runtime.Value) (runtime.Value, error) {
					if mode == "concurrent" {
						barrier.Done()
						barrier.Wait()
					}

					return runtime.None, hosts[i]
				}))

				calls[i] = func() { _, results[i] = m.Run(t.Context(), env) }
			}

			for _, run := range calls {
				if mode == "concurrent" {
					workers.Go(run)
				} else {
					run()
				}
			}

			workers.Wait()
			for i, err := range results {
				d, ok := errors.AsType[*RuntimeError](err)
				if !ok || !errors.Is(err, hosts[i]) || !errors.Is(err, cached) || !errors.Is(err, runtime.ErrDivisionByZero) {
					t.Fatalf("lost host error: %v", err)
				}

				if d == original || d.Diagnostic == original.Diagnostic || d.Note != "VM stack: "+names[i] ||
					len(d.Spans) != 2 || d.Spans[0].Label != "called from "+names[i]+" (#1)" || d.Spans[1] != spans[0] {
					t.Errorf("caller %s: %q %+v", names[i], d.Note, d.Spans)
				}
			}

			if original.Note != "" || !slices.Equal(original.Spans, spans) {
				t.Errorf("modified cached diagnostic: %q %+v", original.Note, original.Spans)
			}
		})
	}
}

func TestReusedDiagnosticSet(t *testing.T) {
	m := mustNewVM(t, mustCompileAt(t, compiler.None, "FUNC caller() => FAIL() RETURN caller()"), WithResourceLimit(1))
	defer func() {
		if err := m.Close(); err != nil {
			t.Error(err)
		}
	}()

	first := &RuntimeError{Diagnostic: diagnostics.NewUnexpectedErrorWith(source.NewAnonymous("first"), "one", context.Canceled)}
	second := &RuntimeError{Diagnostic: diagnostics.NewUnexpectedErrorWith(source.NewAnonymous("second"), "two", runtime.ErrTimeout)}
	first.Note = "existing detail"
	set := rtdiagnostics.NewRuntimeErrorSet(3)
	set.Add(first)
	set.Add(second)
	set.Add(first)
	wrapper := fmt.Errorf("host: %w", set)
	sibling := errors.New("release")
	host := errors.Join(wrapper, sibling)
	env := mustNewEnvironment(t, WithFunction("FAIL", func(context.Context, ...runtime.Value) (runtime.Value, error) {
		return runtime.None, host
	}))

	_, err := m.Run(t.Context(), env)
	view, ok := errors.AsType[*rtdiagnostics.RuntimeErrorSet](err)
	if !ok || view.Size() != 3 || err.Error() != host.Error() {
		t.Fatalf("lost set: %v", err)
	}

	for _, original := range []error{host, wrapper, set, first, first.Diagnostic, second, second.Diagnostic, sibling} {
		if !errors.Is(err, original) {
			t.Errorf("lost %T %v", original, original)
		}
	}

	if !slices.Equal(traversalCauses(err), []error{context.Canceled, runtime.ErrTimeout, context.Canceled, sibling}) {
		t.Errorf("cause order or multiplicity changed: %v", traversalCauses(err))
	}

	for i, note := range []string{"existing detail\nVM stack: caller", "VM stack: caller", "existing detail\nVM stack: caller"} {
		d, original := view.Get(i), set.Get(i)
		if d == original || d.Note != note || d.Message != original.Message || d.Source.ID() != original.Source.ID() ||
			d.Cause != original.Cause || len(d.Spans) != 1 || d.Spans[0].Label != "called from caller (#1)" {
			t.Errorf("member %d: %q %+v", i, d.Note, d.Spans)
		}
	}

	if first.Note != "existing detail" || second.Note != "" || len(first.Spans)+len(second.Spans) != 0 {
		t.Error("changed a host set member")
	}

	d, _ := errors.AsType[*RuntimeError](err)
	native, _ := errors.AsType[*diagnostics.Diagnostic](err)
	if d != view.First() || native != view.First().Diagnostic || view.First() != view.Last() {
		t.Error("typed lookups or repeated references disagree with the first member")
	}

	view.First().Spans[0].Label = "changed"
	if view.Get(1).Spans[0].Label != "called from caller (#1)" {
		t.Error("distinct members share writable trace spans")
	}
}

func BenchmarkOwnershipReusedDiagnostic(b *testing.B) {
	p := mustCompileAt(b, compiler.None, "FUNC caller() => FAIL() RETURN caller()")
	seed := *diagnostics.NewUnexpectedErrorWith(source.NewAnonymous("RETURN 1"), "failed", runtime.ErrTimeout)
	seed.Spans = []diagnostics.ErrorSpan{diagnostics.NewMainErrorSpan(source.Span{Start: 7, End: 8}, "work")}

	for _, name := range []string{"single", "set"} {
		b.Run(name, func(b *testing.B) {
			m, err := New(p)
			if err != nil {
				b.Fatal(err)
			}

			b.Cleanup(func() {
				if err := m.Close(); err != nil {
					b.Error(err)
				}
			})

			var primary, second diagnostics.Diagnostic
			first := &RuntimeError{Diagnostic: &primary}
			var host error = first
			if name == "set" {
				set := rtdiagnostics.NewRuntimeErrorSet(2)
				set.Add(first)
				set.Add(&RuntimeError{Diagnostic: &second})
				host = set
			}

			joined := errors.Join(errors.New("work failed"), host)
			env, err := NewEnvironment([]EnvironmentOption{WithFunction("FAIL", func(context.Context, ...runtime.Value) (runtime.Value, error) {
				// Each iteration starts untraced, even on the mutating baseline.
				primary, second = seed, seed

				return runtime.None, joined
			})})
			if err != nil {
				b.Fatal(err)
			}

			ctx := b.Context()
			b.ReportAllocs()
			for b.Loop() {
				out, err := m.Run(ctx, env)
				if out != nil || err == nil {
					b.Fatalf("unexpected result=%v error=%v", out, err)
				}
			}
		})
	}
}
