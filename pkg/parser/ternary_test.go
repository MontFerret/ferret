package parser_test

import (
	"testing"

	"github.com/antlr4-go/antlr/v4"

	parserd "github.com/MontFerret/ferret/v2/pkg/parser/diagnostics"
	"github.com/MontFerret/ferret/v2/pkg/parser/fql"
	"github.com/MontFerret/ferret/v2/pkg/source"
)

func parseTernaryExpression(t *testing.T, input string) *fql.ExpressionContext {
	t.Helper()

	// Use the production diagnostics listener so ambiguity reports for
	// valid ternary chains surface here instead of being silently ignored.
	src := source.NewAnonymous(input)
	lexer := fql.NewFqlLexer(antlr.NewInputStream(input))
	tokens := antlr.NewCommonTokenStream(lexer, antlr.TokenDefaultChannel)
	history := parserd.NewTokenHistory(20)
	errors := parserd.NewErrorHandler(src, 5)
	p := fql.NewFqlParser(parserd.NewTrackingTokenStream(tokens, history))
	p.BuildParseTrees = true
	p.RemoveErrorListeners()
	p.AddErrorListener(parserd.NewErrorListener(src, errors, history))

	program := p.Program()
	if errors.HasErrors() {
		t.Fatalf("unexpected parse errors: %v", errors.Errors().First())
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
