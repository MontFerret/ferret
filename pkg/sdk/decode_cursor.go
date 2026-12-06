package sdk

import (
	"context"
	"fmt"
	"io"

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

// closeAt performs the single release attempt and attributes its failure.
func (c *decodeCursor) closeAt(path *conversionPath) error {
	var err error
	if c.legacy != nil {
		err = c.legacy.Close()
		c.legacy = nil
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
