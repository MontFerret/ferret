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
	return analyzeSyntaxError(src, err, offending, nil, nil).matched
}

func analyzeSyntaxError(src source.Source, err *diagnostics.Diagnostic, offending *TokenNode, p antlr.Parser, tokens *antlr.CommonTokenStream) syntaxMatch {
	var result syntaxMatch
	matchers := []SyntaxErrorMatcher{
		matchErrorPolicyErrors,
		func(src source.Source, err *diagnostics.Diagnostic, offending *TokenNode) bool {
			return matchQueryErrors(src, err, offending, p, tokens)
		},
		func(src source.Source, err *diagnostics.Diagnostic, offending *TokenNode) bool {
			result = matchWaitForErrors(src, err, offending, tokens)

			return result.matched
		},
		matchWhileLoopErrors,
		matchDispatchErrors,
		matchSpreadEntryErrors,
		matchArrayLiteralSeparatorErrors,
		matchMixedFunctionBodySyntax,
		func(src source.Source, err *diagnostics.Diagnostic, offending *TokenNode) bool {
			result = matchLiteralErrors(src, err, offending, p)

			return result.matched
		},
		matchMissingAssignmentValue,
		matchDeleteStatementErrors,
		matchForLoopErrors,
		matchMatchArmSeparatorErrors,
		matchMissingReturnDistinctValue,
		matchCommonErrors,
		matchMissingReturnValue,
	}

	for _, matcher := range matchers {
		if matcher(src, err, offending) {
			result.matched = true

			return result
		}
	}

	return syntaxMatch{}
}
