package runtime

import (
	"context"
	"errors"
	"io"

	"github.com/MontFerret/ferret/v2/pkg/internal/ownership"
)

type (
	// Iterable represents an interface of a value that can be iterated by using an
	// iterator. Implementations that may block must observe ctx while creating it.
	Iterable interface {
		Iterate(ctx context.Context) (Iterator, error)
	}

	// Iterator represents an interface of an iterator.
	// Next must return io.EOF when the iterator is exhausted and observe ctx while
	// waiting for the next value.
	Iterator interface {
		Next(ctx context.Context) (value Value, key Value, err error)
	}
)

// ForEach traverses input once. A producer that declares its cursor grant (see
// CursorProviderOf) keeps a borrowed iterator and has a fresh one settled by
// the traversal with exactly one release attempt on every exit, including
// panics. Traversal and release errors are joined. As in OpenCursor, a
// managed VM call passes only the isolated request to the producer and
// predicate. Explicit cursor admission requires OpenScopedCursor.
func ForEach(ctx context.Context, input Iterable, predicate Predicate) (err error) {
	provider, declared := CursorProviderOf(input)
	if !declared {
		return forEachUndeclared(ownership.CursorRequest(ctx), input, predicate)
	}

	cursor, request, err := openImplicitCursor(ctx, provider)
	if err != nil {
		return err
	}

	defer func() {
		if closeErr := cursor.Close(); closeErr != nil {
			err = errors.Join(err, closeErr)
		}
	}()

	return forEachIter(request, cursor.Iterator(), predicate)
}

// forEachUndeclared keeps the alpha rule for producers without a cursor
// declaration: a closable iterator is released once by the traversal. The
// atomic ownership activation (Task 2.7e) removes this branch; afterwards an
// undeclared iterator is a loan, as OpenCursor already treats it.
func forEachUndeclared(ctx context.Context, input Iterable, predicate Predicate) (err error) {
	iter, err := input.Iterate(ctx)
	if err != nil {
		return err
	}

	if closer, ok := iter.(io.Closer); ok {
		defer func() {
			if closeErr := ownership.AttemptRelease(closer.Close); closeErr != nil {
				err = errors.Join(err, closeErr)
			}
		}()
	}

	return forEachIter(ctx, iter, predicate)
}

// ForEachIter borrows iter and passes the traversal request to each callback.
func ForEachIter(ctx context.Context, iter Iterator, predicate Predicate) error {
	return forEachIter(ownership.CursorRequest(ctx), iter, predicate)
}

func forEachIter(ctx context.Context, iter Iterator, predicate Predicate) error {
	for {
		val, key, err := iter.Next(ctx)
		if err != nil {
			if IsIteratorEOF(err) {
				return nil
			}

			return err
		}

		res, err := predicate(ctx, val, key)
		if err != nil {
			return err
		}

		if !res {
			return nil
		}
	}
}

// IsIteratorEOF reports ordinary exhaustion. A wrapped or joined error counts
// only when every underlying cause is io.EOF; errors.Is alone would discard a
// failure joined with normal exhaustion. Every iterator consumer must use this
// check so ordinary and timed iteration agree.
func IsIteratorEOF(err error) bool {
	// Successful reads dominate; keep them to one comparison.
	if err == nil {
		return false
	}

	if err == io.EOF {
		return true
	}

	switch cause := err.(type) {
	case interface{ Unwrap() []error }:
		children := cause.Unwrap()
		if len(children) == 0 {
			return false
		}

		for _, child := range children {
			if !IsIteratorEOF(child) {
				return false
			}
		}

		return true
	case interface{ Unwrap() error }:
		return IsIteratorEOF(cause.Unwrap())
	default:
		return errors.Is(err, io.EOF)
	}
}
