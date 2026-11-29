package diagnostics

import (
	"github.com/antlr4-go/antlr/v4"

	"github.com/MontFerret/ferret/v2/pkg/diagnostics"
	"github.com/MontFerret/ferret/v2/pkg/source"
)

const (
	mixedFunctionBodyMessage = "Cannot combine arrow and block function body syntax"
	mixedFunctionBodyLabel   = "RETURN is only valid in a block function body"
	mixedFunctionBodyNote    = "Remove '=>' to use a block body, or remove RETURN and keep a single expression after '=>'."
	mixedFunctionBodyHint    = "Use either 'FUNC f(x) => expr' or 'FUNC f(x) { ... RETURN expr }'."
)

func matchMixedFunctionBodySyntax(src source.Source, err *diagnostics.Diagnostic, offending *TokenNode) bool {
	if src.Empty() || err == nil || offending == nil {
		return false
	}

	if !isNoAlternative(err.Message) && !isMissing(err.Message) && !isMismatched(err.Message) {
		return false
	}

	if !is(offending, "RETURN") {
		return false
	}

	openBrace := offending.Prev()
	if !is(openBrace, "{") || !is(openBrace.Prev(), "=>") {
		return false
	}

	if !isFunctionDeclarationArrow(openBrace.Prev()) {
		return false
	}

	err.Message = mixedFunctionBodyMessage
	err.Hint = mixedFunctionBodyHint
	err.Note = mixedFunctionBodyNote
	err.Spans = []diagnostics.ErrorSpan{
		diagnostics.NewMainErrorSpan(spanFromTokenSafe(offending.Token(), src), mixedFunctionBodyLabel),
	}

	return true
}

func isFunctionDeclarationArrow(arrow *TokenNode) bool {
	if !is(arrow, "=>") {
		return false
	}

	paramsClose := arrow.Prev()
	if !is(paramsClose, ")") {
		return false
	}

	depth := 0
	for current := paramsClose; current != nil; current = current.Prev() {
		switch {
		case is(current, ")"):
			depth++
		case is(current, "("):
			depth--
			if depth == 0 {
				name := current.Prev()
				return isFunctionNameToken(name) && is(name.Prev(), "FUNC")
			}
		}
	}

	return false
}

func findDiagnosticSpanTokenIndex(tokens []antlr.Token, err *diagnostics.Diagnostic) int {
	if err == nil || len(err.Spans) == 0 {
		return -1
	}

	span := err.Spans[0].Span
	for idx, token := range tokens {
		if token.GetStart() == span.Start && token.GetStop()+1 == span.End {
			return idx
		}
	}

	return -1
}

func isFunctionNameToken(node *TokenNode) bool {
	if node == nil || node.Token() == nil {
		return false
	}

	return isIdentifier(node) || isKeyword(node)
}
