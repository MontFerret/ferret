package codecutil

import (
	"context"
	"io"
	"reflect"

	"github.com/MontFerret/ferret/v2/pkg/internal/cleanup"
	"github.com/MontFerret/ferret/v2/pkg/internal/ownership"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

// Iterator is the encoder's traversal handle. Under explicit traversal it holds
// the producer's cursor grant: a borrowed cursor is never released and a fresh
// one is settled exactly once at encoder exit. The legacy operation owns only a
// distinct iterator acquired for encoding, recognized by identity, until the
// ownership activation in Task 2.7e removes that rule.
type Iterator struct {
	runtime.Iterator
	closer  io.Closer
	cursor  runtime.Cursor
	granted bool
}

// OpenIterator resolves the source's cursor for this operation. Explicit
// traversal takes admission authority from the operation's issued context and
// passes the visitor context to the producer, so a host that replaces the
// visitor context keeps its presentation values without gaining authority. The
// operation's context alone decides the budget, cancellation and revocation of
// a fresh cursor, whatever the visitor context reports.
func (op *Operation) OpenIterator(ctx context.Context, source runtime.Iterable) (Iterator, error) {
	if op.explicit {
		cursor, err := runtime.OpenScopedCursor(op.ctx, ctx, source)
		if err != nil {
			return Iterator{}, err
		}

		return Iterator{Iterator: cursor.Iterator(), cursor: cursor, granted: true}, nil
	}

	return NewIterator(ctx, source)
}

// NewIterator acquires an iterator without taking ownership of the source.
func NewIterator(ctx context.Context, source runtime.Iterable) (Iterator, error) {
	iter, err := source.Iterate(ctx)
	if err != nil {
		return Iterator{}, err
	}

	handle := Iterator{Iterator: iter}
	if closer, ok := iter.(io.Closer); ok && !handle.borrows(source) {
		handle.closer = closer
	}

	return handle, nil
}

// SettleIterator ends a traversal with its single release attempt. A
// traversal that returned joins the release failure after *err. While a panic
// unwinds through the encoder nothing can be returned, so the failure goes to
// the execution boundary of the operation's own context. The visitor context
// is not used: a hook may have replaced it with one that carries no route.
func (op *Operation) SettleIterator(iter *Iterator, returned bool, err *error) {
	cleanup.Settle(op.ctx, returned, err, iter.Close())
}

// Close releases an owned iterator once. Codecs call it after child encoding and
// join cleanup failures before running the parent's post-hooks.
func (iter *Iterator) Close() error {
	if iter.granted {
		return iter.cursor.Close()
	}

	closer := iter.closer
	iter.closer = nil
	if closer == nil {
		return nil
	}

	return ownership.AttemptRelease(closer.Close)
}

func (iter *Iterator) borrows(source runtime.Iterable) bool {
	if resource, ok := iter.Iterator.(runtime.Resource); ok {
		if owner, ok := source.(runtime.Resource); ok {
			iteratorKey, iteratorOK := ownership.IdentityOf(resource)
			sourceKey, sourceOK := ownership.IdentityOf(owner)

			return iteratorOK && sourceOK && iteratorKey == sourceKey
		}
	}

	if _, ok := source.(io.Closer); !ok {
		return false
	}

	// Pointers compare safely against any dynamic type. Checking their kind
	// avoids the general value-comparability check on this common path.
	if reflect.TypeOf(source).Kind() == reflect.Pointer {
		return any(source) == any(iter.Iterator)
	}

	// Value.Comparable also checks interface fields; Type.Comparable alone can
	// still allow a comparison that panics on a dynamically non-comparable field.
	return reflect.ValueOf(source).Comparable() && reflect.ValueOf(iter.Iterator).Comparable() && any(source) == any(iter.Iterator)
}
