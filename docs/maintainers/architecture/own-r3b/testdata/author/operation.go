// Package author is the external Go surface exercised by the research overlay.
package author

import (
	"context"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

type (
	Product struct {
		Value runtime.Value
		Grant *runtime.Acquisition
	}
	Factory func(context.Context) (Product, error)
	Scope   interface {
		Open(Factory) (Product, error)
		Publish(*runtime.Acquisition) error
		Settle(*runtime.Acquisition) error
	}
	Operation func(context.Context, Scope) (runtime.Value, error)
	Outcome   struct {
		Value runtime.Value
		Run   Operation
	}
)

// Fresh publishes before exposing the view to another consumer.
func Fresh(factory Factory) Outcome {
	return Outcome{Run: func(_ context.Context, s Scope) (runtime.Value, error) {
		p, err := s.Open(factory)
		if err != nil {
			return nil, err
		}
		if err = s.Publish(p.Grant); err != nil {
			return nil, err
		}
		return p.Value, nil
	}}
}

// Transaction keeps both obligations private until Begin succeeds. The
// connection must reach the enclosing owner before its dependent transaction.
func Transaction(open Factory, begin func(runtime.Value) Factory) Outcome {
	return Outcome{Run: func(_ context.Context, s Scope) (runtime.Value, error) {
		db, err := s.Open(open)
		if err != nil {
			return nil, err
		}
		tx, err := s.Open(begin(db.Value))
		if err != nil {
			return nil, err
		}
		if err = s.Publish(db.Grant); err != nil {
			return nil, err
		}
		if err = s.Publish(tx.Grant); err != nil {
			return nil, err
		}
		return tx.Value, nil
	}}
}

// CountCursor consumes a newly declared cursor and returns a detached scalar.
func CountCursor(open Factory) Outcome {
	return Outcome{Run: func(ctx context.Context, s Scope) (runtime.Value, error) {
		p, err := s.Open(open)
		if err != nil {
			return nil, err
		}
		it := p.Value.(runtime.Iterator)
		var count runtime.Int
		for {
			_, _, err = it.Next(ctx)
			if runtime.IsIteratorEOF(err) {
				if err := s.Settle(p.Grant); err != nil {
					return nil, err
				}
				return count, nil
			}
			if err != nil {
				return nil, err
			}
			count++
		}
	}}
}

// ReverseInto borrows the source and its elements. The host can store the
// published destination even when its setter subsequently reports failure.
func ReverseInto(src runtime.List, newList Factory, store func(runtime.List) error) Outcome {
	return Outcome{Run: func(ctx context.Context, s Scope) (runtime.Value, error) {
		size, err := src.Length(ctx)
		if err != nil {
			return nil, err
		}
		if size < 0 {
			return nil, runtime.ErrInvalidOperation
		}
		p, err := s.Open(newList)
		if err != nil {
			return nil, err
		}
		dst := p.Value.(runtime.List)
		for i := size; i > 0; i-- {
			item, err := src.At(ctx, i-1)
			if err != nil {
				return nil, err
			}
			if err = dst.Append(ctx, item); err != nil {
				return nil, err
			}
		}
		if err = s.Publish(p.Grant); err != nil {
			return nil, err
		}
		if err = store(dst); err != nil {
			return nil, err
		}
		return dst, nil
	}}
}
