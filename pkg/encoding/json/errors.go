package json

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

var (
	// ErrMaxDepthExceeded reports a value or document nested beyond the codec's
	// limit.
	ErrMaxDepthExceeded = errors.New("json: maximum nesting depth exceeded")

	// ErrCyclicValue reports a container that is still being encoded when it is
	// reached again at the codec's nesting limit.
	ErrCyclicValue = errors.New("json: cyclic value")
)

func maxDepthError(limit int) error {
	return runtime.Errorf(ErrMaxDepthExceeded, "limit is %d", limit)
}

// classifyDepthError adds the codec's sentinel to the standard library's own
// depth failure, which has no typed error, and keeps the original cause.
func classifyDepthError(err error, limit int) error {
	if err == nil {
		return nil
	}

	var syntaxErr *json.SyntaxError
	if errors.As(err, &syntaxErr) && strings.Contains(syntaxErr.Error(), "exceeded max depth") {
		return fmt.Errorf("%w: %w", maxDepthError(limit), err)
	}

	return err
}
