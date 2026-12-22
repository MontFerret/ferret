package random

import (
	"context"
	"errors"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

type shuffleVisitorSource struct {
	runtime.List
	host context.Context
	dst  *shuffleList
}

func (s *shuffleVisitorSource) New(ctx context.Context) (runtime.List, error) {
	if ctx != s.dst.expected {
		return nil, errors.New("New received host authority")
	}

	return s.dst, nil
}

func (s *shuffleVisitorSource) ForEach(ctx context.Context, visit runtime.IndexReadablePredicate) error {
	if ctx != s.dst.expected {
		return errors.New("ForEach received host authority")
	}

	return s.List.ForEach(s.host, visit)
}
