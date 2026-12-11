// Package author sketches the two return ABIs without installing a runtime.
package author

import (
	"context"

	r3b "github.com/MontFerret/ferret/v2/docs/maintainers/architecture/own-r3b/testdata/author"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

// Returned requests carry a recipe only. The resolver owns admission and execution.
type request struct {
	run r3b.Operation
}

var copiedRequest = &request{}

var _ runtime.Value = (*request)(nil)

// Request describes an operation for the experimental Value resolver.
func Request(op r3b.Operation) runtime.Value {
	return &request{run: op}
}

func (*request) String() string {
	return "<managed operation request>"
}

func (*request) Hash() uint64 {
	return 0
}

func (*request) Copy() runtime.Value {
	return copiedRequest
}

func (*request) Equal(context.Context, runtime.Value) (bool, error) {
	return false, runtime.ErrInvalidOperation
}

func (*request) Compare(context.Context, runtime.Value) (runtime.Ordering, error) {
	return runtime.Equal, runtime.ErrInvalidOperation
}

func (*request) MarshalJSON() ([]byte, error) {
	return nil, runtime.ErrInvalidOperation
}

func (*request) MarshalMsgpack() ([]byte, error) {
	return nil, runtime.ErrInvalidOperation
}
