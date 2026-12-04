package assert

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"

	"github.com/google/go-cmp/cmp"

	"github.com/MontFerret/ferret/v2/pkg/diagnostics"
)

func Nil(actual any) error {
	if actual == nil {
		return nil
	}

	return fmt.Errorf("actual value is not nil: %v", actual)
}

func NotNil(actual any) error {
	if actual != nil {
		return nil
	}

	return fmt.Errorf("actual value is nil")
}

// Filter numeric operands at each depth while retaining cmp's structural
// comparison (including cycles) everywhere else.
var compareNumbers = cmp.FilterValues(
	func(a, b any) bool { return isNumber(a) && isNumber(b) },
	cmp.Comparer(numbersEqual),
)

func Equal(actual, expected any) error {
	if diff := cmp.Diff(expected, actual, compareNumbers); diff != "" {
		return fmt.Errorf("values differ (-want +got):\n%s", diff)
	}
	return nil
}

func Error(actual any) error {
	if actual == nil {
		return errors.New("actual value is nil")
	}

	_, ok := actual.(error)

	if !ok {
		return fmt.Errorf("actual value is not an error: %T", actual)
	}

	return nil
}

func HaveSameItems(actual, expected any) error {
	actualArr, ok := actual.([]any)
	expectedArr, valid := expected.([]any)
	if !ok || !valid {
		return fmt.Errorf("expected array operands, got %T and %T", actual, expected)
	}

	actualSize := len(actualArr)
	expectedSize := len(expectedArr)

	if actualSize != expectedSize {
		return fmt.Errorf("expected %d items, got %d", expectedSize, actualSize)
	}

	for i := 0; i < actualSize; i++ {
		if err := Equal(actualArr[i], expectedArr[i]); err != nil {
			return fmt.Errorf("actual item %d is different from expected item %d: %w", i, i, err)
		}
	}

	return nil
}

// EqualJSON compares the JSON values of both operands, including exact decimal numbers.
func EqualJSON(actual, expected any) error {
	actualJSON, err := decodedJSON(actual)
	if err != nil {
		return fmt.Errorf("actual value is not JSON-comparable: %w", err)
	}
	expectedJSON, err := decodedJSON(expected)
	if err != nil {
		return fmt.Errorf("expected value is not JSON-comparable: %w", err)
	}
	return Equal(actualJSON, expectedJSON)
}

func decodedJSON(value any) (any, error) {
	data, err := toJSONBytes(value)
	if err != nil {
		return nil, err
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	var out any
	if err := decoder.Decode(&out); err != nil {
		return nil, err
	}
	if err := decoder.Decode(new(json.RawMessage)); err != io.EOF {
		return nil, errors.New("unexpected trailing JSON data")
	}
	return out, nil
}

func toJSONBytes(value any) ([]byte, error) {
	switch v := value.(type) {
	case json.RawMessage:
		return v, nil
	case []byte:
		if json.Valid(v) {
			return v, nil
		}
		return json.Marshal(string(v))
	case string:
		if json.Valid([]byte(v)) {
			return []byte(v), nil
		}
		return json.Marshal(v)
	default:
		return json.Marshal(v)
	}
}

func DiagnosticError(a, e any) error {
	if a == nil {
		return errors.New("expected a compilation error")
	}

	if e == nil {
		return errors.New("expected a compilation error")
	}

	actual, ok := a.(*diagnostics.Diagnostic)

	if !ok || actual == nil {
		return fmt.Errorf("actual value is not diagnostics.Diagnostic: %T", a)
	}

	expected, ok := CastExpectedError(e)

	if !ok || expected == nil {
		return fmt.Errorf("expected value is not *ExpectedError: %T", e)
	}

	if expected.Kind != "" && actual.Kind != expected.Kind {
		return fmt.Errorf("expected error kind %s, got %s", expected.Kind, actual.Kind)
	}

	if expected.Message != "" && actual.Message != expected.Message {
		return fmt.Errorf("expected error message '%s', got '%s'", expected.Message, actual.Message)
	}

	if expected.Hint != "" && actual.Hint != expected.Hint {
		return fmt.Errorf("expected error hint '%s', got '%s'", expected.Hint, actual.Hint)
	}

	if expected.PrimarySpan != nil {
		matches := 0
		for _, span := range actual.Spans {
			if span.Main {
				matches++
				if span.Span != *expected.PrimarySpan {
					return fmt.Errorf("expected primary span %v, got %v", *expected.PrimarySpan, span.Span)
				}
			}
		}

		if matches != 1 {
			return fmt.Errorf("expected one primary span %v, got %d primary spans", *expected.PrimarySpan, matches)
		}
	}

	if expected.Format != "" {
		actualFormat := actual.Format()

		if !cmp.Equal(actualFormat, expected.Format) {
			return fmt.Errorf("expected error format:\n%s\ngot:\n%s\n\nDiff:\n%s", expected.Format, actualFormat, cmp.Diff(expected.Format, actualFormat))
		}
	}

	return nil
}

func DiagnosticErrors(a, e any) error {
	if a == nil {
		return errors.New("expected a multi compilation error")
	}

	if e == nil {
		return errors.New("expected a multi compilation error")
	}

	actual, ok := a.(*diagnostics.Diagnostics[*diagnostics.Diagnostic])

	if !ok || actual == nil {
		return fmt.Errorf("actual value is not diagnostics.Diagnostics[*diagnostics.Diagnostic]: %T", a)
	}

	expected, ok := CastExpectedMultiError(e)

	if !ok || expected == nil {
		return fmt.Errorf("expected value is not *ExpectedMultiError: %T", e)
	}

	if expected.Number > 0 && actual.Size() != expected.Number {
		return fmt.Errorf("expected %d errors, got %d", expected.Number, actual.Size())
	}

	if actual.Size() < len(expected.Errors) {
		return fmt.Errorf("expected at least %d errors, got %d", len(expected.Errors), actual.Size())
	}

	for i, want := range expected.Errors {
		if err := DiagnosticError(actual.Get(i), want); err != nil {
			return err
		}
	}

	return nil
}
