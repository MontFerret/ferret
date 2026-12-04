package exec

import (
	"errors"
	"fmt"
	"strings"

	"github.com/MontFerret/ferret/v2/pkg/vm"
	"github.com/MontFerret/ferret/v2/test/spec/assert"
)

func IsRuntimeError(actual, expected any) error {
	err, ok := actual.(error)
	if !ok || err == nil {
		return errors.New("expected error, got nothing")
	}

	var rtErr *vm.RuntimeError
	if !errors.As(err, &rtErr) || rtErr == nil || rtErr.Diagnostic == nil {
		return errors.New("expected a VM runtime error")
	}

	switch ex := expected.(type) {
	case *ExpectedRuntimeError:
		if ex == nil {
			return errors.New("nil runtime error expectation")
		}
		if ex.Kind != "" && rtErr.Kind != ex.Kind {
			return fmt.Errorf("expected runtime error kind %s, got %s", ex.Kind, rtErr.Kind)
		}

		if ex.Message != "" && rtErr.Message != ex.Message {
			return fmt.Errorf("expected runtime error message '%s', got '%s'", ex.Message, rtErr.Message)
		}

		if ex.Note != "" && rtErr.Note != ex.Note {
			return fmt.Errorf("expected runtime error note %q, got %q", ex.Note, rtErr.Note)
		}

		formatted := rtErr.Format()

		if ex.Format != "" && formatted != ex.Format {
			return fmt.Errorf("unexpected runtime error format\nexpected:\n%s\nactual:\n%s", ex.Format, formatted)
		}

		for _, needle := range ex.Contains {
			if !strings.Contains(formatted, needle) {
				return fmt.Errorf("expected formatted error to contain '%s'", needle)
			}
		}

		for _, needle := range ex.NotContains {
			if strings.Contains(formatted, needle) {
				return fmt.Errorf("expected formatted error to not contain '%s'", needle)
			}
		}
	case error:
		return assert.ErrorIs(err, ex)
	case string:
		return assert.ErrorMessage(rtErr, ex)
	default:
		return fmt.Errorf("unsupported runtime error expectation %T", expected)
	}

	return nil
}
