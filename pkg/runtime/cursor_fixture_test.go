package runtime_test

import (
	"context"
	"hash/fnv"
	"io"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

type (
	// grantSource is an iterable whose cursor declaration is injected by the
	// test. It also serves legacy consumers through Iterate and records every
	// grant resolution and factory invocation.
	grantSource struct {
		grant  func(ctx context.Context) (runtime.CursorGrant, error)
		last   *countingCursor
		grants int
		opens  int
		live   int
		peak   int
	}

	// grantList is a List whose traversal contract is supplied by a grantSource.
	grantList struct {
		*runtime.Array
		source *grantSource
	}

	// countingCursor records reads and releases and can fault either way.
	countingCursor struct {
		nextErr    error
		closeErr   error
		readPanic  any
		closePanic any
		onClose    func()
		values     []runtime.Value
		pos        int
		reads      int
		closes     int
	}

	// managedCursor is a fresh cursor that exposes a canonical acquisition.
	managedCursor struct {
		*countingCursor
		handle *runtime.Acquisition
	}

	// plainCursor has no release action at all.
	plainCursor struct{ cursor *countingCursor }
)

func (s *grantSource) String() string      { return "grant-source" }
func (s *grantSource) Hash() uint64        { return hashLabel("grant-source") }
func (s *grantSource) Copy() runtime.Value { return s }

func (s *grantSource) CursorGrant(ctx context.Context) (runtime.CursorGrant, error) {
	s.grants++

	return s.grant(ctx)
}

// Iterate serves undeclared consumers: it lends a borrowed grant's iterator or
// opens a fresh one, exactly as the legacy contract allowed.
func (s *grantSource) Iterate(ctx context.Context) (runtime.Iterator, error) {
	grant, err := s.grant(ctx)
	if err != nil {
		return nil, err
	}

	if iter, ok := grant.Borrowed(); ok {
		return iter, nil
	}

	cursor, err := runtime.OpenCursor(ctx, s)
	if err != nil {
		return nil, err
	}

	return cursor.Iterator(), nil
}

// borrowedSource lends iter on every traversal.
func borrowedSource(iter runtime.Iterator) *grantSource {
	return &grantSource{grant: func(context.Context) (runtime.CursorGrant, error) {
		return runtime.BorrowedCursor(iter), nil
	}}
}

// freshSource opens a new cursor from make on every traversal and tracks how
// many are open at once.
func freshSource(make func() *countingCursor) *grantSource {
	s := &grantSource{}
	s.grant = func(context.Context) (runtime.CursorGrant, error) {
		return runtime.FreshCursor(func(context.Context) (runtime.Iterator, error) {
			s.opens++
			s.live++
			s.peak = max(s.peak, s.live)
			cursor := make()
			cursor.onClose = func() { s.live-- }
			s.last = cursor

			return cursor, nil
		}), nil
	}

	return s
}

func (l *grantList) Iterate(ctx context.Context) (runtime.Iterator, error) {
	return l.source.Iterate(ctx)
}

func (l *grantList) CursorGrant(ctx context.Context) (runtime.CursorGrant, error) {
	return l.source.CursorGrant(ctx)
}

func (c *countingCursor) Next(context.Context) (runtime.Value, runtime.Value, error) {
	c.reads++
	if c.pos < len(c.values) {
		value := c.values[c.pos]
		c.pos++

		return value, runtime.NewInt(c.pos - 1), nil
	}

	if c.readPanic != nil {
		panic(c.readPanic)
	}

	if c.nextErr != nil {
		return runtime.None, runtime.None, c.nextErr
	}

	return runtime.None, runtime.None, io.EOF
}

func (c *countingCursor) Close() error {
	c.closes++
	if c.onClose != nil {
		c.onClose()
	}

	if c.closePanic != nil {
		panic(c.closePanic)
	}

	return c.closeErr
}

func newManagedCursor(cursor *countingCursor) *managedCursor {
	return &managedCursor{countingCursor: cursor, handle: runtime.NewAcquisition(cursor.Close)}
}

func (c *managedCursor) Acquisition() *runtime.Acquisition { return c.handle }
func (c *managedCursor) ResourceID() uint64                { return c.handle.ResourceID() }
func (c *managedCursor) Close() error                      { return c.handle.Close() }

func (c plainCursor) Next(ctx context.Context) (runtime.Value, runtime.Value, error) {
	return c.cursor.Next(ctx)
}

func ints(values ...int) []runtime.Value {
	out := make([]runtime.Value, len(values))
	for idx, value := range values {
		out[idx] = runtime.NewInt(value)
	}

	return out
}

func hashLabel(label string) uint64 {
	hasher := fnv.New64a()
	_, _ = hasher.Write([]byte(label))

	return hasher.Sum64()
}

// selfCursor is a producer that lends itself as the iterator.
type selfCursor struct {
	*grantSource
	*countingCursor
}

func (c *selfCursor) Iterate(ctx context.Context) (runtime.Iterator, error) {
	return c, nil
}

// forwardingSource wraps a target and forwards its declaration, as
// sdk.IterableValue does. It records every grant resolution.
type forwardingSource struct {
	target runtime.Iterable
	grants int
}

func (s *forwardingSource) Iterate(ctx context.Context) (runtime.Iterator, error) {
	return s.target.Iterate(ctx)
}

func (s *forwardingSource) ForwardsCursorGrant() bool {
	_, declared := runtime.CursorProviderOf(s.target)

	return declared
}

func (s *forwardingSource) CursorGrant(ctx context.Context) (runtime.CursorGrant, error) {
	s.grants++
	provider, declared := runtime.CursorProviderOf(s.target)
	if !declared {
		return runtime.CursorGrant{}, runtime.Error(runtime.ErrInvalidOperation, "target declares no cursor grant")
	}

	return provider.CursorGrant(ctx)
}
