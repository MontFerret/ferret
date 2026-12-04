package assert

import (
	"errors"
	"fmt"

	"github.com/MontFerret/ferret/v2/pkg/diagnostics"
	"github.com/MontFerret/ferret/v2/pkg/source"
)

type (
	ExpectedError struct {
		PrimarySpan *source.Span
		Message     string
		Kind        diagnostics.Kind
		Hint        string
		Format      string
	}

	ExpectedMultiError struct {
		Errors []*ExpectedError
		Number int
	}
)

func CastExpectedError(err any) (*ExpectedError, bool) {
	switch e := err.(type) {
	case ExpectedError:
		return &e, true
	case *ExpectedError:
		return e, true
	default:
		return nil, false
	}
}

func CastExpectedMultiError(err any) (*ExpectedMultiError, bool) {
	switch e := err.(type) {
	case ExpectedMultiError:
		return &e, true
	case *ExpectedMultiError:
		return e, true
	default:
		return nil, false
	}
}

// ErrorIs checks the identity or category of an error, including wrapped causes.
func ErrorIs(actual, expected any) error {
	err, ok := actual.(error)
	target, valid := expected.(error)
	if !ok || err == nil || !valid || target == nil || !errors.Is(err, target) {
		return fmt.Errorf("expected error matching %v, got %v", expected, actual)
	}
	return nil
}

// ErrorMessage checks the complete string returned by Error.
func ErrorMessage(actual, expected any) error {
	err, ok := actual.(error)
	message, valid := expected.(string)
	if !ok || err == nil || !valid || err.Error() != message {
		return fmt.Errorf("expected error message %q, got %v", expected, actual)
	}
	return nil
}
