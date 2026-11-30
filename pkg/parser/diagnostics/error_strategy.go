package diagnostics

import (
	"github.com/antlr4-go/antlr/v4"
)

type (
	// errorStrategy recognizes and recovers exactly like ANTLR's default strategy
	// and bounds the input quoted for a failed prediction.
	//
	// The default strategy reports a failed prediction by concatenating the text
	// of every token from the start of the attempted alternative through the
	// offender, which costs time and memory quadratic in the length of the
	// malformed expression. Its ReportError dispatches to that report directly
	// and alone enters error recovery mode, so the strategy keeps ReportError and
	// only changes the recognizer the report reads its input through.
	errorStrategy struct {
		*antlr.DefaultErrorStrategy
	}

	// predictionReport is the recognizer a failed prediction is reported through.
	predictionReport struct {
		antlr.Parser
	}
)

// NewErrorStrategy returns the error strategy for an FQL parser. It reports the
// same recognition errors and performs the same recovery as ANTLR's default
// strategy. A failed prediction quotes a bounded excerpt of the input. Each
// parser needs its own strategy.
func NewErrorStrategy() antlr.ErrorStrategy {
	return &errorStrategy{DefaultErrorStrategy: antlr.NewDefaultErrorStrategy()}
}

func (s *errorStrategy) ReportError(recognizer antlr.Parser, e antlr.RecognitionException) {
	if _, ok := e.(*antlr.NoViableAltException); ok {
		recognizer = predictionReport{Parser: recognizer}
	}

	s.DefaultErrorStrategy.ReportError(recognizer, e)
}

// GetTokenStream withholds the token stream from ANTLR's excerpt construction,
// which then quotes a placeholder.
func (predictionReport) GetTokenStream() antlr.TokenStream {
	return nil
}

// NotifyErrorListeners replaces the placeholder with a bounded excerpt.
// Prediction rewinds the stream before reporting, so the current token starts
// the failed alternative.
func (r predictionReport) NotifyErrorListeners(_ string, offending antlr.Token, e antlr.RecognitionException) {
	excerpt := predictionExcerpt(r.Parser.GetTokenStream(), r.GetCurrentToken(), offending)
	r.Parser.NotifyErrorListeners("no viable alternative at input "+quoteReport(excerpt), offending, e)
}
