package collections

import (
	"context"
	"math"

	"github.com/MontFerret/ferret/v2/pkg/internal/invocation"
	"github.com/MontFerret/ferret/v2/pkg/internal/ownership"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

// Count returns the measured length or counts yielded values in one scan.
// It borrows the input and its values and returns no partial count on error.
// A managed VM call borrows loans even inside a private operation or an
// isolated callback. A fresh scan requires the original managed callback
// context. If a read panics, a managed cleanup fault goes to the issuing
// reporter before the panic continues.
func Count(ctx context.Context, arg runtime.Value) (runtime.Value, error) {
	return countValues(ctx, arg, false)
}

// count returns the number of values in an iterable, including map values.
// A measurable source supplies its length without traversal; computing that length
// may still perform I/O. Negative measured lengths are rejected without traversal.
// Otherwise one traversal may consume a one-shot source,
// perform I/O, or never finish for an unbounded source. An iterator the
// traversal acquires is closed; an iterator the source only lends stays open,
// and the source and its values remain borrowed. Traversal, cancellation,
// overflow and close failures are returned without a partial count.
// @param collection {Iterable} Source whose yielded values are counted.
// @return {Int} Number of yielded values, or the source's measured length.
func countFQL(ctx context.Context, arg runtime.Value) (runtime.Value, error) {
	return countValues(ctx, arg, true)
}

func countValues(ctx context.Context, arg runtime.Value, fql bool) (runtime.Value, error) {
	var (
		count runtime.Int
		err   error
	)

	scope := ctx
	ctx, managed := ownership.ManagedCursorRequest(ctx)

	switch collection := arg.(type) {
	case measuredIterable:
		count, err = collection.Length(ctx)
		if err == nil && count < 0 {
			err = runtime.Error(runtime.ErrInvalidOperation, "negative iterable length")
		}

		if err != nil {
			return runtime.ZeroInt, err
		}

		return count, nil
	case runtime.Iterable:
		visit := func(_ context.Context, _, _ runtime.Value) (runtime.Boolean, error) {
			var err error
			count, err = incrementCount(count)

			return err == nil, err
		}

		if managed {
			err = countCursor(scope, ctx, collection, visit, fql)
		} else {
			err = runtime.ForEach(ctx, collection, visit)
		}
	default:
		return runtime.ZeroInt, runtime.ArgError(runtime.TypeErrorOf(arg, runtime.TypeIterable), 0)
	}

	if err != nil {
		return runtime.ZeroInt, err
	}

	return count, nil
}

type measuredIterable interface {
	runtime.Iterable
	runtime.Measurable
}

// The managed consumer borrows even an undeclared closable iterator. Keep
// the release occurrence identifiable if FQL suppresses the operation error.
func countCursor(scope, ctx context.Context, source runtime.Iterable, visit runtime.Predicate, fql bool) (err error) {
	var cursor runtime.Cursor
	returned := false
	defer func() {
		fault := cursor.Close()
		if fault == nil {
			return
		}

		// A Go host may recover here. Only the FQL binding can defer
		// the destination of an unreturnable fault to the VM panic policy.
		if !fql {
			if !returned {
				_, report, _ := invocation.Authority(scope)
				report.Notify(fault)
			} else {
				err = ownership.Join(err, fault)
			}

			return
		}

		if payload := recover(); payload != nil {
			panic(&ownership.CursorPanic{Payload: payload, Cleanup: fault})
		}

		err = &ownership.CursorFailure{Work: err, Cleanup: fault}
	}()

	cursor, err = runtime.OpenScopedCursor(scope, ctx, source)
	if err != nil {
		return err
	}

	err = runtime.ForEachIter(ctx, cursor.Iterator(), visit)
	returned = true

	return err
}

func incrementCount(count runtime.Int) (runtime.Int, error) {
	if count == math.MaxInt64 {
		return runtime.ZeroInt, runtime.Error(runtime.ErrRange, "count exceeds runtime.Int capacity")
	}

	return count + 1, nil
}
