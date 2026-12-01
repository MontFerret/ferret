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

func TestEvaluateExpressionSyntaxDiagnostics(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ text, want string }{
		{"`a\\", "line 1:3 Incomplete escape sequence in template literal"},
		{"`é😀\\", "line 1:4 Incomplete escape sequence in template literal"},
		{"`a\r\n😀\\", "line 2:2 Incomplete escape sequence in template literal"},
		{"`abc", "line 1:5 Unclosed string literal"},
		{"F(1,", "line 1:5 Unclosed function call"},
		{"(missing +", "line 1:11 Expected right-hand expression after '+'"},
		{"]", "line 1:1 Unexpected token ']'"},
		{"(1 " + strings.Repeat("x", 64<<10) + ")", "line 1:4 Unexpected token '" + strings.Repeat("x", 32) + "…'"},
		{"[1 2, 3 4]", "line 1:3 Expected ',' between array items\nline 1:8 Expected ',' between array items"},
	} {
		value, err := evaluateExpression(t.Context(), tc.text, evalScope{})
		if value != nil || err == nil {
			t.Fatalf("%.32q: value %v, error %v", tc.text, value, err)
		}
		msg := err.Error()
		if msg != tc.want {
			t.Errorf("%.32q: got %.550q, want %q", tc.text, msg, tc.want)
		}
	}
}

func TestEvaluateIncompleteTrailingInput(t *testing.T) {
	for _, expression := range []string{"1 2", "missing +", "F(1"} {
		value, err := evaluateExpression(t.Context(), expression, evalScope{})
		if value != nil || !errors.Is(err, runtime.ErrInvalidArgument) {
			t.Errorf("%q: value %v, error %v", expression, value, err)
		}
	}
}
