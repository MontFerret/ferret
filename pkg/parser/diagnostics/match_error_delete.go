package diagnostics

import (
	"github.com/MontFerret/ferret/v2/pkg/diagnostics"
	"github.com/MontFerret/ferret/v2/pkg/source"
)

const deleteTargetMessage = "DELETE requires a property or computed-key target"

func matchDeleteStatementErrors(src source.Source, err *diagnostics.Diagnostic, offending *TokenNode, event recognition) bool {
	if offending == nil || isEOF(offending) {
		return false
	}

	if !event.is(predictionFailure | inputMismatch | extraTokenReport | missingTokenReport) {
		return false
	}

	deleteToken := findPrevToken(offending, "DELETE", 16)
	if deleteToken == nil {
		return false
	}

	span := spanFromTokenSafe(offending.Token(), src)
	if event.is(missingTokenReport) || (is(offending, "DELETE") && isEOF(offending.Next())) {
		span = insertionSpanAfterToken(deleteToken.Token(), src)
	}

	err.Message = deleteTargetMessage
	err.Hint = `Use DELETE obj.foo or DELETE obj["foo"] to remove a property.`
	err.Spans = []diagnostics.ErrorSpan{
		diagnostics.NewMainErrorSpan(span, "invalid delete target"),
	}

	return true
}
