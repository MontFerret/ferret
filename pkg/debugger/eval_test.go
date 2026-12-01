package debugger

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/MontFerret/ferret/v2/pkg/parser"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/vm"
)

func TestEvaluateDebugDurationExpression(t *testing.T) {
	t.Parallel()

	value, err := evaluateExpression(context.Background(), `1s + 500ms`, evalScope{
		params: runtime.NewParams(),
		values: vm.NewDebugValueAccess(),
	})
	if err != nil {
		t.Fatal(err)
	}

	if value != runtime.NewDuration(1500*time.Millisecond) {
		t.Fatalf("duration expression = %v (%T)", value, value)
	}

	value, err = evaluateExpression(context.Background(), `-500ms`, evalScope{
		params: runtime.NewParams(),
		values: vm.NewDebugValueAccess(),
	})
	if err != nil || value != runtime.NewDuration(-500*time.Millisecond) {
		t.Fatalf("negative duration expression = %v (%T), %v", value, value, err)
	}

	_, err = evaluateExpression(context.Background(), `1s + 1`, evalScope{
		params: runtime.NewParams(),
		values: vm.NewDebugValueAccess(),
	})
	if !errors.Is(err, runtime.ErrInvalidOperation) {
		t.Fatalf("strict duration arithmetic error = %v, want ErrInvalidOperation", err)
	}
	const arithmeticExpected = "invalid operation: operator '+' cannot be applied to Duration and Int"
	if err.Error() != arithmeticExpected {
		t.Fatalf("strict duration arithmetic error = %v, want %q", err, arithmeticExpected)
	}

	value, err = evaluateExpression(context.Background(), `1s == "1s"`, evalScope{
		params: runtime.NewParams(),
		values: vm.NewDebugValueAccess(),
	})
	if err != nil || value != runtime.False {
		t.Fatalf("strict duration equality = %v (%T), %v", value, value, err)
	}

	_, err = evaluateExpression(context.Background(), `1s < "2s"`, evalScope{
		params: runtime.NewParams(),
		values: vm.NewDebugValueAccess(),
	})
	if !errors.Is(err, runtime.ErrInvalidOperation) {
		t.Fatalf("strict duration comparison error = %v, want ErrInvalidOperation", err)
	}
	const expected = "invalid operation: operator '<' cannot be applied to Duration and String"
	if err.Error() != expected {
		t.Fatalf("strict duration comparison error = %v, want %q", err, expected)
	}
}

type hostileDebugEvalValue struct{}

func (hostileDebugEvalValue) String() string      { panic("String called") }
func (hostileDebugEvalValue) Hash() uint64        { panic("Hash called") }
func (hostileDebugEvalValue) Copy() runtime.Value { panic("Copy called") }
func (hostileDebugEvalValue) Type() runtime.Type  { panic("Type called") }

func TestEvaluateDebugExpressionParsesFerretStringEscapes(t *testing.T) {
	value, err := evaluateExpression(context.Background(), `'a\n\t\\b'`, evalScope{
		params: runtime.NewParams(),
		values: vm.NewDebugValueAccess(),
	})
	if err != nil {
		t.Fatal(err)
	}

	if got, want := value, runtime.NewString("a\n\t\\\\b"); got != want {
		t.Fatalf("unexpected string value: got %q, want %q", got, want)
	}
}

func TestEvaluateDebugCoalesceExpression(t *testing.T) {
	scope := evalScope{
		locals: map[string]runtime.Value{
			"none":     runtime.None,
			"present":  runtime.ZeroInt,
			"fallback": runtime.NewInt(42),
		},
		params: runtime.NewParams(),
		values: vm.NewDebugValueAccess(),
	}

	value, err := evaluateExpression(context.Background(), "present ?? missing", scope)
	if err != nil {
		t.Fatal(err)
	}

	if value != runtime.ZeroInt {
		t.Fatalf("present expression = %v (%T), want zero", value, value)
	}

	value, err = evaluateExpression(context.Background(), "none ?? none ?? fallback", scope)
	if err != nil {
		t.Fatal(err)
	}

	if value != runtime.NewInt(42) {
		t.Fatalf("fallback expression = %v (%T), want 42", value, value)
	}
}

func TestEvaluateDebugExpressionRejectsOpaqueValuesWithoutCallingHostMethods(t *testing.T) {
	_, err := evaluateExpression(
		context.Background(),
		"opaque AND true",
		evalScope{
			locals: map[string]runtime.Value{"opaque": hostileDebugEvalValue{}},
			params: runtime.NewParams(),
			values: vm.NewDebugValueAccess(),
		},
	)
	if err == nil {
		t.Fatal("expected opaque value to be rejected")
	}
}

func TestUnsupportedDebugExpressionIncludesParsedText(t *testing.T) {
	p := parser.New("[1]")
	err := unsupportedDebugExpression(p.Expression())

	if !errors.Is(err, runtime.ErrInvalidOperation) {
		t.Fatalf("expected invalid operation, got %v", err)
	}
	if !strings.Contains(err.Error(), "[1]") {
		t.Fatalf("expected expression text in error, got %v", err)
	}
}

func TestUnsupportedDebugExpressionHandlesValuesWithoutText(t *testing.T) {
	const want = "invalid operation: expression is not supported by the safe debugger evaluator"

	for _, value := range []any{nil, struct{}{}} {
		err := unsupportedDebugExpression(value)

		if !errors.Is(err, runtime.ErrInvalidOperation) {
			t.Fatalf("expected invalid operation for %#v, got %v", value, err)
		}
		if err.Error() != want {
			t.Fatalf("unexpected error for %#v: got %q, want %q", value, err, want)
		}
	}
}

func TestEvaluateDebugExpressionRejectsExecutionAndCollectionExpressions(t *testing.T) {
	for _, expression := range []string{
		"LENGTH([1])",
		"[1, 2]",
		"FOR item IN [1] RETURN item",
	} {
		t.Run(expression, func(t *testing.T) {
			_, err := evaluateExpression(context.Background(), expression, evalScope{
				params: runtime.NewParams(),
				values: vm.NewDebugValueAccess(),
			})
			if err == nil {
				t.Fatal("expected unsupported expression error")
			}
			if strings.TrimSpace(err.Error()) == "" {
				t.Fatal("expected clear evaluator rejection")
			}
		})
	}
}

// The evaluator's listener receives the lexer's report as well as the
// parser's, so a dangling template escape names its cause.
func TestEvaluateDebugExpressionReportsLexicalFailure(t *testing.T) {
	t.Parallel()

	_, err := evaluateExpression(context.Background(), "`a\\", evalScope{
		params: runtime.NewParams(),
		values: vm.NewDebugValueAccess(),
	})
	if err == nil || !strings.HasPrefix(err.Error(), "line 1:3 token recognition error at: '\\'\n") {
		t.Fatalf("lexical failure = %v", err)
	}
}
