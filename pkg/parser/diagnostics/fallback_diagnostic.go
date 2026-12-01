package diagnostics

import (
	"fmt"
	"strings"

	"github.com/antlr4-go/antlr/v4"
)

const (
	unexpectedTokenHint = "Check the syntax at this token."
	unexpectedEndHint   = "Complete the unfinished syntax before the end of the query."
	completeQueryHint   = "The query is already complete before this token."

	expectedEnd = "end of input"
	// A hint names an expected token or a pair, such as ',' or '}'. ANTLR
	// returns the same broad set where an operand is required and after a
	// complete expression, so larger sets cannot name what is missing.
	maxExpectedTokens = 2
)

// unclassifiedProblem describes a recognition error that no matcher classified
// by what the parser found at the offender. It keeps the offender's range.
func unclassifiedProblem(msg string, offending antlr.Token, p antlr.Parser, e antlr.RecognitionException) syntaxProblem {
	if offending == nil {
		return syntaxProblem{message: "Invalid syntax", hint: "Check your syntax.", highlight: true}
	}

	// Inline recovery and mismatched input are reported in the parser state that
	// produced their expected tokens. A failed prediction's expected tokens
	// describe the start of the alternative, not the offender. Other reports
	// without an exception, such as ambiguities, arise during prediction.
	inline := e == nil && (isMissing(msg) || isExtraneous(msg))
	_, mismatched := e.(*antlr.InputMisMatchException)
	var expected string
	if p != nil && (inline || mismatched) {
		expected = summarizeExpected(p)
	}

	atEnd := offending.GetTokenType() == antlr.TokenEOF
	if e == nil && isMissing(msg) && expected != "" && expected != expectedEnd {
		if atEnd {
			return syntaxProblem{
				token:     offending,
				message:   fmt.Sprintf("Expected %s at end of input", expected),
				hint:      fmt.Sprintf("Add %s to complete the query.", expected),
				label:     "missing " + expected,
				highlight: true,
			}
		}

		return syntaxProblem{
			token:     offending,
			message:   fmt.Sprintf("Expected %s before '%s'", expected, tokenDisplay(offending)),
			hint:      fmt.Sprintf("Check whether %s is missing before this token.", expected),
			label:     "expected " + expected,
			highlight: true,
		}
	}

	problem := syntaxProblem{token: offending, highlight: true}
	if atEnd {
		problem.message = "Unexpected end of input"
		problem.hint = unexpectedEndHint
		problem.label = "unexpected end of input"
	} else {
		problem.message = fmt.Sprintf("Unexpected token '%s'", tokenDisplay(offending))
		problem.hint = unexpectedTokenHint
		problem.label = "unexpected token"
	}

	switch expected {
	case "":
		if atEnd {
			problem.repair = genericEOFRepair
		}
	case expectedEnd:
		problem.hint = completeQueryHint
	default:
		problem.hint = fmt.Sprintf("Expected %s.", expected)
	}

	return problem
}

// summarizeExpected names the tokens the parser accepts at its current state
// when they are at most two literal tokens or the end of input.
func summarizeExpected(p antlr.Parser) string {
	if p.GetState() < 0 {
		return ""
	}

	set := p.GetExpectedTokens()
	if set == nil {
		return ""
	}

	literals := p.GetLiteralNames()
	var names []string
	for _, interval := range set.GetIntervals() {
		for token := interval.Start; token < interval.Stop; token++ {
			if len(names) == maxExpectedTokens {
				return ""
			}

			switch {
			case token == antlr.TokenEOF:
				names = append(names, expectedEnd)
			case token > 0 && token < len(literals) && literals[token] != "":
				names = append(names, literals[token])
			default:
				// Symbolic token names are grammar internals.
				return ""
			}
		}
	}

	return strings.Join(names, " or ")
}
