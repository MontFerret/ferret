package vm

import (
	"context"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/vm/internal/data"
)

// openLoopIterator is the legacy dispatch for default and retained runs and
// for unpaired iteration. It uses runtime.CursorProviderOf, so a
// wrapper around an undeclared source stays undeclared. A producer that
// declares a borrowed cursor lends it, and the loop owns nothing. Every other
// source keeps the alpha contract until the ownership activation in Task 2.7e:
// the closable result of Iterate becomes a loop-owned cursor.
func openLoopIterator(ctx context.Context, iterable runtime.Iterable) (data.IteratorState, error) {
	if provider, ok := runtime.CursorProviderOf(iterable); ok {
		grant, err := provider.CursorGrant(ctx)
		if err != nil {
			return nil, err
		}

		if iter, ok := grant.Borrowed(); ok {
			return data.NewIterator(iter), nil
		}

		if !grant.Fresh() {
			return nil, runtime.ErrInvalidAcquisition
		}
	}

	iterator, err := iterable.Iterate(ctx)
	if err != nil {
		return nil, err
	}

	return data.WrapIterator(iterator), nil
}
