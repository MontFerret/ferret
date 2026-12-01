package diagnostics

import (
	"github.com/antlr4-go/antlr/v4"

	"github.com/MontFerret/ferret/v2/pkg/diagnostics"
	"github.com/MontFerret/ferret/v2/pkg/source"
)

type SyntaxErrorMatcher func(src source.Source, err *diagnostics.Diagnostic, offending *TokenNode) bool

func AnalyzeSyntaxError(src source.Source, err *diagnostics.Diagnostic, offending *TokenNode) bool {
	return analyzeSyntaxError(src, err, offending, nil, nil)
}

func analyzeSyntaxError(src source.Source, err *diagnostics.Diagnostic, offending *TokenNode, p antlr.Parser, analysis *syntaxAnalysis) bool {
	var tokens *antlr.CommonTokenStream
	if p != nil {
		tokens = bufferedTokenStream(p.GetTokenStream())
	}

	matchers := []SyntaxErrorMatcher{
		matchErrorPolicyErrors,
		func(src source.Source, err *diagnostics.Diagnostic, offending *TokenNode) bool {
			return matchQueryErrors(src, err, offending, p, tokens)
		},
		func(src source.Source, err *diagnostics.Diagnostic, offending *TokenNode) bool {
			return matchWaitForErrors(src, err, offending, tokens, analysis)
		},
		matchWhileLoopErrors,
		matchDispatchErrors,
		matchSpreadEntryErrors,
		matchArrayLiteralSeparatorErrors,
		matchMixedFunctionBodySyntax,
		func(src source.Source, err *diagnostics.Diagnostic, offending *TokenNode) bool {
			return matchLiteralErrors(src, err, offending, p)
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
			return true
		}
	}

	return false
}
