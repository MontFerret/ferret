package vm

import (
	"context"
	"errors"
	"io"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/sdk"
)

type (
	nestedLoan struct {
		runtime.Value
		read    func(context.Context) error
		row     runtime.Value
		backing []byte
		reads   int
		closes  int
	}

	declaredNestedLoan struct{ *nestedLoan }

	slotProbe struct {
		starts   int
		releases int
	}
)

func (s *nestedLoan) Copy() runtime.Value { return s }

func (s *nestedLoan) Iterate(context.Context) (runtime.Iterator, error) {
	return s, nil
}

func (s *declaredNestedLoan) Iterate(context.Context) (runtime.Iterator, error) {
	return nil, errors.New("borrowed grant bypassed")
}

func (s *declaredNestedLoan) CursorGrant(context.Context) (runtime.CursorGrant, error) {
	return runtime.BorrowedCursor(s), nil
}

func (s *nestedLoan) Next(ctx context.Context) (runtime.Value, runtime.Value, error) {
	s.reads++
	if s.reads == 1 {
		if s.read != nil {
			if err := s.read(ctx); err != nil {
				return nil, nil, err
			}
		}

		if s.row != nil {
			return s.row, runtime.ZeroInt, nil
		}
	}

	return nil, nil, io.EOF
}

func (s *nestedLoan) Close() error {
	s.closes++
	clear(s.backing)

	return nil
}

func (p *slotProbe) acquire(ctx context.Context) error {
	_, err := sdk.Acquire(ctx, func(context.Context) (int, func() error, error) {
		p.starts++

		return 7, func() error {
			p.releases++

			return nil
		}, nil
	})

	return err
}
