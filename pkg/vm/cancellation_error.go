package vm

import (
	"context"

	"github.com/MontFerret/ferret/v2/pkg/internal/cleanup"
)

func isExecutionCancellation(err error) bool {
	return cleanup.WorkIs(err, context.Canceled) || cleanup.WorkIs(err, context.DeadlineExceeded)
}

func withCancellationCause(ctx context.Context, err error) error {
	if cause := context.Cause(ctx); cause != nil && !cleanup.WorkIs(err, cause) {
		return cleanup.WithWorkCause(err, cause)
	}
	return err
}
