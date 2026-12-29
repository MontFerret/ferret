package own

import (
	"context"
	"io"
)

// Typed is the comparison control for OWN.X2's typed producers (X2T). The
// authority reaches the producer as a typed argument instead of through the
// context, which is what a parallel acquiring interface (GetStep, NextStep,
// QueryStep, a typed native) would pass. It shares every other mechanism with
// the context candidates, so a benchmark difference isolates the lookup.
type Typed struct {
	c *authority
}

// Typed returns the execution's authority as a typed handle.
func (e Execution) Typed() Typed {
	return Typed{c: e.c}
}

// AcquireTyped is AcquireGrant without the context lookup.
func AcquireTyped[T io.Closer](t Typed, ctx context.Context, open func(context.Context) (T, error)) (T, Grant, error) {
	return acquire(t.c, ctx, open)
}

// Enter marks the acceptance sequence without a context lookup.
func (t Typed) Enter() Bracket {
	return enter(t.c)
}
