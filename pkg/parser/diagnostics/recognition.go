package diagnostics

import "github.com/antlr4-go/antlr/v4"

// recognition carries the parser state at the callback, separate from the
// potentially speculative token history and the text of the report.
type (
	recognition struct {
		parser   antlr.Parser
		offender antlr.Token
		report   string
		family   recognitionFamily
	}

	recognitionFamily uint8
)

const (
	predictionFailure recognitionFamily = 1 << iota
	inputMismatch
	missingTokenReport
	extraTokenReport
	predicateFailure
)

func newRecognition(p antlr.Parser, e antlr.RecognitionException, offending antlr.Token, report string) recognition {
	r := recognition{parser: p, offender: offending}
	switch e.(type) {
	case *antlr.NoViableAltException:
		r.family = predictionFailure
	case *antlr.InputMisMatchException:
		r.family = inputMismatch
	case *antlr.FailedPredicateException:
		r.family = predicateFailure
	case nil:
		switch {
		case isMissing(report):
			r.family = missingTokenReport
		case isExtraneous(report):
			r.family = extraTokenReport
		case p == nil && isNoAlternative(report):
			r.family = predictionFailure
		case p == nil && isMismatched(report):
			r.family = inputMismatch
		}
	}
	if p == nil {
		// The source-only API can carry the exact missing-token prefix.
		r.report = report
	}

	return r
}

func (r recognition) is(families recognitionFamily) bool {
	return r.family&families != 0
}

func (r recognition) hasExpectedTokens() bool {
	// Prediction rewinds to the start of the alternative. Its expected set
	// describes that decision rather than the repair at the offending token.
	return r.is(inputMismatch|missingTokenReport|extraTokenReport) && r.parser != nil &&
		r.parser.GetState() >= 0 && sameToken(r.parser.GetCurrentToken(), r.offender)
}

func (r recognition) expects(kind int) bool {
	return r.hasExpectedTokens() && expectsToken(r.parser, kind)
}

func (r recognition) failedPredicateIn(rules ...int) bool {
	if !r.is(predicateFailure) || r.parser == nil {
		return false
	}

	rule := r.parser.GetParserRuleContext().GetRuleIndex()
	for _, owner := range rules {
		if rule == owner {
			return true
		}
	}

	return false
}

func (r recognition) missingToken(kind int, spelling string) bool {
	if r.parser == nil {
		return isMissingToken(r.report, spelling)
	}

	return r.is(missingTokenReport) && r.expects(kind)
}

func (r recognition) neighbor(token antlr.Token, step int) antlr.Token {
	if r.parser == nil || token == nil || token.GetTokenIndex() < 0 {
		return nil
	}

	stream := r.parser.GetTokenStream()
	for i := token.GetTokenIndex() + step; i >= 0 && i < stream.Size(); i += step {
		next := stream.Get(i)
		if next.GetChannel() == antlr.TokenDefaultChannel {
			return next
		}
	}

	return nil
}

func tokenKind(token antlr.Token) int {
	if token == nil {
		return antlr.TokenInvalidType
	}

	return token.GetTokenType()
}
