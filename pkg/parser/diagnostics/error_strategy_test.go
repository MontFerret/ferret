package diagnostics

import (
	"fmt"
	"strings"
	"testing"

	"github.com/antlr4-go/antlr/v4"

	"github.com/MontFerret/ferret/v2/pkg/parser/fql"
	"github.com/MontFerret/ferret/v2/pkg/source"
)

type (
	// intervalProbe counts indexed token reads separately from requests for interval text.
	intervalProbe struct {
		antlr.TokenStream
		requests   int
		tokenReads int
	}

	reportRecorder struct {
		*antlr.DefaultErrorListener
		reports []string
		errors  []antlr.RecognitionException
	}
)

func (p *intervalProbe) Get(index int) antlr.Token {
	p.tokenReads++

	return p.TokenStream.Get(index)
}

func (p *intervalProbe) GetTextFromInterval(i antlr.Interval) string {
	p.requests++

	return p.TokenStream.GetTextFromInterval(i)
}

func (p *intervalProbe) GetTextFromTokens(start, end antlr.Token) string {
	p.requests++

	return p.TokenStream.GetTextFromTokens(start, end)
}

func (p *intervalProbe) GetTextFromRuleContext(ctx antlr.RuleContext) string {
	p.requests++

	return p.TokenStream.GetTextFromRuleContext(ctx)
}

func (p *intervalProbe) GetAllText() string {
	p.requests++

	return p.TokenStream.GetAllText()
}

func (r *reportRecorder) SyntaxError(_ antlr.Recognizer, _ any, _, _ int, msg string, e antlr.RecognitionException) {
	r.reports = append(r.reports, msg)
	r.errors = append(r.errors, e)
}

func reportFailedPrediction(strategy antlr.ErrorStrategy, input string) (*intervalProbe, *readProbe, *reportRecorder) {
	tokens, chars := lexedTokens(input)
	stream := &intervalProbe{TokenStream: tokens}
	recorder := &reportRecorder{DefaultErrorListener: antlr.NewDefaultErrorListener()}
	p := fql.NewFqlParser(stream)
	p.RemoveErrorListeners()
	p.AddErrorListener(recorder)
	p.SetErrorHandler(strategy)
	p.Program()

	return stream, chars, recorder
}

// ANTLR's default report requests the text of every token in the failed
// prediction before any listener runs. The installed strategy reads a bounded
// excerpt from the source instead.
func TestErrorStrategyNeverRequestsPredictionInterval(t *testing.T) {
	entries := strings.Repeat("K: 1, ", 1<<12)
	input := "RETURN {" + entries + "B: 2 3}"

	stream, chars, recorder := reportFailedPrediction(NewErrorStrategy(), input)
	if len(recorder.reports) != 1 {
		t.Fatalf("reports: %d", len(recorder.reports))
	}

	if _, ok := recorder.errors[0].(*antlr.NoViableAltException); !ok {
		t.Fatalf("expected a failed prediction, got %T", recorder.errors[0])
	}

	want := "no viable alternative at input '{" + entries[:predictionExcerptHead-1] + elision + entries[len(entries)-predictionExcerptTail+6:] + "B: 2 3'"
	if stream.requests != 0 || chars.longest > predictionExcerptTail || recorder.reports[0] != want {
		t.Fatalf("interval requests %d, longest read %d, report %q", stream.requests, chars.longest, recorder.reports[0])
	}

	stream, _, recorder = reportFailedPrediction(antlr.NewDefaultErrorStrategy(), input)
	if stream.requests == 0 || len(recorder.reports) != 1 || len(recorder.reports[0]) < len(entries) {
		t.Fatalf("default strategy no longer quotes the prediction interval: %d requests", stream.requests)
	}
}

func ambiguityListener(input string) (*fql.FqlParser, *intervalProbe, *readProbe, *ErrorHandler, *ErrorListener) {
	tokens, chars := lexedTokens(input)
	stream := &intervalProbe{TokenStream: tokens}
	p := fql.NewFqlParser(stream)
	src := source.NewAnonymous(input)
	handler := NewErrorHandler(src, 10)
	listener := NewErrorListener(src, handler, nil).(*ErrorListener)
	p.RemoveErrorListeners()
	p.AddErrorListener(listener)

	return p, stream, chars, handler, listener
}

func TestTernaryAmbiguityTokenReads(t *testing.T) {
	reads := func(n int) int {
		t.Helper()

		var input strings.Builder
		for i := range n {
			fmt.Fprintf(&input, "LET v%d = TRUE ? 1 : FALSE ? 2 : 3\n", i)
		}

		input.WriteString("RETURN v0")

		p, stream, _, handler, _ := ambiguityListener(input.String())
		p.Program()
		if handler.HasErrors() {
			t.Fatalf("%d declarations: %v", n, handler.Unwrap())
		}

		return stream.tokenReads
	}

	// Doubling independent statements should roughly double the work.
	// Allow headroom for linear growth while catching a scan of every prior statement.
	small, large := reads(32), reads(64)
	if large > 3*small {
		t.Fatalf("32 declarations used %d token reads, 64 used %d, want at most %d", small, large, 3*small)
	}
}

// A parenthesized subquery is one expression, so it does not bound the scan by
// statement. Plain declarations before the chains make a rescan from the
// subquery start visible as quadratic growth.
func TestTernaryAmbiguityTokenReadsInSubquery(t *testing.T) {
	reads := func(n int) int {
		t.Helper()

		var input strings.Builder
		input.WriteString("LET r = (FOR i IN 1..1\n")
		for i := range n {
			fmt.Fprintf(&input, "LET p%d = %d\n", i, i)
		}

		for i := range n {
			fmt.Fprintf(&input, "LET v%d = TRUE ? 1 : FALSE ? 2 : 3\n", i)
		}

		input.WriteString("RETURN v0)\nRETURN r")

		p, stream, _, handler, _ := ambiguityListener(input.String())
		p.Program()
		if handler.HasErrors() {
			t.Fatalf("%d declarations: %v", n, handler.Unwrap())
		}

		return stream.tokenReads
	}

	small, large := reads(32), reads(64)
	if large > 3*small {
		t.Fatalf("32 declarations used %d token reads, 64 used %d, want at most %d", small, large, 3*small)
	}
}

// ANTLR's DiagnosticErrorListener quotes every token in an ambiguous interval.
// The listener reports an ambiguity that passes its filters without requesting
// that text, and keeps the filters themselves.
func TestReportAmbiguityDoesNotRequestInterval(t *testing.T) {
	input := "RETURN " + strings.Repeat("a ?? ", 1<<12) + "b"
	for _, tc := range []struct {
		context func(antlr.Parser) antlr.ParserRuleContext
		name    string
		reports int
		exact   bool
	}{
		{func(antlr.Parser) antlr.ParserRuleContext { return nil }, "outside a rule", 1, true},
		{func(p antlr.Parser) antlr.ParserRuleContext { return fql.NewExpressionAtomContext(p, nil, -1) }, "expression atom", 0, true},
		{func(p antlr.Parser) antlr.ParserRuleContext { return fql.NewExpressionContext(p, nil, -1) }, "inexact coalescing", 0, false},
		{func(p antlr.Parser) antlr.ParserRuleContext { return fql.NewExpressionContext(p, nil, -1) }, "exact coalescing", 1, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p, stream, chars, handler, listener := ambiguityListener(input)
			if ctx := tc.context(p); ctx != nil {
				p.SetParserRuleContext(ctx)
			}

			dfa := antlr.NewDFA(p.GetATN().DecisionToState[0], 0)
			listener.ReportAmbiguity(p, dfa, 0, stream.Size()-1, tc.exact, antlr.NewBitSet(), nil)
			if stream.requests != 0 || chars.longest > tokenDisplayRunes || handler.Errors().Size() != tc.reports {
				t.Fatalf("interval requests %d, longest read %d, diagnostics %d", stream.requests, chars.longest, handler.Errors().Size())
			}

			if tc.reports > 0 {
				if d := handler.Errors().First(); strings.Contains(d.Message, "reportAmbiguity") || len(d.Message) > 2*predictionExcerptTail {
					t.Fatalf("published %q", d.Message)
				}
			}
		})
	}

	p, stream, _, _, _ := ambiguityListener(input)
	antlr.NewDiagnosticErrorListener(false).ReportAmbiguity(p, antlr.NewDFA(p.GetATN().DecisionToState[0], 0), 0, stream.Size()-1, true, antlr.NewBitSet(), nil)
	if stream.requests == 0 {
		t.Fatal("ANTLR's ambiguity report no longer requests the interval text")
	}
}
