package diagnostics

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/MontFerret/ferret/v2/pkg/bytecode"
	"github.com/MontFerret/ferret/v2/pkg/diagnostics"
	"github.com/MontFerret/ferret/v2/pkg/source"
	"github.com/MontFerret/ferret/v2/pkg/vm/internal/frame"
)

// Render one trace per set, with independent spans for each distinct
// diagnostic. A repeated member keeps its position and shares its view.
func traceRuntimeSet(cause error, set *RuntimeErrorSet, program *bytecode.Program, stack []frame.TraceEntry) error {
	if len(stack) == 0 {
		return cause
	}

	var views map[*diagnostics.Diagnostic]*RuntimeError
	var previous *tracedError
	var spans []diagnostics.ErrorSpan
	var note string

	for _, item := range set.Errors() {
		if !needsTrace(item) || views[item.Diagnostic] != nil {
			continue
		}

		if views == nil {
			spans, note = callStackSpans(program, stack), stackNote(stack)
			if len(spans) == 0 && note == "" {
				return cause
			}

			views = make(map[*diagnostics.Diagnostic]*RuntimeError, set.Size())
			if cause != set {
				previous, _ = errors.AsType[*tracedError](cause)
			}
		}

		// A managed inner execution may have traced this member on
		// its own before ordinary execution selected the whole set.
		if previous != nil && previous.original.Diagnostic == item.Diagnostic {
			views[item.Diagnostic] = previous.view
		} else {
			views[item.Diagnostic] = withTrace(item, spans, note)
		}
	}

	if views == nil {
		return cause
	}

	return newTracedErrorSet(cause, set, views)
}

func traceRuntimeError(cause error, item *RuntimeError, program *bytecode.Program, stack []frame.TraceEntry) error {
	if len(stack) == 0 || !needsTrace(item) {
		return cause
	}

	spans, note := callStackSpans(program, stack), stackNote(stack)
	if len(spans) == 0 && note == "" {
		return cause
	}

	return &tracedError{cause: cause, original: item, view: withTrace(item, spans, note)}
}

func needsTrace(err *RuntimeError) bool {
	// A deeper frame may have had only names or only source locations.
	// Never combine its partial trace with a different caller's.
	return err != nil && err.Diagnostic != nil && !strings.Contains(err.Note, vmStackNotePrefix) && !hasStackTraceLabel(err.Spans)
}

func withTrace(err *RuntimeError, spans []diagnostics.ErrorSpan, note string) *RuntimeError {
	view := *err.Diagnostic
	view.Note = joinStackNote(view.Note, note)
	view.Spans = slices.Concat(spans, err.Spans)

	return &RuntimeError{Diagnostic: &view}
}

func hasStackTraceLabel(spans []diagnostics.ErrorSpan) bool {
	for _, span := range spans {
		if strings.HasPrefix(span.Label, "called from ") {
			return true
		}
	}

	return false
}

func callStackSpans(program *bytecode.Program, callStack []frame.TraceEntry) []diagnostics.ErrorSpan {
	if len(callStack) == 0 {
		return nil
	}

	spans := make([]diagnostics.ErrorSpan, 0, len(callStack))

	for i, entry := range callStack {
		span := SpanAt(program, entry.CallSitePC)
		if span.Start < 0 || span.End < 0 {
			continue
		}

		var label string
		if name := strings.TrimSpace(entry.FnName); name != "" {
			label = fmt.Sprintf("called from %s (#%d)", name, i+1)
		} else {
			label = fmt.Sprintf("called from (#%d)", i+1)
		}

		spans = append(spans, diagnostics.NewSecondaryErrorSpan(span, label))
	}

	return spans
}

func buildSpans(program *bytecode.Program, callStack []frame.TraceEntry, mainSpan source.Span, label string) []diagnostics.ErrorSpan {
	spans := callStackSpans(program, callStack)
	spans = append(spans, diagnostics.NewMainErrorSpan(mainSpan, label))

	return spans
}

func stackNote(callStack []frame.TraceEntry) string {
	if len(callStack) == 0 {
		return ""
	}

	names := make([]string, 0, len(callStack))

	// callStack is nearest -> farthest; render as outer -> ... -> inner
	for i := len(callStack) - 1; i >= 0; i-- {
		entry := callStack[i]
		name := strings.TrimSpace(entry.FnName)
		if name == "" {
			if entry.FnID == bytecode.NoFunction {
				continue
			}

			name = fmt.Sprintf("#%d", entry.FnID)
		}

		names = append(names, name)
	}

	if len(names) == 0 {
		return ""
	}

	return vmStackNotePrefix + strings.Join(names, " -> ")
}

func appendStackNote(note string, callStack []frame.TraceEntry) string {
	return joinStackNote(note, stackNote(callStack))
}

func joinStackNote(note, stack string) string {
	if stack == "" {
		return note
	}

	if strings.Contains(note, vmStackNotePrefix) || strings.Contains(note, stack) {
		return note
	}

	if note == "" {
		return stack
	}

	return note + "\n" + stack
}
