package diagnostics

import (
	"fmt"

	"github.com/MontFerret/ferret/v2/pkg/diagnostics"
	"github.com/MontFerret/ferret/v2/pkg/source"
)

func matchMissingReturnDistinctValue(src source.Source, err *diagnostics.Diagnostic, offending *TokenNode) bool {
	if offending == nil {
		return false
	}

	// DISTINCT is a contextual RETURN modifier. Parentheses explicitly select
	// the safe-reserved identifier interpretation instead.
	distinct := anyIs(offending, offending.Prev(), "DISTINCT")
	if distinct == nil || !is(distinct.Prev(), "RETURN") ||
		(!is(offending, "DISTINCT") && !is(offending, "<EOF>") && !is(offending, ")")) {
		return false
	}

	span := insertionSpanAfterToken(distinct.Token(), src)
	err.Message = "Expected expression after 'RETURN DISTINCT'"
	err.Hint = "RETURN DISTINCT treats DISTINCT as a modifier. To return an identifier named DISTINCT, wrap it in parentheses, e.g. RETURN (DISTINCT)."
	err.Spans = []diagnostics.ErrorSpan{
		diagnostics.NewMainErrorSpan(span, "missing return value"),
	}

	return true
}

func matchMissingReturnValue(src source.Source, err *diagnostics.Diagnostic, offending *TokenNode) bool {
	if matchRangeEnd(src, err, offending) {
		return true
	}

	if !is(offending, "RETURN") || (offending.Next() != nil && !isEOF(offending.Next()) && !is(offending.Next(), ")") && !is(offending.Next(), "}")) {
		return false
	}

	span := insertionSpanAfterToken(offending.Token(), src)
	if next := offending.Next(); is(next, ")") {
		span = spanFromTokenSafe(next.Token(), src)
	}

	err.Message = fmt.Sprintf("Expected expression after '%s'", offending)
	err.Hint = "Did you forget to provide a value to return?"
	err.Spans = []diagnostics.ErrorSpan{
		diagnostics.NewMainErrorSpan(span, "missing return value"),
	}

	return true
}
