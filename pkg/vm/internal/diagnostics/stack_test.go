package diagnostics

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/bytecode"
	"github.com/MontFerret/ferret/v2/pkg/diagnostics"
	"github.com/MontFerret/ferret/v2/pkg/source"
	"github.com/MontFerret/ferret/v2/pkg/vm/internal/frame"
)

func TestBorrowedRuntimeTrace(t *testing.T) {
	p := &bytecode.Program{Source: source.NewAnonymous("RETURN run()")}
	p.Metadata.DebugSpans = []source.Span{{Start: 7, End: 10}}
	trace := []frame.TraceEntry{{FnName: "run"}}
	other := []frame.TraceEntry{{FnName: "outer"}}

	for _, name := range []string{"direct", "wrapped", "cleanup"} {
		t.Run(name, func(t *testing.T) {
			cause := errors.New("failure")
			cached := NewRuntimeError(p, 1, UncaughtError, "host", "here", "hint", "detail", cause)
			before := slices.Clone(cached.Spans)
			var host error = cached
			if name == "wrapped" {
				host = fmt.Errorf("wrapped: %w", cached)
			}

			if got := WrapRuntimeError(p, 1, nil, host, false); got != host {
				t.Fatal("unnecessary wrapper without a trace")
			}

			var got error
			if name == "cleanup" {
				closeErr := errors.New("close")
				got = WrapRuntimeErrorWithCleanup(p, 1, trace, host, closeErr, true)
				if !errors.Is(got, closeErr) {
					t.Fatal("lost cleanup")
				}
			} else {
				got = WrapRuntimeError(p, 1, trace, host, false)
			}

			if again := WrapRuntimeError(p, 1, other, got, false); again != got {
				t.Fatal("replaced the deeper trace")
			}

			d, ok := errors.AsType[*RuntimeError](got)
			if !ok || !errors.Is(got, host) || !errors.Is(got, cached) || !errors.Is(got, cause) ||
				d.Note != "detail\nVM stack: run" || d.Hint != "hint" || d.Source.ID() != p.Source.ID() ||
				len(d.Spans) != 2 || d.Spans[0].Label != "called from run (#1)" || d.Spans[1] != before[0] {
				t.Fatalf("wrong presentation: %v", got)
			}

			if strings.Count(d.Format(), "VM stack:") != 1 || cached.Note != "detail" ||
				!slices.Equal(cached.Spans, before) || cached.Cause != cause {
				t.Fatal("duplicated the trace or modified the original")
			}
		})
	}
}

func TestBorrowedPartialTrace(t *testing.T) {
	p := &bytecode.Program{Source: source.NewAnonymous("RETURN run()")}
	p.Metadata.DebugSpans = []source.Span{{Start: 7, End: 10}}
	cached := NewRuntimeError(p, 1, UncaughtError, "host", "", "", "VM stack: deepest", nil)
	label := diagnostics.NewSecondaryErrorSpan(p.Metadata.DebugSpans[0], "called from deepest (#1)")
	withLabel := NewRuntimeError(p, 1, UncaughtError, "host", "", "", "detail", nil)
	withLabel.Spans = append(withLabel.Spans, label)

	for _, input := range []*RuntimeError{cached, withLabel} {
		wrapper := fmt.Errorf("outer: %w", input)
		note, spans := input.Note, slices.Clone(input.Spans)
		got := WrapRuntimeError(p, 1, []frame.TraceEntry{{FnName: "caller"}}, wrapper, false)
		if got != wrapper || input.Note != note || !slices.Equal(input.Spans, spans) {
			t.Error("mixed an outer caller into a deeper trace")
		}
	}
}

func TestBorrowedMixedTraceSet(t *testing.T) {
	p := &bytecode.Program{Source: source.NewAnonymous("RETURN run()")}
	p.Metadata.DebugSpans = []source.Span{{Start: 7, End: 10}}
	deep := NewRuntimeError(p, 1, UncaughtError, "first", "", "", "VM stack: inner", nil)
	plain := NewRuntimeError(p, 1, UncaughtError, "next", "", "", "", nil)
	set := NewRuntimeErrorSet(2)
	set.Add(deep)
	set.Add(plain)

	left := diagnostics.NewUnexpectedError(source.Source{}, "earlier native diagnostic")
	host := errors.Join(left, set)
	trace := []frame.TraceEntry{{FnName: "run"}}
	got := WrapRuntimeError(p, 1, trace, host, false)
	group, ok := errors.AsType[*RuntimeErrorSet](got)
	if !ok || group.Size() != 2 || group.First() != deep || group.Last().Note != "VM stack: run" || plain.Note != "" {
		t.Fatal("failed to isolate the untraced member")
	}

	first, _ := errors.AsType[*RuntimeError](got)
	native, _ := errors.AsType[*diagnostics.Diagnostic](got)
	if first != deep || native != left || WrapRuntimeError(p, 1, trace, got, false) != got {
		t.Fatal("lost match order or changed a completed trace")
	}
}

func TestBorrowedTraceRewrap(t *testing.T) {
	p := &bytecode.Program{Source: source.NewAnonymous("RETURN run()")}
	p.Metadata.DebugSpans = []source.Span{{Start: 7, End: 10}}
	inner := []frame.TraceEntry{{FnName: "inner"}}
	outer := []frame.TraceEntry{{FnName: "outer"}}
	single := NewRuntimeError(p, 1, UncaughtError, "single", "", "", "", nil)
	set := NewRuntimeErrorSet(1)
	set.Add(NewRuntimeError(p, 1, UncaughtError, "member", "", "", "", nil))

	for _, cached := range []error{single, set} {
		host := errors.Join(fmt.Errorf("host: %w", cached), set)
		first := WrapRuntimeError(p, 1, inner, host, true)
		if again := WrapRuntimeError(p, 1, outer, first, true); again != first {
			t.Errorf("reclassified or replaced the first %T trace", cached)
		}

		later, _ := errors.AsType[*RuntimeErrorSet](first)
		if cached == single && later != set {
			t.Error("decorated a later set")
		}

		work := errors.New("work failed")
		ordinary := WrapRuntimeError(p, 1, inner, errors.Join(work, cached), false)
		managed := WrapRuntimeError(p, 1, outer, ordinary, true)
		d, ok := errors.AsType[*RuntimeError](managed)
		if !ok || d.Message != work.Error() || d.Note != "VM stack: outer" ||
			!errors.Is(managed, ordinary) || !errors.Is(managed, work) || !errors.Is(managed, cached) {
			t.Errorf("managed wrap selected a later %T: %v", cached, managed)
		}
	}
}

func TestBorrowedSharedMember(t *testing.T) {
	p := &bytecode.Program{Source: source.NewAnonymous("RETURN run()")}
	p.Metadata.DebugSpans = []source.Span{{Start: 7, End: 10}}
	set := NewRuntimeErrorSet(2)
	set.Add(NewRuntimeError(p, 1, UncaughtError, "one", "", "", "", nil))
	set.Add(NewRuntimeError(p, 1, UncaughtError, "two", "", "", "", nil))
	host := errors.Join(set.First(), set)

	for _, managed := range []bool{false, true} {
		inner := WrapRuntimeError(p, 1, []frame.TraceEntry{{FnName: "inner"}}, host, managed)
		outer := WrapRuntimeError(p, 1, []frame.TraceEntry{{FnName: "outer"}}, inner, !managed)
		view, ok := errors.AsType[*RuntimeErrorSet](outer)
		if !ok || view.Size() != 2 {
			t.Fatalf("lost the diagnostic set: %v", outer)
		}

		first, _ := errors.AsType[*RuntimeError](outer)
		if first != view.First() || first.Note != "VM stack: inner" {
			t.Errorf("managed inner=%t: inconsistent first member, %q vs %q", managed, first.Note, view.First().Note)
		}

		want := "VM stack: inner"
		if managed {
			want = "VM stack: outer"
		}

		if view.Last().Note != want || set.First().Note != "" || set.Last().Note != "" {
			t.Errorf("wrong remaining trace: %q", view.Last().Note)
		}
	}
}
