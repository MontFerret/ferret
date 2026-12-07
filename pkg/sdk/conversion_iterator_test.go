package sdk_test

import (
	"context"
	"io"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

type conversionIteratorValue struct {
	terminalErr error
	closeErr    error
	values      []runtime.Value
	length      runtime.Int
	position    int
	closed      bool
}

func (value *conversionIteratorValue) String() string {
	return "conversionIteratorValue"
}

func (value *conversionIteratorValue) Hash() uint64 {
	return 1
}

func (value *conversionIteratorValue) Copy() runtime.Value {
	if value == nil {
		return runtime.None
	}

	copy := *value
	return &copy
}

func (value *conversionIteratorValue) Iterate(ctx context.Context) (runtime.Iterator, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	return value, nil
}

func (value *conversionIteratorValue) Length(ctx context.Context) (runtime.Int, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	if value.length != 0 {
		return value.length, nil
	}

	return runtime.Int(len(value.values)), nil
}

func (value *conversionIteratorValue) Next(ctx context.Context) (runtime.Value, runtime.Value, error) {
	if err := ctx.Err(); err != nil {
		return runtime.None, runtime.None, err
	}
	if value.position >= len(value.values) {
		if value.terminalErr != nil {
			return runtime.None, runtime.None, value.terminalErr
		}

		return runtime.None, runtime.None, io.EOF
	}

	position := value.position
	item := value.values[position]
	value.position++

	return item, runtime.NewInt(position), nil
}

func (value *conversionIteratorValue) Close() error {
	value.closed = true
	return value.closeErr
}

// declaredConversionIteratorValue lends itself through a borrowed grant.
type declaredConversionIteratorValue struct{ *conversionIteratorValue }

func (value declaredConversionIteratorValue) CursorGrant(ctx context.Context) (runtime.CursorGrant, error) {
	if err := ctx.Err(); err != nil {
		return runtime.CursorGrant{}, err
	}

	return runtime.BorrowedCursor(value.conversionIteratorValue), nil
}

// freshConversionSource opens an independent closable cursor per traversal.
type freshConversionSource struct {
	closeErr error
	cursor   *conversionIteratorValue
	values   []runtime.Value
	opens    int
}

func (s *freshConversionSource) String() string      { return "freshConversionSource" }
func (s *freshConversionSource) Hash() uint64        { return 2 }
func (s *freshConversionSource) Copy() runtime.Value { return s }

func (s *freshConversionSource) Iterate(ctx context.Context) (runtime.Iterator, error) {
	cursor, err := runtime.OpenCursor(ctx, s)
	if err != nil {
		return nil, err
	}

	return cursor.Iterator(), nil
}

func (s *freshConversionSource) CursorGrant(context.Context) (runtime.CursorGrant, error) {
	return runtime.FreshCursor(func(context.Context) (runtime.Iterator, error) {
		s.opens++
		s.cursor = &conversionIteratorValue{values: s.values, closeErr: s.closeErr}

		return s.cursor, nil
	}), nil
}

// undeclaredConversionSource opens a distinct closable cursor in Iterate
// without declaring a grant, as an alpha host iterable does.
type undeclaredConversionSource struct {
	cursor *conversionIteratorValue
	values []runtime.Value
	opens  int
}

func (s *undeclaredConversionSource) String() string      { return "undeclaredConversionSource" }
func (s *undeclaredConversionSource) Hash() uint64        { return 3 }
func (s *undeclaredConversionSource) Copy() runtime.Value { return s }

func (s *undeclaredConversionSource) Iterate(ctx context.Context) (runtime.Iterator, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	s.opens++
	s.cursor = &conversionIteratorValue{values: s.values}

	return s.cursor, nil
}
