package diagnostics

import (
	"slices"

	"github.com/antlr4-go/antlr/v4"

	"github.com/MontFerret/ferret/v2/pkg/diagnostics"
	"github.com/MontFerret/ferret/v2/pkg/parser/fql"
	"github.com/MontFerret/ferret/v2/pkg/source"
)

type (
	ErrorListener struct {
		previous recoveryEvent
		// The embedded listener remains part of the exported type. ErrorListener
		// implements every listener method itself.
		*antlr.DiagnosticErrorListener
		handler  *ErrorHandler
		history  *TokenHistory
		analysis *syntaxAnalysis
		suffix   validatedSuffix
		src      source.Source
		// Rune boundary after the terminal template escape, or zero before one is seen.
		escapeEnd int
	}

	// Exactly one callback can supply the immediately preceding prediction or
	// inline deletion. The token and its owning parser position travel together.
	recoveryEvent struct {
		offender        antlr.Token
		predictionStart antlr.Token
		deletedFrom     antlr.ParserRuleContext
	}
)

// NewErrorListener collects recognition errors for src. A tracking history
// includes speculative consumption. Without one, matchers use the tokens
// buffered immediately before the parser cursor when a failure occurs.
func NewErrorListener(src source.Source, handler *ErrorHandler, history *TokenHistory) antlr.ErrorListener {
	return &ErrorListener{
		DiagnosticErrorListener: antlr.NewDiagnosticErrorListener(false),
		src:                     src,
		handler:                 handler,
		history:                 history,
	}
}

func (d *ErrorListener) ReportAttemptingFullContext(recognizer antlr.Parser, dfa *antlr.DFA, startIndex, stopIndex int, conflictingAlts *antlr.BitSet, configs *antlr.ATNConfigSet) {
}

func (d *ErrorListener) ReportContextSensitivity(recognizer antlr.Parser, dfa *antlr.DFA, startIndex, stopIndex, prediction int, configs *antlr.ATNConfigSet) {
}

func (d *ErrorListener) ReportAmbiguity(recognizer antlr.Parser, dfa *antlr.DFA, startIndex, stopIndex int, exact bool, ambigAlts *antlr.BitSet, configs *antlr.ATNConfigSet) {
	if recognizer == nil || dfa == nil {
		return
	}

	ctx := recognizer.GetParserRuleContext()
	if ctx != nil {
		for _, rule := range recognizer.GetRuleInvocationStack(ctx) {
			switch rule {
			case "expressionAtom", "functionStatement", "assignmentTarget", "limitClauseValue",
				"collectClause", "collectGroupProjection":
				return
			}

			if rule == "expression" && !exact && (d.isCoalesceAmbiguity(recognizer, startIndex, stopIndex) ||
				d.isTernaryAmbiguity(recognizer, startIndex, stopIndex)) {
				return
			}
		}
	}

	// ANTLR's DiagnosticErrorListener would quote the text of every token in the
	// ambiguous interval. Nothing reads that text, so the report names only the
	// rule and the alternatives.
	rule := "unknown rule"
	if names := recognizer.GetRuleNames(); ctx != nil && ctx.GetRuleIndex() >= 0 && ctx.GetRuleIndex() < len(names) {
		rule = names[ctx.GetRuleIndex()]
	}

	if ambigAlts == nil && configs != nil {
		ambigAlts = configs.Alts()
	}

	alts := "{}"
	if ambigAlts != nil {
		alts = ambigAlts.String()
	}

	recognizer.NotifyErrorListeners("reportAmbiguity in "+rule+": ambigAlts="+alts, nil, nil)
}

func (d *ErrorListener) SyntaxError(recognizer antlr.Recognizer, offendingSymbol any, _, _ int, msg string, e antlr.RecognitionException) {
	if lexer, ok := recognizer.(*antlr.BaseLexer); ok {
		d.lexicalError(lexer)

		return
	}

	if !d.handler.countParserReport() {
		return
	}

	msg = boundedReport(msg)
	offending, _ := offendingSymbol.(antlr.Token)
	p, _ := recognizer.(antlr.Parser)
	if p != nil && (p.GetTokenStream() == nil || p.GetCurrentToken() == nil || p.GetParserRuleContext() == nil) {
		p = nil
	}

	event := newRecognition(p, e, offending, msg)
	if p != nil {
		if d.analysis == nil {
			d.analysis = newSyntaxAnalysis(p.GetTokenStream())
		}

		if d.analysis != nil && offending != nil && p.GetCurrentToken() == offending && d.analysis.isVerified(offending) {
			return
		}

		if d.analysis != nil && d.analysis.waitForRecovery.explains(event) ||
			d.suffix.explains(p, offending) || d.isRecoveredDeclaration(p, offending, e) || d.recoveredOperator(p) {
			return
		}

		d.previous = recoveryEvent{offender: offending}
		if event.is(predictionFailure) {
			d.previous.predictionStart = p.GetCurrentToken()
		} else if event.is(extraTokenReport) {
			d.previous.deletedFrom = p.GetParserRuleContext()
		}
	}

	d.reportSyntaxError(msg, event, e)
}

// isCoalesceAmbiguity identifies the non-exact SLL conflict produced by the
// right-associative expression alternative. Exact ambiguities remain errors.
func (d *ErrorListener) isCoalesceAmbiguity(recognizer antlr.Parser, startIndex, stopIndex int) bool {
	stream := recognizer.GetTokenStream()
	if stream == nil || stream.Size() == 0 {
		return false
	}

	start := startIndex
	if ctx := recognizer.GetParserRuleContext(); ctx != nil && ctx.GetStart() != nil {
		start = min(start, ctx.GetStart().GetTokenIndex())
	}

	start = max(0, start)
	stop := min(stopIndex, stream.Size()-1)

	for i := start; i <= stop; i++ {
		if stream.Get(i).GetTokenType() == fql.FqlLexerCoalesce {
			return true
		}
	}

	for i := start - 1; i >= 0; i-- {
		token := stream.Get(i)
		if token.GetChannel() != antlr.TokenDefaultChannel {
			continue
		}

		return token.GetTokenType() == fql.FqlLexerCoalesce
	}

	return false
}

// isTernaryAmbiguity identifies the non-exact SLL conflict produced by a
// right-associative ternary chain: prediction reports an ambiguity starting
// at the second (or later) QuestionMark and running to the end of the
// chain. The exemption stays narrow: the interval must start at a
// QuestionMark, contain a top-level Colon for that branch, and follow an
// earlier QuestionMark/Colon pair, so malformed or genuinely ambiguous
// expressions keep their diagnostics. Exact ambiguities remain errors.
func (d *ErrorListener) isTernaryAmbiguity(recognizer antlr.Parser, startIndex, stopIndex int) bool {
	stream := recognizer.GetTokenStream()
	if stream == nil || stream.Size() == 0 || startIndex < 0 || startIndex >= stream.Size() {
		return false
	}

	if stream.Get(startIndex).GetTokenType() != fql.FqlLexerQuestionMark {
		return false
	}

	if !hasEarlierTernary(stream, enclosingExpressionStart(recognizer), startIndex) {
		return false
	}

	stop := min(stopIndex, stream.Size()-1)
	depth := 0

	for i := startIndex + 1; i <= stop; i++ {
		switch stream.Get(i).GetTokenType() {
		case fql.FqlLexerOpenParen, fql.FqlLexerOpenBracket, fql.FqlLexerOpenBrace:
			depth++
		case fql.FqlLexerCloseParen, fql.FqlLexerCloseBracket, fql.FqlLexerCloseBrace:
			if depth == 0 {
				return false
			}

			depth--
		case fql.FqlLexerColon:
			if depth == 0 {
				return true
			}
		}
	}

	return false
}

// enclosingExpressionStart returns the first token index of the outermost
// expression enclosing the parser's current rule context, so the search for
// an earlier ternary pair stays within that expression instead of rescanning
// every preceding statement.
func enclosingExpressionStart(recognizer antlr.Parser) int {
	start := 0

	for node := recognizer.GetParserRuleContext(); node != nil; {
		if expr, ok := node.(*fql.ExpressionContext); ok && expr.GetStart() != nil {
			start = expr.GetStart().GetTokenIndex()
		}

		parent, _ := node.GetParent().(antlr.ParserRuleContext)
		node = parent
	}

	return start
}

func hasEarlierTernary(stream antlr.TokenStream, start, startIndex int) bool {
	hasQuestion := false

	for i := max(0, start); i < startIndex; i++ {
		switch stream.Get(i).GetTokenType() {
		case fql.FqlLexerQuestionMark:
			hasQuestion = true
		case fql.FqlLexerColon:
			if hasQuestion {
				return true
			}
		}
	}

	return false
}

func (d *ErrorListener) addSyntaxError(err *diagnostics.Diagnostic, repair syntaxRepair) {
	if d.explainsTemplateRepair(repair, err) {
		return
	}

	d.handler.addRecognition(err, false)
}

func (d *ErrorListener) reportSyntaxError(msg string, event recognition, e antlr.RecognitionException) {
	offending, p := event.offender, event.parser
	span := spanFromTokenSafe(offending, d.src)

	// The initial message carries the recognition report family. A report
	// that remains unclassified is published in terms of its offender.
	err := &diagnostics.Diagnostic{
		Kind:    SyntaxError,
		Source:  d.src,
		Message: "Syntax error: " + msg,
		Hint:    "Check your syntax. Did you forget to write something?",
		Spans: []diagnostics.ErrorSpan{
			{Span: span, Main: true},
		},
	}

	if p != nil && offending != nil {
		if d.analysis != nil {
			if problem := d.conflictingSuffix(p, offending); problem.token != nil {
				problem.apply(d.src, err)
				d.addSyntaxError(err, problem.repair)

				return
			}
		}

		if problem := d.matchRecognition(p, offending, e); problem.token != nil {
			problem.apply(d.src, err)
			d.addSyntaxError(err, problem.repair)

			return
		}

		if d.analysis != nil {
			if literal := d.analysis.matchLiteral(event, p.GetParserRuleContext(), offending.GetTokenIndex()); len(literal.problems) > 0 {
				// Preserve the callback when its entry could not be classified.
				keep := slices.ContainsFunc(literal.unresolved, func(r antlr.Interval) bool { return r.Contains(offending.GetTokenIndex()) })
				fallbackRepair := noSyntaxRepair
				if keep {
					fallback := unclassifiedProblem(event)
					fallback.apply(d.src, err)
					fallbackRepair = fallback.repair
				}

				for _, problem := range literal.problems {
					if keep && problem.token.GetTokenIndex() >= offending.GetTokenIndex() {
						d.addSyntaxError(err, fallbackRepair)
						keep = false
					}

					issue := *err
					problem.apply(d.src, &issue)
					d.addSyntaxError(&issue, problem.repair)
				}

				if keep {
					d.addSyntaxError(err, fallbackRepair)
				}

				return
			}
		}
	}

	var match syntaxMatch
	if node := analyzedTokenNode(d.history, offending, p); node != nil {
		if d.analysis != nil && p != nil {
			match.matched = d.matchArrayOperatorErrors(err, node, event)
		}

		if !match.matched {
			match = analyzeSyntaxError(d.src, err, node, event, d.analysis)
		}
	}

	if !match.matched {
		problem := unclassifiedProblem(event)
		problem.apply(d.src, err)
		match.repair = problem.repair
	}

	if d.analysis != nil {
		d.analysis.verify(match.verified)
	}

	d.addSyntaxError(err, match.repair)
}

func (d *ErrorListener) matchRecognition(p antlr.Parser, offender antlr.Token, e antlr.RecognitionException) syntaxProblem {
	ctx := p.GetParserRuleContext()
	if ctx == nil {
		return syntaxProblem{}
	}

	stream := p.GetTokenStream()
	previous := stream.LT(-1)
	current := p.GetCurrentToken()
	if current == nil {
		return syntaxProblem{}
	}

	if ctx.GetRuleIndex() == fql.FqlParserRULE_forExpressionBody && p.GetTokenStream().LA(2) == antlr.TokenEOF {
		switch current.GetTokenType() {
		case fql.FqlParserFilter, fql.FqlParserSort, fql.FqlParserLimit:
			return forClauseOperand(current)
		}
	}

	keywordCall := ctx.GetRuleIndex() == fql.FqlParserRULE_expressionAtom && current != offender &&
		atStatementBoundary(current.GetTokenType()) && stream.LA(2) == fql.FqlParserOpenParen

	if previous != nil && !keywordCall {
		if current.GetTokenType() == antlr.TokenEOF {
			if parent, ok := ctx.GetParent().(fql.IForExpressionSourceContext); ok && ctx.GetStart() == current && parent.GetStart() == current && previous.GetTokenType() == fql.FqlParserIn {
				return forClauseOperand(previous)
			}

			if ctx.GetRuleIndex() == fql.FqlParserRULE_dispatchTarget && previous.GetTokenType() == fql.FqlParserIn {
				return syntaxProblem{
					token: previous, message: "Expected dispatch target after 'IN'",
					hint: `Provide a dispatchable target, e.g. DISPATCH "click" IN btn.`, label: "missing dispatch target",
				}
			}
		}

		if previous.GetTokenType() == fql.FqlParserAssign && atStatementBoundary(current.GetTokenType()) {
			for owner := ctx; owner != nil; owner, _ = owner.GetParent().(antlr.ParserRuleContext) {
				decl, ok := owner.(fql.IVariableDeclarationContext)
				if ok && decl.Assign() != nil && decl.Assign().GetSymbol() == previous && decl.GetId() != nil {
					return missingAssignmentProblem(decl.GetId(), previous)
				}
			}
		}

		// Prediction may rewind to the beginning of a malformed right operand.
		// Its operator owns the failure only when the operand itself is absent.
		switch current.GetTokenType() {
		case antlr.TokenEOF, fql.FqlParserReturn, fql.FqlParserLet, fql.FqlParserVar, fql.FqlParserComma,
			fql.FqlParserCloseBrace, fql.FqlParserCloseBracket, fql.FqlParserCloseParen:
			if problem := recognizedOperand(ctx, previous); problem.token != nil {
				return problem
			}
		}

		if ctx.GetRuleIndex() == fql.FqlParserRULE_templateElement && current.GetTokenType() == antlr.TokenEOF && expectsToken(p, fql.FqlParserTemplateExprEnd) {
			return syntaxProblem{
				token:   previous,
				message: "Unclosed template interpolation",
				hint:    "Add a closing '}' to complete the interpolation.",
				label:   "missing '}'",
			}
		}

		if ctx.GetRuleIndex() == fql.FqlParserRULE_functionDeclaration && (current.GetTokenType() == fql.FqlParserOpenBrace || current.GetTokenType() == fql.FqlParserArrow) && expectsToken(p, fql.FqlParserCloseParen) {
			return syntaxProblem{
				token:   previous,
				message: "Unclosed function parameter list",
				hint:    "Add ')' before the function body.",
				label:   "missing ')'",
			}
		}
	}

	if d.analysis != nil {
		if problem := d.analysis.deleteMemberBoundary(p); problem.token != nil {
			return problem
		}

		return d.analysis.expressionBoundary(p, offender, e)
	}

	return syntaxProblem{}
}
