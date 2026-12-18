package data

import (
	"hash/fnv"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

// CursorIterator is the loop state for a producer-granted cursor. Close settles
// the grant, so a borrowed cursor costs the loop nothing and a fresh one is
// released exactly once. Compiled managed loops keep their cursor in an
// independent guard and expose only a borrowed Iterator in the register.
type CursorIterator struct {
	iteratorState
	cursor runtime.Cursor
}

// NewCursorIterator wraps an opened cursor.
func NewCursorIterator(cursor runtime.Cursor) *CursorIterator {
	return &CursorIterator{
		iteratorState: newIteratorState(cursor.Iterator()),
		cursor:        cursor,
	}
}

// Close settles the cursor's private grant, if any, exactly once.
func (it *CursorIterator) Close() error {
	return it.cursor.Close()
}

// Publish transfers a fresh cursor to the enclosing owner. See runtime.Cursor.
func (it *CursorIterator) Publish() error {
	return it.cursor.Publish()
}

func (it *CursorIterator) MarshalJSON() ([]byte, error) {
	return nil, runtime.Errorf(runtime.ErrUnexpected, "iterator does not support JSON encoding")
}

func (it *CursorIterator) String() string {
	return "[Iterator]"
}

func (it *CursorIterator) Hash() uint64 {
	hasher := fnv.New64a()
	_, _ = hasher.Write([]byte("vm.iterator"))

	return hasher.Sum64()
}

func (it *CursorIterator) Copy() runtime.Value {
	return it
}
