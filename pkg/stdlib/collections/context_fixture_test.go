package collections_test

import "github.com/MontFerret/ferret/v2/pkg/runtime"

// Host fixtures use the original context so this observes only wrapper polling.
type doneCountingContext struct {
	runtime.CallContext
	doneCalls int
}

func (c *doneCountingContext) Done() <-chan struct{} {
	c.doneCalls++

	return c.CallContext.Done()
}
