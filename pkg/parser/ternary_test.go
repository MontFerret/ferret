package parser_test

import (
	"testing"

	"github.com/antlr4-go/antlr/v4"

	"github.com/MontFerret/ferret/v2/pkg/parser"
	"github.com/MontFerret/ferret/v2/pkg/parser/fql"
)

type ternaryErrorListener struct {
	*antlr.DefaultErrorListener
	messages []string
}

func (l *ternaryErrorListener) SyntaxError(_ antlr.Recognizer, _ interface{}, _, _ int, msg string, _ antlr.RecognitionException) {
	l.messages = append(l.messages, msg)
}

func parseTernaryExpression(t *testing.T, input string) *fql.ExpressionContext {
	t.Helper()

	p := parser.New(input)
	listener := &ternaryErrorListener{DefaultErrorListener: antlr.NewDefaultErrorListener()}
	p.RemoveErrorListeners()
	p.AddErrorListener(listener)

	program := p.Program()
	if len(listener.messages) > 0 {
		t.Fatalf("unexpected parse errors: %v", listener.messages)
	}

	return mustFindFirst[*fql.ExpressionContext](t, program)
}

func TestTernaryExpressionIsRightAssociative(t *testing.T) {
	expr := parseTernaryExpression(t, "RETURN a ? b : c ? d : e")
	if expr.GetTernaryOperator() == nil {
		t.Fatal("expected ternary expression at the root")
	}

	if got := expr.GetCondition().GetText(); got != "a" {
		t.Fatalf("unexpected root condition: got %q, want %q", got, "a")
	}

	if got := expr.GetOnTrue().GetText(); got != "b" {
		t.Fatalf("unexpected root true branch: got %q, want %q", got, "b")
	}

	onFalse := coalesceExpressionContext(t, expr.GetOnFalse())
	if onFalse.GetTernaryOperator() == nil {
		t.Fatal("expected ternary expression in the false branch")
	}

	if got := onFalse.GetCondition().GetText(); got != "c" {
		t.Fatalf("unexpected nested condition: got %q, want %q", got, "c")
	}

	if got := onFalse.GetOnTrue().GetText(); got != "d" {
		t.Fatalf("unexpected nested true branch: got %q, want %q", got, "d")
	}

	if got := onFalse.GetOnFalse().GetText(); got != "e" {
		t.Fatalf("unexpected nested false branch: got %q, want %q", got, "e")
	}
}

func TestTernaryElvisChainIsRightAssociative(t *testing.T) {
	expr := parseTernaryExpression(t, "RETURN a ? : b ? : c")
	if expr.GetTernaryOperator() == nil {
		t.Fatal("expected ternary expression at the root")
	}

	if got := expr.GetCondition().GetText(); got != "a" {
		t.Fatalf("unexpected root condition: got %q, want %q", got, "a")
	}

	onFalse := coalesceExpressionContext(t, expr.GetOnFalse())
	if onFalse.GetTernaryOperator() == nil {
		t.Fatal("expected ternary expression in the false branch")
	}

	if got := onFalse.GetCondition().GetText(); got != "b" {
		t.Fatalf("unexpected nested condition: got %q, want %q", got, "b")
	}

	if got := onFalse.GetOnFalse().GetText(); got != "c" {
		t.Fatalf("unexpected nested false branch: got %q, want %q", got, "c")
	}
}
