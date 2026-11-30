package diagnostics

import (
	"strings"
	"testing"

	"github.com/antlr4-go/antlr/v4"

	"github.com/MontFerret/ferret/v2/pkg/parser/fql"
)

type (
	// intervalProbe counts requests for the text of a token interval.
	intervalProbe struct {
		antlr.TokenStream
		requests int
	}

	reportRecorder struct {
		*antlr.DefaultErrorListener
		reports []string
		errors  []antlr.RecognitionException
	}
)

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
