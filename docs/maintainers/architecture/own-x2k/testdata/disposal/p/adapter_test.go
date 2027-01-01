package partner

import (
	"context"
	"errors"

	r "github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/vm"
)

const tree = "P"

var baseline = expectation{order: "ABC", isB: true, typed: "payload+stack"}

func register(_ context.Context, res *vm.Result, d *closer) error {
	res.AdoptCloser(d)

	return nil // P's method has no error return.
}

func typedStatus(err, payload error) string {
	var fault *r.CleanupPanic
	if !errors.As(err, &fault) || fault == nil {
		return "missing typed panic"
	}

	if fault.Payload != payload {
		return "wrong payload"
	}

	if len(fault.Stack) == 0 {
		return "empty stack"
	}

	return "payload+stack"
}
