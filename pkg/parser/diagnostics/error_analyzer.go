package diagnostics

import (
	"github.com/antlr4-go/antlr/v4"

	"github.com/MontFerret/ferret/v2/pkg/diagnostics"
	"github.com/MontFerret/ferret/v2/pkg/source"
)

type (
	SyntaxErrorMatcher func(src source.Source, err *diagnostics.Diagnostic, offending *TokenNode) bool

	syntaxMatch struct {
		verified antlr.Interval
		repair   syntaxRepair
		matched  bool
	}
)

func AnalyzeSyntaxError(src source.Source, err *diagnostics.Diagnostic, offending *TokenNode) bool {
	if err == nil {
		return false
	}

	return analyzeSyntaxError(src, err, offending, newRecognition(nil, nil, offending.Token(), err.Message), nil).matched
}

func analyzeSyntaxError(src source.Source, err *diagnostics.Diagnostic, offending *TokenNode, event recognition, analysis *syntaxAnalysis) syntaxMatch {
	var stream *antlr.CommonTokenStream
	var inspected []antlr.Token
	tokens := func() []antlr.Token {
		if analysis != nil {
			return analysis.defaultTokens()
		}

		if inspected == nil {
			inspected = lexDefaultTokens(src.Content())
		}

		return inspected
	}

	if analysis != nil {
		stream = analysis.tokens
	}

	if matchErrorPolicyErrors(src, err, offending, event) ||
		matchQueryErrors(src, err, offending, event, analysis) {
		return syntaxMatch{matched: true}
	}

	if result := matchWaitForErrors(src, err, offending, stream, event, tokens); result.matched {
		return result
	}

	if matchWhileLoopErrors(src, err, offending, event, tokens) ||
		matchDispatchErrors(src, err, offending, event) ||
		matchSpreadEntryErrors(src, err, offending, event, tokens) ||
		matchArrayLiteralSeparatorErrors(src, err, offending, event, tokens) ||
		matchMixedFunctionBodySyntax(src, err, offending, event) {
		return syntaxMatch{matched: true}
	}

	if result := matchLiteralErrors(src, err, offending, event, tokens); result.matched {
		return result
	}

	return syntaxMatch{matched: matchMissingAssignmentValue(src, err, offending, event, tokens) ||
		matchDeleteStatementErrors(src, err, offending, event) ||
		matchForLoopErrors(src, err, offending, event, tokens) ||
		matchMatchArmSeparatorErrors(src, err, offending, event, tokens) ||
		matchMissingReturnDistinctValue(src, err, offending) ||
		matchCommonErrors(src, err, offending, event) ||
		matchMissingReturnValue(src, err, offending)}
}
