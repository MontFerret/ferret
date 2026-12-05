package data

import (
	"context"
	"hash/fnv"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

type (
	grantedSource struct {
		grant func(ctx context.Context) (runtime.CursorGrant, error)
	}

	countingCloser struct {
		runtime.Iterator
		closes *int
	}
)

func (s *grantedSource) String() string { return "granted" }
func (s *grantedSource) Hash() uint64 {
	hasher := fnv.New64a()
	_, _ = hasher.Write([]byte("granted"))

	return hasher.Sum64()
}
func (s *grantedSource) Copy() runtime.Value { return s }

func (s *grantedSource) Iterate(ctx context.Context) (runtime.Iterator, error) {
	cursor, err := runtime.OpenCursor(ctx, s)
	if err != nil {
		return nil, err
	}

	return cursor.Iterator(), nil
}

func (s *grantedSource) CursorGrant(ctx context.Context) (runtime.CursorGrant, error) {
	return s.grant(ctx)
}

func (c *countingCloser) Close() error {
	*c.closes++

	return nil
}
