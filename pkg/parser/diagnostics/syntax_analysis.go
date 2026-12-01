package diagnostics

import (
	"fmt"
	"strings"

	"github.com/antlr4-go/antlr/v4"

	"github.com/MontFerret/ferret/v2/pkg/diagnostics"
	"github.com/MontFerret/ferret/v2/pkg/parser/fql"
	"github.com/MontFerret/ferret/v2/pkg/source"
)

type (
	syntaxAnalysis struct {
		tokens       *antlr.CommonTokenStream
		results      map[int]literalResult
		validation   *ruleValidation
		defaultView  []antlr.Token
		nonOperators map[int]bool
		verified     []antlr.Interval
	}

	syntaxProblem struct {
		token     antlr.Token
		message   string
		hint      string
		label     string
		repair    syntaxRepair
		highlight bool
	}

	// Published repairs and evidence for ignoring recovery callbacks have
	// different lifetimes. A partially understood literal can still have repairs.
	literalResult struct {
		problems   []syntaxProblem
		unresolved []antlr.Interval
	}

	literalFrame struct {
		commas []int
		open   int
	}
)

func newSyntaxAnalysis(stream antlr.TokenStream) *syntaxAnalysis {
	tokens := bufferedTokenStream(stream)
	if tokens == nil {
		return nil
	}

	return &syntaxAnalysis{tokens: tokens, results: make(map[int]literalResult)}
}

// defaultTokens is built lazily for matchers that need to inspect complete
// constructs. Filling the original stream never advances its parser cursor.
func (a *syntaxAnalysis) defaultTokens() []antlr.Token {
	if a.defaultView == nil {
		a.defaultView = bufferedDefaultTokens(a.tokens)
	}

	return a.defaultView
}

func (a *syntaxAnalysis) verify(tokens antlr.Interval) {
	if tokens.Start < tokens.Stop {
		a.verified = append(a.verified, tokens)
	}
}

func (a *syntaxAnalysis) isVerified(token antlr.Token) bool {
	for _, interval := range a.verified {
		if interval.Contains(token.GetTokenIndex()) {
			return true
		}
	}

	return false
}

func (a *syntaxAnalysis) matchLiteral(event recognition, ctx antlr.ParserRuleContext, offender int) literalResult {
	if !event.is(predictionFailure | missingTokenReport | inputMismatch) {
		return literalResult{}
	}

	// Prediction can fail at the expression opener before entering a literal rule.
	// Bindings, computed keys and member paths also use brackets and braces.
	if ctx == nil || ctx.GetStart() == nil {
		return literalResult{}
	}
	switch ctx.GetRuleIndex() {
	case fql.FqlParserRULE_expressionAtom, fql.FqlParserRULE_arrayLiteral, fql.FqlParserRULE_objectLiteral:
	default:
		return literalResult{}
	}

	start := ctx.GetStart()
	if start.GetTokenType() != fql.FqlParserOpenBracket && start.GetTokenType() != fql.FqlParserOpenBrace {
		return literalResult{}
	}

	open := start.GetTokenIndex()
	if result, ok := a.results[open]; ok {
		return result
	}

	a.tokens.Fill()
	result := a.analyzeLiteral(open, offender)
	a.results[open] = result

	return result
}

func (a *syntaxAnalysis) analyzeLiteral(open, offender int) literalResult {
	stack := []literalFrame{{open: open}}
	end := a.tokens.Size() - 1
	last := open
	closed := false

	var mismatched antlr.Token
	var enclosed map[int]literalFrame
	inspectClosed := offender >= 0 && offender < a.tokens.Size()-1

scan:
	for i := open + 1; i < a.tokens.Size(); i++ {
		token := a.tokens.Get(i)
		if token.GetChannel() != antlr.TokenDefaultChannel {
			continue
		}

		typeID := token.GetTokenType()
		if typeID == antlr.TokenEOF {
			break
		}

		if len(stack) == 1 && a.startsStatement(i, last, open) {
			if a.hasCloser(i, a.tokens.Get(open).GetTokenType()) {
				return literalResult{}
			}

			end = i

			break
		}

		switch typeID {
		case fql.FqlLexerOpenBracket, fql.FqlLexerOpenParen, fql.FqlLexerOpenBrace, fql.FqlLexerBacktickOpen, fql.FqlLexerTemplateExprStart:
			stack = append(stack, literalFrame{open: i})
		case fql.FqlLexerCloseBracket, fql.FqlLexerCloseParen, fql.FqlLexerCloseBrace, fql.FqlLexerBacktickClose, fql.FqlLexerTemplateExprEnd:
			opener := a.tokens.Get(stack[len(stack)-1].open)
			matches := delimitersMatch(opener.GetText(), token.GetText()) ||
				(opener.GetTokenType() == fql.FqlLexerBacktickOpen && typeID == fql.FqlLexerBacktickClose) ||
				(opener.GetTokenType() == fql.FqlLexerTemplateExprStart && typeID == fql.FqlLexerTemplateExprEnd)

			if !matches {
				mismatched = token
				end = i

				break scan
			}

			if len(stack) == 1 {
				closed = true
				end = i

				break scan
			}

			// An EOF prediction still has its open frames. For a failure inside a
			// closed frame, retain it and its nearby siblings for entry validation.
			frame := stack[len(stack)-1]
			if inspectClosed && (opener.GetTokenType() == fql.FqlParserOpenBracket || opener.GetTokenType() == fql.FqlParserOpenBrace) &&
				i-frame.open <= recoveryWindow && (i-open <= recoveryWindow || frame.open <= offender && offender <= i) {
				if enclosed == nil {
					enclosed = make(map[int]literalFrame)
				}
				enclosed[i] = frame
			}

			stack = stack[:len(stack)-1]
		case fql.FqlLexerComma:
			frame := &stack[len(stack)-1]
			frame.commas = append(frame.commas, i)
		}

		last = i
	}

	result := literalResult{}
	if !a.literalEntries(&result, stack, end, closed, enclosed) || len(result.problems) != 0 || closed {
		return result
	}

	var problem syntaxProblem
	switch {
	case mismatched != nil:
		problem = syntaxProblem{
			token: mismatched, message: fmt.Sprintf("Unexpected closing delimiter '%s'", mismatched.GetText()),
			hint: "Check that opening and closing delimiters match.", label: "unexpected closing delimiter", highlight: true,
		}
	case a.tokens.Get(stack[len(stack)-1].open).GetTokenType() == fql.FqlLexerOpenBrace:
		problem = syntaxProblem{
			token: a.tokens.Get(last), message: "Unclosed object literal",
			hint: "Add a closing '}' to complete the object.", label: "missing '}'",
		}
	default:
		problem = syntaxProblem{
			token: a.tokens.Get(last), message: "Unclosed array literal",
			hint: "Add ']' to close the array.", label: "expected ']'",
		}
	}

	result.problems = []syntaxProblem{problem}

	return result
}

func (a *syntaxAnalysis) literalEntries(result *literalResult, stack []literalFrame, end int, closed bool, enclosed map[int]literalFrame) bool {
	checkSiblings := closed && end-stack[0].open <= recoveryWindow
	verified := checkSiblings

	for index, frame := range stack {
		rule := fql.FqlParserRULE_arrayEntry

		switch a.tokens.Get(frame.open).GetTokenType() {
		case fql.FqlLexerOpenBrace:
			rule = fql.FqlParserRULE_objectEntry
		case fql.FqlLexerOpenBracket:
		default:
			return false
		}

		start := a.next(frame.open + 1)
		for entry := 0; entry <= len(frame.commas); entry++ {
			boundary := end

			if entry < len(frame.commas) {
				boundary = frame.commas[entry]
			} else if index+1 < len(stack) {
				inner := stack[index+1].open
				if a.entryValue(start, inner, rule) != inner {
					return false
				}

				break
			}

			var problem syntaxProblem
			if start < boundary {
				nested := a.nestedLiteral(start, boundary, rule, enclosed)
				if len(nested.problems) > 0 {
					// The nested frame already classified this value. Replaying
					// the invalid enclosing entry would repeat the same prediction.
					result.problems = append(result.problems, nested.problems...)
					result.unresolved = append(result.unresolved, nested.unresolved...)
					verified = false
				} else {
					var valid bool
					problem, valid = a.entry(start, boundary, rule)
					if !valid && problem.token == nil {
						if !checkSiblings {
							return false
						}

						result.unresolved = append(result.unresolved, antlr.NewInterval(start, boundary+1))
						verified = false
					}
				}
			} else if entry < len(frame.commas) {
				switch {
				case rule == fql.FqlParserRULE_objectEntry:
					problem = syntaxProblem{
						token: a.tokens.Get(boundary), message: "Expected an object property",
						hint: "Provide a property or remove the extra comma.", label: "unexpected comma", highlight: true,
					}
				case entry == 0:
					problem = syntaxProblem{
						token: a.tokens.Get(frame.open), message: "Expected a valid list of values",
						hint: "Did you forget to provide a value?", label: "missing value",
					}
				default:
					problem = syntaxProblem{
						token: a.tokens.Get(frame.commas[entry-1]), message: "Expected expression after ','",
						hint: "Did you forget to provide a value?", label: "missing value",
					}
				}
			}

			if problem.token != nil {
				result.problems = append(result.problems, problem)
				if !checkSiblings {
					return false
				}

				verified = verified && problem.token.GetTokenIndex() == a.previous(boundary)
			}

			start = a.next(boundary + 1)
		}
	}

	if verified && len(result.problems) != 0 {
		a.verify(antlr.NewInterval(stack[0].open+1, end+1))
	}

	return len(result.unresolved) == 0
}

// A matched bracket can also be a member path or computed property name.
// Establish that this frame starts a value before inspecting its entries.
func (a *syntaxAnalysis) nestedLiteral(start, end, rule int, enclosed map[int]literalFrame) literalResult {
	if len(enclosed) == 0 {
		return literalResult{}
	}

	last := a.previous(end)
	frame, found := enclosed[last]
	if !found || frame.open < start {
		return literalResult{}
	}

	value := a.entryValue(start, end, rule)
	if value < start || value > frame.open {
		return literalResult{}
	}

	if value != frame.open {
		op := a.previous(frame.open)
		switch a.tokens.Get(op).GetTokenType() {
		case fql.FqlParserCoalesce, fql.FqlParserPlus, fql.FqlParserMinus, fql.FqlParserMulti, fql.FqlParserDiv, fql.FqlParserMod:
			if !a.complete(value, op, fql.FqlParserRULE_expression, false) {
				return literalResult{}
			}
		default:
			return literalResult{}
		}
	}

	if result, ok := a.results[frame.open]; ok {
		return result
	}

	var result literalResult
	a.literalEntries(&result, []literalFrame{frame}, last, true, enclosed)
	a.results[frame.open] = result

	return result
}

// A shorthand property is a complete entry with no value expression. Only a
// grammatical property name and colon, or a spread, can introduce its value.
func (a *syntaxAnalysis) entryValue(start, end, rule int) int {
	if a.tokens.Get(start).GetTokenType() == fql.FqlParserEllipsis {
		return a.next(start + 1)
	}

	if rule != fql.FqlParserRULE_objectEntry {
		return start
	}

	if start >= end {
		return -1
	}

	nameRule := fql.FqlParserRULE_propertyName
	if a.tokens.Get(start).GetTokenType() == fql.FqlParserOpenBracket {
		nameRule = fql.FqlParserRULE_computedPropertyName
	}

	s, valid := a.parseRule(start, end, nameRule)
	if valid && s.LA(1) == fql.FqlParserColon {
		return a.next(s.Index() + 1)
	}

	return -1
}

// Commit roles only after a value has been validated in its actual position.
func (a *syntaxAnalysis) rememberPostfix() {
	if a.validation != nil && a.validation.recovery != nil {
		for _, idx := range a.validation.recovery.postfix {
			a.markNonOperator(a.tokens.Get(idx))
		}
	}
}

// Recovery can reinterpret a postfix '?' or a misplaced operator as an infix
// operator. Preserve its index in the original stream for that comparison.
func (a *syntaxAnalysis) markNonOperator(token antlr.Token) {
	switch token.GetTokenType() {
	case fql.FqlParserQuestionMark, fql.FqlParserCoalesce:
		if a.nonOperators == nil {
			a.nonOperators = make(map[int]bool)
		}
		a.nonOperators[token.GetTokenIndex()] = true
	}
}

func unexpectedToken(token antlr.Token) syntaxProblem {
	return syntaxProblem{token: token, message: fmt.Sprintf("Unexpected token '%s'", tokenDisplay(token)), hint: unexpectedTokenHint, label: "unexpected token", highlight: true}
}

func (a *syntaxAnalysis) next(index int) int {
	for index < a.tokens.Size() && a.tokens.Get(index).GetChannel() != antlr.TokenDefaultChannel {
		index++
	}

	return index
}

// A statement keyword may also name a property, start a call or introduce a
// recovery action inside an entry. None of these terminates the literal.
func (a *syntaxAnalysis) startsStatement(index, previous, open int) bool {
	kind := a.tokens.Get(index).GetTokenType()
	switch kind {
	case fql.FqlLexerReturn, fql.FqlLexerLet, fql.FqlLexerVar:
	default:
		return false
	}

	if a.tokens.Get(previous).GetTokenType() == fql.FqlLexerDot || (kind == fql.FqlLexerReturn && a.isRecoveryReturn(previous)) {
		return false
	}

	next := a.tokens.Get(a.next(index + 1)).GetTokenType()

	return next != fql.FqlLexerOpenParen && !(next == fql.FqlLexerColon && a.tokens.Get(open).GetTokenType() == fql.FqlLexerOpenBrace)
}

func (a *syntaxAnalysis) isRecoveryReturn(previous int) bool {
	typeID := a.tokens.Get(previous).GetTokenType()
	if typeID == fql.FqlLexerOr {
		// The entry grammar decides whether this is a retry fallback or an
		// incomplete ordinary expression; neither is a statement boundary.
		return true
	}

	if typeID != fql.FqlLexerIdentifier && typeID != fql.FqlLexerTimeout {
		return false
	}

	for previous--; previous >= 0; previous-- {
		token := a.tokens.Get(previous)
		if token.GetChannel() == antlr.TokenDefaultChannel {
			return token.GetTokenType() == fql.FqlLexerIdentifier && strings.EqualFold(token.GetText(), "ON")
		}
	}

	return false
}

// The suffix has not been visited by the structural scan yet. A later closer
// makes a proposed statement boundary ambiguous; do not truncate such an array.
func (a *syntaxAnalysis) hasCloser(start, opener int) bool {
	closer := fql.FqlLexerCloseBracket
	if opener == fql.FqlLexerOpenBrace {
		closer = fql.FqlLexerCloseBrace
	}

	depth := 1
	for i := start; i < a.tokens.Size(); i++ {
		switch a.tokens.Get(i).GetTokenType() {
		case opener:
			depth++
		case closer:
			depth--
			if depth == 0 {
				return true
			}
		}
	}

	return false
}

func (a *syntaxAnalysis) entry(start, end, rule int) (syntaxProblem, bool) {
	stream, valid := a.parseRule(start, end, rule)
	if valid && stream.LA(1) == antlr.TokenEOF {
		a.rememberPostfix()

		return syntaxProblem{}, true
	}

	if rule == fql.FqlParserRULE_objectEntry {
		if valid && stream.LA(1) != antlr.TokenEOF {
			next := stream.LT(1).GetTokenIndex()
			anchor := stream.LT(-1)
			// At EOF a bare name can still become a postfix clause, e.g.
			// the first letters of ON ERROR. A shorthand property here
			// needs a real terminator before it proves a separator error.
			if a.tokens.Get(end).GetTokenType() == antlr.TokenEOF && a.next(next+1) == end && a.tokens.Get(next).GetTokenType() == fql.FqlLexerIdentifier {
				return syntaxProblem{}, false
			}

			// A second grammatical property proves the missing separator.
			rest, ok := a.parseRule(next, end, rule)
			if ok && rest.LA(1) == antlr.TokenEOF {
				return syntaxProblem{
					token:   anchor,
					message: "Expected ',' between object properties",
					hint:    "Separate object properties with commas.",
					label:   "missing comma",
				}, false
			}
		}
	} else if valid && isArrayItemStartToken(stream.LT(1)) {
		anchor, next := stream.LT(-1), stream.Index()
		if rest, ok := a.parseRule(next, end, rule); ok && rest.Index() > next {
			return syntaxProblem{
				token: anchor, message: missingArrayItemCommaMessage,
				hint: missingArrayItemCommaHint, label: "missing comma",
			}, false
		}
	}

	last := stream.CommonTokenStream.Get(end - 1)
	for last.GetChannel() != antlr.TokenDefaultChannel && last.GetTokenIndex() > start {
		last = a.tokens.Get(last.GetTokenIndex() - 1)
	}

	if rule == fql.FqlParserRULE_objectEntry && last.GetTokenType() == fql.FqlLexerColon && a.propertyName(start, last.GetTokenIndex()) {
		return syntaxProblem{
			token:   last,
			message: "Expected value after object property name",
			hint:    fmt.Sprintf("Provide a value for the property, e.g. { %s: 123 }.", tokenDisplay(a.tokens.Get(start))),
			label:   "missing value",
		}, false
	}

	if rule == fql.FqlParserRULE_arrayEntry && start == last.GetTokenIndex() && last.GetTokenType() == fql.FqlLexerEllipsis {
		return syntaxProblem{
			token: last, message: "Expected expression after '...' in array spread",
			hint: "Provide an Array expression or none after '...'.", label: "missing expression",
		}, false
	}

	if rule == fql.FqlParserRULE_arrayEntry && a.tokens.Get(start).GetTokenType() == fql.FqlParserQuestionMark && a.tokens.Get(a.next(start+1)).GetTokenType() != fql.FqlParserDot {
		a.markNonOperator(a.tokens.Get(start))
		return unexpectedToken(a.tokens.Get(start)), false
	}

	return a.missingOperand(start, last, rule), false
}

func (a *syntaxAnalysis) parseRule(start, end, rule int) (*ruleTokenStream, bool) {
	if a.validation == nil {
		// A copied cursor must never fetch independently from the shared lexer.
		a.tokens.Fill()
		a.validation = newRuleValidation(a.tokens)
	}

	return a.validation.parse(start, end, rule)
}

func (a *syntaxAnalysis) previous(index int) int {
	for index--; index >= 0; index-- {
		if a.tokens.Get(index).GetChannel() == antlr.TokenDefaultChannel {
			break
		}
	}

	return index
}

func (a *syntaxAnalysis) propertyName(start, end int) bool {
	if start >= end {
		return false
	}

	rule := fql.FqlParserRULE_propertyName
	if a.tokens.Get(start).GetTokenType() == fql.FqlLexerOpenBracket {
		rule = fql.FqlParserRULE_computedPropertyName
	}

	stream, ok := a.parseRule(start, end, rule)

	return ok && stream.LA(1) == antlr.TokenEOF
}

func (p syntaxProblem) apply(src source.Source, diagnostic *diagnostics.Diagnostic) {
	diagnostic.Message = p.message
	diagnostic.Hint = p.hint
	span := insertionSpanAfterToken(p.token, src)

	if p.highlight {
		span = spanFromTokenSafe(p.token, src)
	}

	diagnostic.Spans = []diagnostics.ErrorSpan{diagnostics.NewMainErrorSpan(span, p.label)}
}
