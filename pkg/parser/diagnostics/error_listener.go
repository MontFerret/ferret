package diagnostics

import (
	"slices"

	"github.com/antlr4-go/antlr/v4"

	"github.com/MontFerret/ferret/v2/pkg/parser/fql"
	"github.com/MontFerret/ferret/v2/pkg/source"

	"github.com/MontFerret/ferret/v2/pkg/diagnostics"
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

			if rule == "expression" && !exact && d.isCoalesceAmbiguity(recognizer, startIndex, stopIndex) {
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

func (d *ErrorListener) SyntaxError(recognizer antlr.Recognizer, offendingSymbol interface{}, line, column int, msg string, e antlr.RecognitionException) {
	if lexer, ok := recognizer.(*antlr.BaseLexer); ok {
		d.lexicalError(lexer)

		return
	}

	if d.handler.errors.Size() >= d.handler.threshold {
		return
	}

	msg = boundedReport(msg)
	offending, _ := offendingSymbol.(antlr.Token)
	p, _ := recognizer.(antlr.Parser)
	if p != nil && (p.GetTokenStream() == nil || p.GetCurrentToken() == nil || p.GetParserRuleContext() == nil) {
		p = nil
	}

	if p != nil {
		if d.analysis == nil {
			d.analysis = newSyntaxAnalysis(p.GetTokenStream())
		}

		if d.analysis != nil && offending != nil && p.GetCurrentToken() == offending {
			for _, v := range d.analysis.verified {
				if v.Contains(offending.GetTokenIndex()) {
					return
				}
			}
		}

		if d.suffix.explains(p, offending) || d.isRecoveredDeclaration(p, offending, e) || d.recoveredOperator(p) {
			return
		}

		d.previous = recoveryEvent{offender: offending}
		if _, ok := e.(*antlr.NoViableAltException); ok {
			d.previous.predictionStart = p.GetCurrentToken()
		} else if e == nil && isExtraneous(msg) {
			d.previous.deletedFrom = p.GetParserRuleContext()
		}
	}

	d.reportSyntaxError(msg, offending, p, e)
}

func (d *ErrorListener) addSyntaxError(err *diagnostics.Diagnostic) {
	if d.escapeEnd != 0 && explainsTemplateRepair(d.escapeEnd, err) {
		return
	}

	// The same localized repair can surface during prediction and inline recovery.
	// Distinct corrections at one position have different labels or messages.
	for _, other := range d.handler.Errors().Errors() {
		if err.Kind == other.Kind && err.Message == other.Message && err.Hint == other.Hint && err.Note == other.Note && slices.Equal(err.Spans, other.Spans) {
			return
		}
	}

	d.handler.Add(err)
}

func (d *ErrorListener) reportSyntaxError(msg string, offending antlr.Token, p antlr.Parser, e antlr.RecognitionException) {
	span := spanFromTokenSafe(offending, d.src)

	// Matchers classify the recognition report itself. A report that remains
	// unclassified is published in terms of its offender instead.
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
				d.addSyntaxError(err)

				return
			}
		}

		if problem := d.matchRecognition(p, offending, e); problem.token != nil {
			problem.apply(d.src, err)
			d.addSyntaxError(err)

			return
		}

		if d.analysis != nil {
			if literal := d.analysis.matchLiteral(msg, p.GetParserRuleContext(), offending.GetTokenIndex()); len(literal.problems) > 0 {
				// Preserve the callback when its entry could not be classified.
				keep := slices.ContainsFunc(literal.unresolved, func(r antlr.Interval) bool { return r.Contains(offending.GetTokenIndex()) })
				if keep {
					unclassifiedProblem(msg, offending, p, e).apply(d.src, err)
				}

				for _, problem := range literal.problems {
					if d.handler.errors.Size() >= d.handler.threshold {
						return
					}

					if keep && problem.token.GetTokenIndex() >= offending.GetTokenIndex() {
						d.addSyntaxError(err)
						keep = false
					}

					issue := *err
					problem.apply(d.src, &issue)
					d.addSyntaxError(&issue)
				}

				if keep {
					d.addSyntaxError(err)
				}

				return
			}
		}
	}

	classified := false
	if node := analyzedTokenNode(d.history, offending, p); node != nil {
		classified = d.analysis != nil && p != nil && d.matchArrayOperatorErrors(err, node, offending, p) ||
			analyzeSyntaxError(d.src, err, node, p, d.analysis)
	}

	if !classified {
		unclassifiedProblem(msg, offending, p, e).apply(d.src, err)
	}

	d.addSyntaxError(err)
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

// Trivia does not consume the lookbehind budget for a parser decision.
func recoveryWindowStart(stream antlr.TokenStream, start, end int) int {
	if end-start <= recoveryWindow {
		return start
	}

	i := end
	for left := recoveryWindow; i > start && left > 0; {
		i--
		if stream.Get(i).GetChannel() == antlr.TokenDefaultChannel {
			left--
		}
	}

	return i
}

func analyzedTokenNode(history *TokenHistory, offending antlr.Token, p antlr.Parser) *TokenNode {
	var node *TokenNode
	if history != nil {
		node = cloneTokenChain(history.Last())
	} else if p != nil {
		stream := p.GetTokenStream()
		end := stream.Index()
		buffered := NewTokenHistory(recoveryWindow)
		for i := recoveryWindowStart(stream, 0, end); i < end; i++ {
			if token := stream.Get(i); token.GetChannel() == antlr.TokenDefaultChannel {
				buffered.Add(token)
			}
		}

		node = buffered.Last()
	}

	if node == nil {
		if offending == nil {
			return nil
		}

		return &TokenNode{token: offending}
	}

	if offending == nil || sameToken(node.token, offending) {
		return node
	}

	offendingNode := &TokenNode{token: offending, prev: node}
	node.next = offendingNode

	return node
}

func cloneTokenChain(head *TokenNode) *TokenNode {
	if head == nil {
		return nil
	}

	clonedHead := &TokenNode{token: head.token}
	clonedPrev := clonedHead

	for curr := head.Prev(); curr != nil; curr = curr.Prev() {
		cloned := &TokenNode{token: curr.token}
		clonedPrev.prev = cloned
		cloned.next = clonedPrev
		clonedPrev = cloned
	}

	return clonedHead
}

func sameToken(a, b antlr.Token) bool {
	if a == nil || b == nil {
		return a == b
	}

	return a.GetTokenType() == b.GetTokenType() &&
		a.GetStart() == b.GetStart() &&
		a.GetStop() == b.GetStop()
}
