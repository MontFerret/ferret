package sdk

import (
	"context"
	"fmt"
	"io"

	"github.com/MontFerret/ferret/v2/pkg/internal/cleanup"
	"github.com/MontFerret/ferret/v2/pkg/internal/ownership"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

// decodeCursor is the decoder's traversal handle. A producer that declares its
// cursor grant is honored: a borrowed cursor is never released and a fresh one
// is settled exactly once. An undeclared closable iterator keeps the alpha rule
// of being released by the decoder until the ownership activation in Task 2.7e.
type decodeCursor struct {
	iterator runtime.Iterator
	legacy   io.Closer
	cursor   runtime.Cursor
}

func openDecodeCursor(ctx context.Context, iterable runtime.Iterable) (decodeCursor, error) {
	if _, declared := runtime.CursorProviderOf(iterable); declared {
		cursor, err := runtime.OpenCursor(ctx, iterable)
		if err != nil {
			return decodeCursor{}, err
		}

		return decodeCursor{iterator: cursor.Iterator(), cursor: cursor}, nil
	}

	iterator, err := iterable.Iterate(ctx)
	if err != nil {
		return decodeCursor{}, err
	}

	closer, _ := iterator.(io.Closer)

	return decodeCursor{iterator: iterator, legacy: closer}, nil
}

// settle ends the traversal with its single release attempt. A traversal that
// returned joins the release failure after primary. While a panic unwinds
// through the decoder nothing can be returned, so the failure goes to the
// execution boundary the decode context belongs to and the panic continues.
func (c *decodeCursor) settle(state *decodeState, returned bool, primary error) error {
	closeErr := c.closeAt(&state.path)
	if !returned {
		cleanup.Unwinding(state.ctx, closeErr)

		return primary
	}

	return joinDecodeErrors(primary, closeErr, &state.path)
}

// closeAt performs the single release attempt and attributes its failure.
func (c *decodeCursor) closeAt(path *conversionPath) error {
	var err error
	if c.legacy != nil {
		// The obligation is consumed before the release runs, and a release
		// that panics is a cleanup failure of this traversal.
		legacy := c.legacy
		c.legacy = nil
		err = ownership.AttemptRelease(legacy.Close)
	} else {
		err = c.cursor.Close()
	}

	if err == nil {
		return nil
	}

	return newDecodeError(
		path.String(),
		DecodeErrorKindSource,
		fmt.Errorf("close iterator: %w", err),
		false,
	)
}
