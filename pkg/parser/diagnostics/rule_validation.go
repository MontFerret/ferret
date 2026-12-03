package diagnostics

import (
	"strings"

	"github.com/antlr4-go/antlr/v4"

	"github.com/MontFerret/ferret/v2/pkg/parser/fql"
)

type (
	ruleValidation struct {
		parser   *fql.FqlParser
		stream   *ruleTokenStream
		errors   *ruleErrors
		recovery *literalEntryRecovery
		waitFor  fql.IWaitForExpressionContext
	}

	// A bounded cursor over already buffered tokens. The original parser's
	// cursor and token coordinates remain untouched, including during prediction.
	ruleTokenStream struct {
		*antlr.CommonTokenStream
		eof antlr.Token
		end int
	}

	ruleErrors struct {
		*antlr.DefaultErrorListener
		first  antlr.Token
		failed bool
	}

	literalEntryRecovery struct {
		*fql.BaseFqlParserListener
		rules      []literalEntryRecoveryRule
		postfix    []int
		incomplete bool
	}

	literalEntryRecoveryRule struct {
		context antlr.ParserRuleContext
		missing uint8
	}
)

const (
	literalEntryRecoveryCondition uint8 = 1 << iota
	literalEntryRecoveryAction
	literalEntryRecoveryOperand
	literalEntryRecoveryCount
	literalEntryRecoveryDelay
	literalEntryRecoveryBackoff
	literalEntryRecoveryFallback
)

func newRuleValidation(tokens *antlr.CommonTokenStream) *ruleValidation {
	cursor := *tokens

	return &ruleValidation{
		stream: &ruleTokenStream{CommonTokenStream: &cursor},
		errors: &ruleErrors{DefaultErrorListener: antlr.NewDefaultErrorListener()},
	}
}

func (v *ruleValidation) parse(start, end, rule int) (*ruleTokenStream, bool) {
	// A fully consumed, recovery-free SLL parse proves the entry is grammatical.
	// Ambiguous prefixes and failed predictions need the normal full-context rule
	// before their stopping token can justify a repair.
	cursor, valid := v.parseWithMode(start, end, rule, antlr.PredictionModeSLL)
	if valid && cursor.LA(1) == antlr.TokenEOF {
		return cursor, true
	}

	return v.parseWithMode(start, end, rule, antlr.PredictionModeLL)
}

func (v *ruleValidation) parseWithMode(start, end, rule, mode int) (*ruleTokenStream, bool) {
	v.stream.resetRange(start, end)
	v.errors.failed = false
	v.errors.first = nil

	if v.parser == nil {
		v.parser = fql.NewFqlParser(v.stream)
		v.parser.BuildParseTrees = false
		v.parser.SetErrorHandler(NewErrorStrategy())
		v.parser.RemoveErrorListeners()
		v.parser.AddErrorListener(v.errors)
	} else {
		v.parser.SetTokenStream(v.stream)
	}

	v.parser.Interpreter.SetPredictionMode(mode)
	v.waitFor = nil
	v.parser.BuildParseTrees = rule == fql.FqlParserRULE_waitForExpression

	// Some recovery productions intentionally accept partial tails so that the
	// compiler can diagnose them. Syntax acceptance alone is not completeness.
	if v.recovery != nil {
		v.recovery.postfix = v.recovery.postfix[:0]
	}

	checkRecovery := v.hasRecoveryTokens(start, end)
	if checkRecovery {
		if v.recovery == nil {
			v.recovery = &literalEntryRecovery{BaseFqlParserListener: &fql.BaseFqlParserListener{}}
		}

		v.recovery.rules = v.recovery.rules[:0]
		v.recovery.incomplete = false
		v.parser.AddParseListener(v.recovery)
	}

	switch rule {
	case fql.FqlParserRULE_objectEntry:
		v.parser.ObjectEntry()
	case fql.FqlParserRULE_propertyName:
		v.parser.PropertyName()
	case fql.FqlParserRULE_computedPropertyName:
		v.parser.ComputedPropertyName()
	case fql.FqlParserRULE_functionName:
		// The callee of a functionCall includes its optional namespace.
		v.parser.Namespace()
		v.parser.FunctionName()
	case fql.FqlParserRULE_memberExpressionSource:
		// A further path can follow a source or an existing chain of paths.
		v.parser.MemberExpressionSource()
		for !v.errors.failed && v.stream.LA(1) != antlr.TokenEOF {
			v.parser.MemberExpressionPath()
		}
	case fql.FqlParserRULE_argumentList:
		v.parser.ArgumentList()
	case fql.FqlParserRULE_expression:
		// ANTLR requires a parent when a listener unwinds a recursive rule.
		v.parser.ExpressionStatement()
	case fql.FqlParserRULE_returnExpression:
		v.parser.ReturnExpression()
	case fql.FqlParserRULE_arrayQuestionQuantifier:
		v.parser.ArrayQuestionQuantifier()
	case fql.FqlParserRULE_templateLiteral:
		v.parser.TemplateLiteral()
	case fql.FqlParserRULE_queryLiteral:
		v.parser.QueryLiteral()
	case fql.FqlParserRULE_queryPayload:
		v.parser.QueryPayload()
	case fql.FqlParserRULE_arrayEntry:
		v.parser.ArrayEntry()
	case fql.FqlParserRULE_waitForExpression:
		v.waitFor = v.parser.WaitForExpression()
	default:
		v.errors.failed = true
	}

	if checkRecovery {
		v.parser.RemoveParseListener(v.recovery)
	}

	if v.errors.failed {
		// Failed rules may leave grammar-owned context flags unsettled. Only
		// reuse a parser after an entry parsed without any error recovery.
		v.parser = nil
	}

	return v.stream, !v.errors.failed && (!checkRecovery || !v.recovery.incomplete)
}

func (v *ruleValidation) hasRecoveryTokens(start, end int) bool {
	for i := start; i < end; i++ {
		token := v.stream.CommonTokenStream.Get(i)
		if token.GetTokenType() == fql.FqlLexerQuestionMark || tokenIsOn(token) {
			return true
		}
	}

	return false
}

func (s *ruleTokenStream) resetRange(start, end int) {
	boundary := s.CommonTokenStream.Get(end)
	eof := antlr.NewCommonToken(&antlr.TokenSourceCharStreamPair{}, antlr.TokenEOF, antlr.TokenDefaultChannel, boundary.GetStart(), boundary.GetStart()-1)
	eof.SetTokenIndex(end)
	eof.SetText("<EOF>")
	s.eof = eof
	s.end = end
	s.CommonTokenStream.Seek(start)
}

func (s *ruleTokenStream) LT(k int) antlr.Token {
	token := s.CommonTokenStream.LT(k)
	if token != nil && token.GetTokenIndex() >= s.end {
		return s.eof
	}

	return token
}

func (s *ruleTokenStream) LA(k int) int {
	token := s.LT(k)
	if token == nil {
		return 0
	}

	return token.GetTokenType()
}

func (s *ruleTokenStream) Consume() {
	if s.Index() < s.end {
		s.CommonTokenStream.Consume()
	}
}

func (s *ruleTokenStream) Seek(index int) {
	s.CommonTokenStream.Seek(min(index, s.end))
}

func (s *ruleTokenStream) Get(index int) antlr.Token {
	if index >= s.end {
		return s.eof
	}

	return s.CommonTokenStream.Get(index)
}

func (s *ruleTokenStream) Size() int {
	return s.end + 1
}

func (e *ruleErrors) SyntaxError(_ antlr.Recognizer, offender any, _, _ int, _ string, _ antlr.RecognitionException) {
	if !e.failed {
		e.first, _ = offender.(antlr.Token)
	}
	e.failed = true
}

func (r *literalEntryRecovery) EnterEveryRule(ctx antlr.ParserRuleContext) {
	// Record direct grammar children without constructing an entry parse tree.
	if len(r.rules) > 0 {
		parent := &r.rules[len(r.rules)-1]
		if ctx.GetParent() == parent.context {
			switch ctx.GetRuleIndex() {
			case fql.FqlParserRULE_recoveryCondition:
				parent.missing &^= literalEntryRecoveryCondition
			case fql.FqlParserRULE_recoveryAction:
				parent.missing &^= literalEntryRecoveryAction
			case fql.FqlParserRULE_recoveryReturnExpr:
				parent.missing &^= literalEntryRecoveryOperand
			case fql.FqlParserRULE_recoveryRetryCount:
				parent.missing &^= literalEntryRecoveryCount
			case fql.FqlParserRULE_recoveryRetryDelayValue:
				parent.missing &^= literalEntryRecoveryDelay
			case fql.FqlParserRULE_recoveryRetryBackoffKind:
				parent.missing &^= literalEntryRecoveryBackoff
			case fql.FqlParserRULE_recoveryRetryFinalAction:
				parent.missing &^= literalEntryRecoveryFallback
			}
		}
	}

	var missing uint8
	switch ctx.GetRuleIndex() {
	case fql.FqlParserRULE_recoveryCondition:
		t := ctx.GetStart().GetText()
		if !strings.EqualFold(t, "ERROR") && !strings.EqualFold(t, "TIMEOUT") {
			r.incomplete = true
		}
	case fql.FqlParserRULE_recoveryTail:
		missing = literalEntryRecoveryCondition | literalEntryRecoveryAction
	case fql.FqlParserRULE_recoveryAction, fql.FqlParserRULE_recoveryRetryFinalAction:
		if ctx.GetStart().GetTokenType() == fql.FqlLexerReturn {
			missing = literalEntryRecoveryOperand
		} else if t := ctx.GetStart().GetText(); !strings.EqualFold(t, "FAIL") && !strings.EqualFold(t, "RETRY") {
			r.incomplete = true
		}
	case fql.FqlParserRULE_recoveryRetryAction:
		missing = literalEntryRecoveryCount
	case fql.FqlParserRULE_recoveryRetryDelayClause:
		if ctx.GetStart().GetTokenType() != fql.FqlLexerBackoff {
			missing = literalEntryRecoveryDelay
		}
	case fql.FqlParserRULE_recoveryRetryBackoffClause:
		missing = literalEntryRecoveryBackoff
	case fql.FqlParserRULE_recoveryRetryOrClause, fql.FqlParserRULE_recoveryActionOrClause:
		missing = literalEntryRecoveryFallback
	}

	if missing != 0 {
		r.rules = append(r.rules, literalEntryRecoveryRule{context: ctx, missing: missing})
	}
}

func (r *literalEntryRecovery) ExitEveryRule(ctx antlr.ParserRuleContext) {
	if ctx.GetRuleIndex() == fql.FqlParserRULE_errorOperator {
		r.postfix = append(r.postfix, ctx.GetStart().GetTokenIndex())
	}

	if len(r.rules) == 0 || r.rules[len(r.rules)-1].context != ctx {
		return
	}

	last := len(r.rules) - 1
	if r.rules[last].missing != 0 {
		r.incomplete = true
	}

	r.rules[last] = literalEntryRecoveryRule{}
	r.rules = r.rules[:last]
}
