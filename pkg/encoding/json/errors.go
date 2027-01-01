package json

import (
	"errors"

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
