package compiler_test

import (
	"strings"
	"testing"

	pkgdiagnostics "github.com/MontFerret/ferret/v2/pkg/diagnostics"
	parserd "github.com/MontFerret/ferret/v2/pkg/parser/diagnostics"
	"github.com/MontFerret/ferret/v2/pkg/source"
	"github.com/MontFerret/ferret/v2/test/spec"
	. "github.com/MontFerret/ferret/v2/test/spec/compile"
)

func TestSyntaxErrorsWaitfor(t *testing.T) {
	RunSpecs(t, []spec.Spec{
		Failure(`RETURN WAITFOR ANY {}`, E{
			Kind:    parserd.SyntaxError,
			Message: "WAITFOR ANY group requires at least one arm",
			Hint:    "Add at least one expression or event subscription between the braces.",
		}, "WAITFOR ANY rejects an empty group"),
		Failure(`RETURN WAITFOR VALUE ALL {}`, E{
			Kind:    parserd.SyntaxError,
			Message: "WAITFOR VALUE ALL group requires at least one arm",
			Hint:    "Add at least one expression or event subscription between the braces.",
		}, "WAITFOR VALUE ALL rejects an empty group"),
		Failure(`RETURN WAITFOR EVENT ANY {}`, E{
			Kind:    parserd.SyntaxError,
			Message: "WAITFOR EVENT ANY group requires at least one arm",
			Hint:    "Add at least one expression or event subscription between the braces.",
		}, "WAITFOR EVENT ANY rejects an empty group"),
		Failure(`RETURN WAITFOR EVENT IN @source`, E{
			Kind:    parserd.SyntaxError,
			Message: "Expected event expression after 'EVENT' in WAITFOR",
			Hint:    `Provide an event name expression, e.g. WAITFOR EVENT "message" IN source.`,
		}, "WAITFOR EVENT requires an event expression"),
		Failure(`RETURN WAITFOR EVENT "message" @source`, E{
			Kind:    parserd.SyntaxError,
			Message: "Expected 'IN' after event expression in WAITFOR EVENT",
			Hint:    `Add IN <expression> after the event expression, e.g. WAITFOR EVENT "message" IN source.`,
		}, "WAITFOR EVENT requires IN between its operands"),
		Failure(`RETURN WAITFOR EVENT "message" IN`, E{
			Kind:    parserd.SyntaxError,
			Message: "Expected source expression after 'IN' in WAITFOR EVENT",
			Hint:    `Provide an observable source expression, e.g. WAITFOR EVENT "message" IN source.`,
		}, "WAITFOR EVENT requires a source expression"),
		Failure(`
			LET ok = WAITFOR EXISTS
			RETURN ok
		`, E{
			Kind:    parserd.SyntaxError,
			Message: "Expected expression after 'EXISTS' in WAITFOR predicate",
			Hint:    "Provide an expression after EXISTS, e.g. WAITFOR EXISTS x.",
		}, "Missing WAITFOR EXISTS expression"),
		Failure(`
			LET ok = WAITFOR NOT EXISTS
			RETURN ok
		`, E{
			Kind:    parserd.SyntaxError,
			Message: "Expected expression after 'NOT EXISTS' in WAITFOR predicate",
			Hint:    "Provide an expression after NOT EXISTS, e.g. WAITFOR NOT EXISTS x.",
		}, "Missing WAITFOR NOT EXISTS expression"),
		Failure(`
			LET ok = WAITFOR VALUE
			RETURN ok
		`, E{
			Kind:    parserd.SyntaxError,
			Message: "Expected expression after 'VALUE' in WAITFOR predicate",
			Hint:    "Provide an expression after VALUE, e.g. WAITFOR VALUE x.",
		}, "Missing WAITFOR VALUE expression"),
		Failure(`
			LET ok = WAITFOR TRUE TIMEOUT
			RETURN ok
		`, E{
			Kind:    parserd.SyntaxError,
			Message: "Expected value after 'TIMEOUT' in WAITFOR clause",
			Hint:    "Provide a duration, e.g. TIMEOUT 100ms.",
		}, "Missing WAITFOR TIMEOUT value"),
		Failure(`
			LET ok = WAITFOR TRUE EVERY
			RETURN ok
		`, E{
			Kind:    parserd.SyntaxError,
			Message: "Expected value after 'EVERY' in WAITFOR clause",
			Hint:    "Provide a duration, e.g. EVERY 100ms.",
		}, "Missing WAITFOR EVERY value"),
		Failure(`
			LET ok = WAITFOR TRUE BACKOFF
			RETURN ok
		`, E{
			Kind:    parserd.SyntaxError,
			Message: "Expected value after 'BACKOFF' in WAITFOR clause",
			Hint:    "Provide a backoff strategy, e.g. BACKOFF LINEAR.",
		}, "Missing WAITFOR BACKOFF strategy"),
		Failure(`
			LET ok = WAITFOR TRUE JITTER
			RETURN ok
		`, E{
			Kind:    parserd.SyntaxError,
			Message: "Expected value after 'JITTER' in WAITFOR clause",
			Hint:    "Provide a jitter value between 0 and 1, e.g. JITTER 0.2.",
		}, "Missing WAITFOR JITTER value"),
		Failure(`
			LET ok = WAITFOR TRUE EVERY 50ms,
			RETURN ok
		`, E{
			Kind: parserd.SyntaxError,
		}, "Missing WAITFOR EVERY cap value"),
		Failure(`
			LET ok = WAITFOR TRUE EVERY 50ms 2s
			RETURN ok
		`, E{
			Kind: parserd.SyntaxError,
		}, "Missing comma in WAITFOR EVERY cap clause"),
		Failure(`
			LET obs = {}
			LET ok = WAITFOR EVENT "test" IN obs FILTER .type == "match"
			RETURN ok
		`, E{
			Kind: parserd.SyntaxError,
		}, "Legacy FILTER keyword is invalid in WAITFOR EVENT"),
		Failure(`
			LET obs = {}
			LET ok = WAITFOR EVENT "test" IN obs TIMEOUT 5s EVERY 250ms
			RETURN ok
		`, E{
			Kind:    parserd.SyntaxError,
			Message: "EVERY is not valid for WAITFOR EVENT",
			Hint:    "Remove EVERY; event waits subscribe to the event stream and use TIMEOUT as the wait deadline. Use WAITFOR VALUE ... EVERY ... for polling expressions.",
		}, "WAITFOR EVENT rejects EVERY after TIMEOUT"),
		Failure(`
			LET obs = {}
			LET btn = {}
			LET ok = WAITFOR EVENT "test" IN obs
				TRIGGER (
					btn <- "click"
				)
				TIMEOUT 5s
				EVERY 250ms
			RETURN ok
		`, E{
			Kind:    parserd.SyntaxError,
			Message: "EVERY is not valid for WAITFOR EVENT",
			Hint:    "Remove EVERY; event waits subscribe to the event stream and use TIMEOUT as the wait deadline. Use WAITFOR VALUE ... EVERY ... for polling expressions.",
		}, "WAITFOR EVENT trigger block rejects EVERY after TIMEOUT"),
		Failure(`
			LET obs = {}
			LET ok = WAITFOR EVENT "test" IN obs
				TRIGGER
				TIMEOUT 5s
			RETURN ok
		`, E{
			Kind:    parserd.SyntaxError,
			Message: "Expected trigger statement after 'TRIGGER' in WAITFOR EVENT",
			Hint:    "Use a side-effect statement or TRIGGER (...), e.g. TRIGGER target <- \"click\".",
		}, "WAITFOR EVENT TRIGGER requires a body"),
		Failure(`
			LET obs = {}
			LET ok = WAITFOR EVENT "test" IN obs
				TRIGGER WAITFOR EVENT "inner" IN obs
				TIMEOUT 5s
			RETURN ok
		`, E{
			Kind:    parserd.SyntaxError,
			Message: "Nested WAITFOR in TRIGGER shorthand must use a parenthesized block",
			Hint:    "Use TRIGGER (...), e.g. TRIGGER (WAITFOR EVENT \"ready\" IN target).",
		}, "WAITFOR EVENT TRIGGER shorthand rejects nested WAITFOR"),
		Failure(`
			LET obs = {}
			LET ok = WAITFOR EVENT "test" IN obs
				TRIGGER 1 + 2
				TIMEOUT 5s
			RETURN ok
		`, E{
			Kind:    parserd.SyntaxError,
			Message: "Expected trigger statement after 'TRIGGER' in WAITFOR EVENT",
			Hint:    "Use a side-effect statement or TRIGGER (...), e.g. TRIGGER target <- \"click\".",
		}, "WAITFOR EVENT TRIGGER shorthand rejects arbitrary expressions"),
	})
}

func TestSyntaxErrorsWaitforEmptyGroupDoesNotHijackEarlierError(t *testing.T) {
	query := "RETURN [1,,2]\nRETURN WAITFOR ANY {}"
	_, err := mustNewCompiler(t).Compile(t.Context(), source.NewAnonymous(query))
	if err == nil {
		t.Fatal("expected compilation error")
	}

	diag := firstCompilationError(err)
	if diag == nil {
		t.Fatalf("expected diagnostic, got %v", err)
	}

	if strings.Contains(diag.Message, "WAITFOR ANY group") {
		t.Fatalf("earlier syntax error was replaced by later empty-group diagnostic: %s", diag.Message)
	}
}

func TestSyntaxErrorsWaitforEmptyGroupsUseTheirOwnSpans(t *testing.T) {
	query := "LET first = WAITFOR ANY {}\nRETURN WAITFOR VALUE ALL {}"
	_, err := mustNewCompiler(t).Compile(t.Context(), source.NewAnonymous(query))
	if err == nil {
		t.Fatal("expected compilation error")
	}

	wantLines := map[string]int{
		"WAITFOR ANY group requires at least one arm":       1,
		"WAITFOR VALUE ALL group requires at least one arm": 2,
	}
	found := make(map[string]bool, len(wantLines))
	set, ok := err.(*pkgdiagnostics.DiagnosticSet)
	if !ok {
		t.Fatalf("expected diagnostic set, got %T", err)
	}

	for _, diag := range set.Errors() {
		wantLine, relevant := wantLines[diag.Message]
		if !relevant {
			continue
		}

		if len(diag.Spans) == 0 {
			t.Fatalf("diagnostic %q has no span", diag.Message)
		}

		span := diag.Spans[0].Span
		if got := query[span.Start:span.End]; got != "{}" {
			t.Fatalf("diagnostic %q points at %q", diag.Message, got)
		}

		position := diag.Source.PositionAt(span)
		if position.Line != wantLine {
			t.Fatalf("diagnostic %q points at line %d, want %d", diag.Message, position.Line, wantLine)
		}

		found[diag.Message] = true
	}
	for message := range wantLines {
		if !found[message] {
			t.Fatalf("missing diagnostic %q in %v", message, err)
		}
	}
}

func TestSyntaxErrorsWaitforNestedEventOperands(t *testing.T) {
	c := mustNewCompiler(t)
	for _, operand := range []string{
		"(WAITFOR VALUE true)",
		"((WAITFOR VALUE true))",
		"(WAITFOR EVENT 'inner' IN @s)",
		"[WAITFOR VALUE true]",
		"{x: WAITFOR VALUE true}",
		"`a${({x: [WAITFOR VALUE true]})}`",
	} {
		for _, prefix := range []string{"", "// é😀\n"} {
			start := prefix + "RETURN WAITFOR EVENT " + operand
			for _, tc := range []struct {
				name, tail, message, hint, label, anchor string
			}{
				{
					name:    "missing IN",
					tail:    " @s",
					message: "Expected 'IN' after event expression in WAITFOR EVENT",
					hint:    `Add IN <expression> after the event expression, e.g. WAITFOR EVENT "message" IN source.`,
					label:   "missing IN",
					anchor:  "@",
				},
				{
					name:    "missing source",
					tail:    " IN",
					message: "Expected source expression after 'IN' in WAITFOR EVENT",
					hint:    `Provide an observable source expression, e.g. WAITFOR EVENT "message" IN source.`,
					label:   "missing source expression",
					anchor:  "IN",
				},
			} {
				t.Run(prefix+operand+"/"+tc.name, func(t *testing.T) {
					query := start + tc.tail
					ds := diagnosticsForEdit(t, c, query)
					if len(ds) != 1 {
						t.Fatalf("expected one diagnostic, got %v", ds)
					}

					diag := ds[0]
					if diag.Kind != parserd.SyntaxError || diag.Message != tc.message || diag.Hint != tc.hint {
						t.Fatalf("unexpected diagnostic: %+v", diag)
					}

					offset := strings.LastIndex(query, tc.anchor)
					want := pkgdiagnostics.NewMainErrorSpan(source.Span{Start: offset, End: offset + len(tc.anchor)}, tc.label)
					if len(diag.Spans) != 1 || diag.Spans[0] != want {
						t.Fatalf("spans = %+v, want %+v", diag.Spans, want)
					}
				})
			}

			t.Run(prefix+operand+"/repaired", func(t *testing.T) {
				if ds := diagnosticsForEdit(t, c, start+" IN @s"); len(ds) != 0 {
					t.Fatalf("repaired event operand: %v", ds)
				}
			})
		}
	}
}

func TestSyntaxErrorsWaitforPreservesInnerOperandErrors(t *testing.T) {
	c := mustNewCompiler(t)
	for _, group := range []struct{ open, close string }{
		{"(", ")"},
		{"[", "]"},
		{"{x: ", "}"},
		{"`a${", "}`"},
	} {
		t.Run(group.open, func(t *testing.T) {
			prefix := "RETURN WAITFOR EVENT " + group.open
			suffix := group.close + " IN @s"
			query := prefix + "WAITFOR EVENT IN" + suffix
			ds := diagnosticsForEdit(t, c, query)
			if len(ds) != 1 || ds[0].Message != "Expected event expression after 'EVENT' in WAITFOR" {
				t.Fatalf("expected inner operand error, got %v", ds)
			}

			offset := strings.LastIndex(query, "EVENT")
			want := pkgdiagnostics.NewMainErrorSpan(source.Span{Start: offset, End: offset + len("EVENT")}, "missing event expression")
			if len(ds[0].Spans) != 1 || ds[0].Spans[0] != want {
				t.Fatalf("spans = %+v, want %+v", ds[0].Spans, want)
			}

			if ds := diagnosticsForEdit(t, c, prefix+"WAITFOR EVENT 'inner' IN @s"+suffix); len(ds) != 0 {
				t.Fatalf("repaired inner operand: %v", ds)
			}
		})
	}
}

func TestSyntaxErrorsWaitforMissingInKeepsIndependentErrors(t *testing.T) {
	c := mustNewCompiler(t)
	const query = "LET event = WAITFOR EVENT (WAITFOR EVENT 'inner' IN @s) @s\nRETURN `x\\"
	ds := diagnosticsForEdit(t, c, query)
	if len(ds) != 2 || ds[0].Message != "Expected 'IN' after event expression in WAITFOR EVENT" || ds[1].Message != "Incomplete escape sequence in template literal" {
		t.Fatalf("expected missing IN and independent escape error, got %v", ds)
	}

	for i, anchor := range []string{"@", "\\"} {
		offset := strings.LastIndex(query, anchor)
		if len(ds[i].Spans) != 1 || ds[i].Spans[0].Span != (source.Span{Start: offset, End: offset + 1}) {
			t.Fatalf("diagnostic %d spans = %+v", i, ds[i].Spans)
		}
	}

	if ds := diagnosticsForEdit(t, c, "LET event = WAITFOR EVENT (WAITFOR EVENT 'inner' IN @s) IN @s\nRETURN `x\\\\`"); len(ds) != 0 {
		t.Fatalf("repaired independent errors: %v", ds)
	}
}

func TestSyntaxErrorsWaitforIncompleteInnerWaitOwnsFailure(t *testing.T) {
	c := mustNewCompiler(t)
	for _, tc := range []struct{ wait, message, anchor string }{
		{"WAITFOR VALUE", "Expected expression after 'VALUE' in WAITFOR predicate", "VALUE"},
		{"WAITFOR EVENT IN", "Expected event expression after 'EVENT' in WAITFOR", "EVENT"},
	} {
		t.Run(tc.wait, func(t *testing.T) {
			query := "RETURN WAITFOR EVENT (" + tc.wait + ") @s"
			ds := diagnosticsForEdit(t, c, query)
			if len(ds) != 1 || ds[0].Message != tc.message {
				t.Fatalf("expected inner operand error, got %v", ds)
			}

			offset := strings.LastIndex(query, tc.anchor)
			if len(ds[0].Spans) != 1 || ds[0].Spans[0].Span != (source.Span{Start: offset, End: offset + len(tc.anchor)}) {
				t.Fatalf("inner operand spans = %+v", ds[0].Spans)
			}
		})
	}
}

func TestSyntaxErrorsWaitforOperandOwnership(t *testing.T) {
	c := mustNewCompiler(t)

	const exact = "RETURN WAITFOR VALUE [1] WHEN LENGTH(.) > TIMEOUT 20ms"
	const fixed = "RETURN WAITFOR VALUE [1] WHEN LENGTH(.) > 0 TIMEOUT 20ms"
	shortTail := " EVERY 1ms" + strings.Repeat("+1ms", 24)
	longTail := shortTail + "+1ms"
	for _, tc := range []struct {
		name, query, repair, anchor, message string
		label                                string
		highlight                            bool
	}{
		{"qualification", exact, "RETURN WAITFOR VALUE [1] WHEN LENGTH(.) > 0 TIMEOUT 20ms",
			">", "Expected right-hand expression after '>'", "missing expression", false},
		{"enclosing call", "RETURN LENGTH(" + strings.TrimPrefix(exact, "RETURN ") + ")", "RETURN LENGTH(" + strings.TrimPrefix(fixed, "RETURN ") + ")",
			">", "Expected right-hand expression after '>'", "missing expression", false},
		{"25-term tail", exact + shortTail, fixed + shortTail,
			">", "Expected right-hand expression after '>'", "missing expression", false},
		{"26-term tail", exact + longTail, fixed + longTail,
			">", "Expected right-hand expression after '>'", "missing expression", false},
		{"contextual operand before long tail", "LET EVERY = 1ms\n" + exact + " + EVERY" + longTail,
			"LET EVERY = 1ms\n" + fixed + " + EVERY" + longTail,
			">", "Expected right-hand expression after '>'", "missing expression", false},
		{"object comma", "RETURN {x: WAITFOR VALUE true TIMEOUT, y: 42}", "RETURN {x: WAITFOR VALUE true TIMEOUT 1ms, y: 42}",
			"TIMEOUT", "Expected value after 'TIMEOUT' in WAITFOR clause", "missing value", true},
		{"array comma", "RETURN [WAITFOR VALUE true TIMEOUT, 42]", "RETURN [WAITFOR VALUE true TIMEOUT 1ms, 42]",
			"TIMEOUT", "Expected value after 'TIMEOUT' in WAITFOR clause", "missing value", true},
		{"argument comma", "RETURN CONCAT(WAITFOR VALUE true TIMEOUT, 1)", "RETURN CONCAT(WAITFOR VALUE true TIMEOUT 1ms, 1)",
			"TIMEOUT", "Expected value after 'TIMEOUT' in WAITFOR clause", "missing value", true},
		{"initial EVERY before cap", "RETURN WAITFOR VALUE true EVERY , 20ms", "RETURN WAITFOR VALUE true EVERY 1ms, 20ms",
			"EVERY", "Expected value after 'EVERY' in WAITFOR clause", "missing value", true},
		{"statement-named member", "RETURN WAITFOR VALUE [1] WHEN .RETURN > 0 TIMEOUT", "RETURN WAITFOR VALUE [1] WHEN .RETURN > 0 TIMEOUT 1ms",
			"TIMEOUT", "Expected value after 'TIMEOUT' in WAITFOR clause", "missing value", true},
		{"inline trigger declaration", "RETURN WAITFOR EVENT 'ready' IN @s WHEN true AND TRIGGER LET x = 1",
			"RETURN WAITFOR EVENT 'ready' IN @s WHEN true AND true TRIGGER LET x = 1",
			"AND", "Expected right-hand expression after 'AND'", "missing expression", false},
		{"grouped call", "RETURN WAITFOR EXISTS [1] WHEN (ABS(1)) > TIMEOUT 20ms", "RETURN WAITFOR EXISTS [1] WHEN (ABS(1)) > 0 TIMEOUT 20ms",
			">", "Expected right-hand expression after '>'", "missing expression", false},
		{"keyword in member path", "RETURN WAITFOR VALUE [1] WHEN .WAITFOR > TIMEOUT 20ms", "RETURN WAITFOR VALUE [1] WHEN .WAITFOR > 0 TIMEOUT 20ms",
			">", "Expected right-hand expression after '>'", "missing expression", false},
		{"arithmetic before EVERY", "RETURN WAITFOR VALUE [1] WHEN LENGTH(.) + EVERY 20ms", "RETURN WAITFOR VALUE [1] WHEN LENGTH(.) + 1 EVERY 20ms",
			"+", "Expected right-hand expression after '+'", "missing expression", false},
		{"logical AND", "RETURN WAITFOR VALUE true AND TIMEOUT 20ms", "RETURN WAITFOR VALUE true AND true TIMEOUT 20ms",
			"AND", "Expected right-hand expression after 'AND'", "missing expression", false},
		{"logical OR", "RETURN WAITFOR VALUE true OR EVERY 20ms", "RETURN WAITFOR VALUE true OR false EVERY 20ms",
			"OR", "Expected right-hand expression after 'OR'", "missing expression", false},
		{"another WHEN", "RETURN WAITFOR VALUE [1] WHEN 1 > WHEN true TIMEOUT 20ms", "RETURN WAITFOR VALUE [1] WHEN 1 > 0 WHEN true TIMEOUT 20ms",
			">", "Expected right-hand expression after '>'", "missing expression", false},
		{"empty WHEN", "RETURN WAITFOR VALUE [1] WHEN TIMEOUT 20ms", "RETURN WAITFOR VALUE [1] WHEN true TIMEOUT 20ms",
			"WHEN", "Expected expression after 'WHEN' in WAITFOR predicate", "missing expression", false},
		{"event filter", "RETURN WAITFOR EVENT 'ready' IN @source WHEN LENGTH(.) > TIMEOUT 20ms", "RETURN WAITFOR EVENT 'ready' IN @source WHEN LENGTH(.) > 0 TIMEOUT 20ms",
			">", "Expected right-hand expression after '>'", "missing expression", false},
		{"event trigger", "RETURN WAITFOR EVENT 'ready' IN @source WHEN true AND TRIGGER @source <- 'go' TIMEOUT 20ms",
			"RETURN WAITFOR EVENT 'ready' IN @source WHEN true AND true TRIGGER @source <- 'go' TIMEOUT 20ms",
			"AND", "Expected right-hand expression after 'AND'", "missing expression", false},
		{"incomplete TIMEOUT expression", "RETURN WAITFOR VALUE true TIMEOUT 2 + EVERY 20ms", "RETURN WAITFOR VALUE true TIMEOUT 2 + 1 EVERY 20ms",
			"+", "Expected right-hand expression after '+'", "missing expression", false},
		{"incomplete EVERY expression", "RETURN WAITFOR VALUE true EVERY 1ms + BACKOFF LINEAR JITTER 0.2",
			"RETURN WAITFOR VALUE true EVERY 1ms + 1ms BACKOFF LINEAR JITTER 0.2",
			"+", "Expected right-hand expression after '+'", "missing expression", false},
		{"empty EVERY cap", "RETURN WAITFOR VALUE true EVERY 1ms, BACKOFF LINEAR", "RETURN WAITFOR VALUE true EVERY 1ms, 5ms BACKOFF LINEAR",
			",", "Expected expression after ','", "missing value", false},
		{"nested wait", "RETURN WAITFOR VALUE (WAITFOR EXISTS [1] WHEN LENGTH(.) > TIMEOUT 20ms) EVERY 20ms",
			"RETURN WAITFOR VALUE (WAITFOR EXISTS [1] WHEN LENGTH(.) > 0 TIMEOUT 20ms) EVERY 20ms",
			">", "Expected right-hand expression after '>'", "missing expression", false},
		{"case and trivia", "// é😀\r\nReTuRn wAiTfOr vAlUe [1] WhEn LENGTH(.) > /* EVERY */\r\n\ttImEoUt 20ms",
			"// é😀\r\nReTuRn wAiTfOr vAlUe [1] WhEn LENGTH(.) > 0 /* EVERY */\r\n\ttImEoUt 20ms",
			">", "Expected right-hand expression after '>'", "missing expression", false},
		{"missing TIMEOUT", "RETURN WAITFOR VALUE [1] WHEN LENGTH(.) > 0 TIMEOUT", "RETURN WAITFOR VALUE [1] WHEN LENGTH(.) > 0 TIMEOUT 20ms",
			"TIMEOUT", "Expected value after 'TIMEOUT' in WAITFOR clause", "missing value", true},
		{"missing TIMEOUT before EVERY", "RETURN WAITFOR VALUE true TIMEOUT EVERY 20ms", "RETURN WAITFOR VALUE true TIMEOUT 30ms EVERY 20ms",
			"TIMEOUT", "Expected value after 'TIMEOUT' in WAITFOR clause", "missing value", true},
		{"missing EVERY", "RETURN WAITFOR VALUE true TIMEOUT 20ms EVERY", "RETURN WAITFOR VALUE true TIMEOUT 20ms EVERY 5ms",
			"EVERY", "Expected value after 'EVERY' in WAITFOR clause", "missing value", true},
		{"missing BACKOFF", "RETURN WAITFOR VALUE true EVERY 2ms BACKOFF JITTER 0.2", "RETURN WAITFOR VALUE true EVERY 2ms BACKOFF LINEAR JITTER 0.2",
			"BACKOFF", "Expected value after 'BACKOFF' in WAITFOR clause", "missing value", true},
		{"missing JITTER", "RETURN WAITFOR VALUE true EVERY 2ms BACKOFF LINEAR JITTER", "RETURN WAITFOR VALUE true EVERY 2ms BACKOFF LINEAR JITTER 0.2",
			"JITTER", "Expected value after 'JITTER' in WAITFOR clause", "missing value", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			start := strings.LastIndex(tc.query, tc.anchor)
			end := start + len(tc.anchor)
			if !tc.highlight {
				start = end
			}

			want := pkgdiagnostics.NewMainErrorSpan(source.Span{Start: start, End: end}, tc.label)
			assertWaitForDiagnostic(t, diagnosticsForEdit(t, c, tc.query), tc.message, want)
			if ds := diagnosticsForEdit(t, c, tc.repair); len(ds) != 0 {
				t.Fatalf("independent repair failed: %v", ds)
			}
		})
	}

	for _, query := range []string{
		"LET TIMEOUT = 0\nRETURN WAITFOR VALUE [1] WHEN LENGTH(.) > TIMEOUT TIMEOUT 20ms",
		"LET EVERY = 20ms\nRETURN WAITFOR VALUE true TIMEOUT EVERY",
		"FUNC TIMEOUT(x) => x\nRETURN WAITFOR VALUE [1] WHEN LENGTH(.) > TIMEOUT(0)",
		"RETURN WAITFOR EVENT 'ready' IN @source WHEN true AND TRIGGER (NOOP()) TIMEOUT 20ms",
	} {
		if ds := diagnosticsForEdit(t, c, query); len(ds) != 0 {
			t.Fatalf("contextual keyword in %q: %v", query, ds)
		}
	}

	t.Run("contextual duration with an invalid suffix", func(t *testing.T) {
		const query = "LET TIMEOUT = 1ms\nRETURN WAITFOR VALUE true EVERY TIMEOUT"
		ds := diagnosticsForEdit(t, c, query+" = 2")
		if len(ds) == 0 {
			t.Fatal("accepted an invalid suffix")
		}
		for _, d := range ds {
			if d.Kind != parserd.SyntaxError || strings.Contains(d.Message, "Expected value after") {
				t.Fatalf("diagnosed a missing clause value: %v", ds)
			}
		}
		if ds := diagnosticsForEdit(t, c, query); len(ds) != 0 {
			t.Fatalf("valid contextual duration: %v", ds)
		}
	})

	t.Run("independently malformed call", func(t *testing.T) {
		for _, query := range []string{
			"RETURN 1(" + strings.TrimPrefix(exact, "RETURN ") + ")",
			"RETURN CONCAT(" + strings.TrimPrefix(exact, "RETURN ") + ", , 2)",
		} {
			ds := diagnosticsForEdit(t, c, query)
			if len(ds) == 0 || ds[0].Message == "Expected right-hand expression after '>'" {
				t.Fatalf("inner wait claimed an independently malformed call: %v", ds)
			}
			if ds := diagnosticsForEdit(t, c, strings.Replace(query, "> TIMEOUT", "> 0 TIMEOUT", 1)); len(ds) == 0 {
				t.Fatal("repairing the inner wait also cleared the independent error")
			}
		}
	})

	t.Run("declaration following contextual duration", func(t *testing.T) {
		const prefix = "LET TRIGGER = 1ms\nLET w = WAITFOR VALUE true TIMEOUT TRIGGER\nLET bad ="
		ds := diagnosticsForEdit(t, c, prefix+"\nRETURN w")
		span := pkgdiagnostics.NewMainErrorSpan(source.Span{Start: len(prefix), End: len(prefix)}, "missing value")
		assertWaitForDiagnostic(t, ds, "Expected expression after '=' for variable 'bad'", span)
		if ds := diagnosticsForEdit(t, c, prefix+" 1\nRETURN w"); len(ds) != 0 {
			t.Fatalf("repairing the following declaration: %v", ds)
		}
	})

	t.Run("independent error before WAITFOR", func(t *testing.T) {
		const prefix = "LET x =\n"
		ds := diagnosticsForEdit(t, c, prefix+exact)
		if len(ds) != 2 || ds[0].Message != "Expected expression after '=' for variable 'x'" ||
			ds[1].Message != "Expected right-hand expression after '>'" {
			t.Fatalf("expected two independent errors, got %v", ds)
		}

		if repaired := diagnosticsForEdit(t, c, "LET x = 0\n"+exact); len(repaired) != 1 || repaired[0].Message != ds[1].Message {
			t.Fatalf("repairing the declaration: %v", repaired)
		}

		if repaired := diagnosticsForEdit(t, c, prefix+"RETURN WAITFOR VALUE [1] WHEN LENGTH(.) > 0 TIMEOUT 20ms"); len(repaired) != 1 || repaired[0].Message != ds[0].Message {
			t.Fatalf("repairing the wait: %v", repaired)
		}
	})
}

func TestSyntaxErrorsWaitforNestedClauseOwnership(t *testing.T) {
	c := mustNewCompiler(t)

	for _, group := range []struct{ open, close string }{
		{"(", ")"},
		{"[", "]"},
		{"{x: ", "}"},
		{"`x${", "}`"},
	} {
		const innerWait = "WAITFOR VALUE true EVERY 1s"
		prefix := "// é😀\nRETURN WAITFOR EVENT 'outer' IN " + group.open + innerWait + group.close
		for _, tc := range []struct {
			tail, message, keyword, label, repairedTail string
		}{
			{" EVERY 2s", "EVERY is not valid for WAITFOR EVENT", "EVERY", "unsupported clause", ""},
			{" TIMEOUT", "Expected value after 'TIMEOUT' in WAITFOR clause", "TIMEOUT", "missing value", " TIMEOUT 1s"},
		} {
			t.Run(group.open+"/"+tc.keyword, func(t *testing.T) {
				query := prefix + tc.tail
				start := strings.LastIndex(query, tc.keyword)
				want := pkgdiagnostics.NewMainErrorSpan(source.Span{Start: start, End: start + len(tc.keyword)}, tc.label)
				assertWaitForDiagnostic(t, diagnosticsForEdit(t, c, query), tc.message, want)

				if ds := diagnosticsForEdit(t, c, prefix+tc.repairedTail); len(ds) != 0 {
					t.Fatalf("repaired wait: %v", ds)
				}
			})
		}
	}
}

func TestSyntaxErrorsWaitforInnerSourceEndsAtCloser(t *testing.T) {
	c := mustNewCompiler(t)

	for _, group := range []struct{ open, close string }{
		{"(", ")"},
		{"[", "]"},
		{"{x: ", "}"},
		{"`x${", "}`"},
	} {
		t.Run(group.open, func(t *testing.T) {
			prefix := "// é😀\nRETURN WAITFOR EVENT " + group.open + "WAITFOR EVENT 'inner' IN"
			suffix := group.close + " IN @outer"
			start := len(prefix) - len("IN")
			want := pkgdiagnostics.NewMainErrorSpan(source.Span{Start: start, End: len(prefix)}, "missing source expression")
			assertWaitForDiagnostic(t, diagnosticsForEdit(t, c, prefix+suffix), "Expected source expression after 'IN' in WAITFOR EVENT", want)

			if ds := diagnosticsForEdit(t, c, prefix+" @inner"+suffix); len(ds) != 0 {
				t.Fatalf("repaired inner source: %v", ds)
			}
		})
	}
}

func TestSyntaxErrorsWaitforNestedOperandKeepsOuterClauseLookahead(t *testing.T) {
	c := mustNewCompiler(t)
	operand := "[" + strings.Repeat("true, ", 12) + "WAITFOR VALUE true EVERY 1s]"
	repaired := "RETURN WAITFOR EVENT 'outer' IN " + operand
	query := repaired + " EVERY 2s"
	start := strings.LastIndex(query, "EVERY")
	want := pkgdiagnostics.NewMainErrorSpan(source.Span{Start: start, End: start + len("EVERY")}, "unsupported clause")
	assertWaitForDiagnostic(t, diagnosticsForEdit(t, c, query), "EVERY is not valid for WAITFOR EVENT", want)

	if ds := diagnosticsForEdit(t, c, repaired); len(ds) != 0 {
		t.Fatalf("repaired wait: %v", ds)
	}
}

func assertWaitForDiagnostic(t *testing.T, ds []*pkgdiagnostics.Diagnostic, message string, span pkgdiagnostics.ErrorSpan) {
	t.Helper()

	if len(ds) != 1 {
		t.Fatalf("expected one diagnostic, got %v", ds)
	}

	diagnostic := ds[0]
	if diagnostic.Kind != parserd.SyntaxError || diagnostic.Message != message ||
		len(diagnostic.Spans) != 1 || diagnostic.Spans[0] != span {
		t.Fatalf("got %+v, want %q at %+v", *diagnostic, message, span)
	}
}
