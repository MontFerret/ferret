package harness

import (
	"context"
	"io"
)

// Acquire reports a resource acquisition to the runtime under test. It does
// nothing unless the experiments are built with the ownx1_explicit tag, in
// which case it registers closer with the execution that ctx belongs to.
func Acquire(ctx context.Context, closer io.Closer) {
	acquired(ctx, closer)
}
