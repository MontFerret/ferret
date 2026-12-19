package parser_test

import (
	"strings"
	"testing"
)

func TestTernaryExpressionIsRightAssociative(t *testing.T) {
	expr := parseExpression(t, "RETURN a ? b : c ? d : e")
	if expr.GetTernaryOperator() == nil {
		t.Fatal("expected ternary expression at the root")
	}

	if got := expr.GetCondition().GetText(); got != "a" {
		t.Fatalf("unexpected root condition: got %q, want %q", got, "a")
	}

	if got := expr.GetOnTrue().GetText(); got != "b" {
		t.Fatalf("unexpected root true branch: got %q, want %q", got, "b")
	}

	onFalse := expressionContext(t, expr.GetOnFalse())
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
	expr := parseExpression(t, "RETURN a ? : b ? : c")
	if expr.GetTernaryOperator() == nil {
		t.Fatal("expected ternary expression at the root")
	}

	if got := expr.GetCondition().GetText(); got != "a" {
		t.Fatalf("unexpected root condition: got %q, want %q", got, "a")
	}

	onFalse := expressionContext(t, expr.GetOnFalse())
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

// An unfinished chain also gets a misleading first diagnostic at the valid
// second '?', before the accurate one below; that extra diagnostic is
// shared with unfinished ?? chains and left for a follow-up. Pin the
// accurate diagnostic so the follow-up has something to check against.
func TestTernaryUnfinishedChainDiagnostics(t *testing.T) {
	for _, tc := range []struct {
		input, want string
	}{
		{"RETURN 1 ? 2 : 3 ? 4 :", "Expected expression after ':' in ternary operator"},
		{"RETURN 1 ? 2 : 3 ?", "Expected expression after '?' in ternary operator"},
		{"RETURN 1 ? 2 : 3 ? 4", "Hint: Expected ':'."},
		{"LET x = 1 ? 2 : 3 ? 4 RETURN x", "Expected ':' before 'RETURN'"},
	} {
		t.Run(tc.input, func(t *testing.T) {
			_, errors := parseQueryPayloadProgram(tc.input)
			if !errors.HasErrors() {
				t.Fatalf("expected parse errors for %q", tc.input)
			}

			if got := errors.Errors().Format(); !strings.Contains(got, tc.want) {
				t.Fatalf("diagnostics for %q:\n%s\nwant substring %q", tc.input, got, tc.want)
			}
		})
	}
}
