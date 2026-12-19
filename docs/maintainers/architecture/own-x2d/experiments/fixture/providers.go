//go:build ownx2d_managed

package fixture

import (
	"context"
	"fmt"
	"io"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/sdk"
)

// Every type below implements a released capability interface with its
// released method set. Acquiring methods call sdk.Acquire with the context
// they were given; lending methods register nothing.

type (
	// Provider is KeyReadable, IndexReadable and Measurable.
	Provider struct {
		W *World
	}

	// Table is an Iterable whose cursor is a fresh external resource.
	Table struct {
		W    *World
		Name string
		Rows int

		// Lazy opens the cursor on the first Next, through the context that
		// Iterate received, instead of inside Iterate.
		Lazy bool

		// AcquireRows makes every row an independently acquired resource,
		// opened through the context that Next receives.
		AcquireRows bool

		// FailAt makes Next fail at this one-based row; zero disables it.
		FailAt int

		// Closer makes the cursor also implement io.Closer, as cursors
		// written for the legacy tracker do. Its Close is the same
		// non-idempotent release action that the cursor registered.
		Closer bool

		// FailRelease makes the cursor's release action report ErrCleanup
		// after releasing.
		FailRelease bool

		// OnIterate runs inside Iterate after the cursor was acquired.
		OnIterate func(ctx context.Context)
	}

	cursor struct {
		t      *Table
		ctx    context.Context // the context Iterate received
		h      *Handle
		pos    int
		opened bool
	}

	closerCursor struct {
		*cursor
	}

	// Lent is an Iterable over the application resource. It lends.
	Lent struct {
		W    *World
		Rows int
	}

	lentIter struct {
		rows, pos int
	}

	// SelfCursor is a borrowed value that returns itself from Iterate and
	// also happens to implement io.Closer. Its owner is the application: no
	// traversal may close it.
	SelfCursor struct {
		H    *Handle
		Rows int
		pos  int
	}

	// Store is KeyWritable with external backing: Set publishes the new
	// backing and may then fail.
	Store struct {
		W        *World
		FailSets bool
	}

	// ExtList is a runtime.List whose Factory builds externally backed
	// destinations of the same family.
	ExtList struct {
		*runtime.Array
		W *World

		// Backing is the destination's own external resource; nil for a
		// source that the application lent.
		Backing *Handle

		// FailAppendAt makes the destination's Append fail at this
		// one-based element after mutating itself; zero disables it.
		FailAppendAt int

		// PanicAppendAt is FailAppendAt with a panic.
		PanicAppendAt int

		// Closer makes destinations also implement io.Closer, as
		// collections written for the legacy inference do.
		Closer bool

		appended int
	}

	closerExtList struct {
		*ExtList
	}

	// ExtMap is a runtime.Map whose Factory builds externally backed
	// destinations of the same family.
	ExtMap struct {
		*runtime.Object
		W *World

		// Backing is the destination's own external resource; nil for a
		// source that the application lent.
		Backing *Handle

		// FailSetAt makes the destination's Set fail at this one-based
		// write after mutating itself; zero disables it.
		FailSetAt int

		sets int
	}
)

var (
	_ runtime.KeyReadable   = (*Provider)(nil)
	_ runtime.IndexReadable = (*Provider)(nil)
	_ runtime.Measurable    = (*Provider)(nil)
	_ runtime.Iterable      = (*Table)(nil)
	_ runtime.Iterable      = (*Lent)(nil)
	_ runtime.Iterable      = (*SelfCursor)(nil)
	_ runtime.Iterator      = (*SelfCursor)(nil)
	_ io.Closer             = (*SelfCursor)(nil)
	_ runtime.KeyWritable   = (*Store)(nil)
	_ runtime.List          = (*ExtList)(nil)
	_ io.Closer             = (*closerExtList)(nil)
)

func (p *Provider) String() string      { return "provider" }
func (p *Provider) Copy() runtime.Value { return p }
func (p *Provider) Hash() uint64        { return hashOf("provider") }

// Get lends the application resource on one key and acquires an independent
// checkout on another. A published resource-producing capability method.
func (p *Provider) Get(ctx context.Context, key runtime.Value) (runtime.Value, error) {
	switch key.String() {
	case "app":
		return &Conn{H: p.W.App}, nil
	case "connection":
		h, err := sdk.Acquire(ctx, p.W.Open("checkout"))
		if err != nil {
			return runtime.None, err
		}

		return &Conn{H: h}, nil
	default:
		return runtime.None, nil
	}
}

// At lends at index 0 and acquires at index 1.
func (p *Provider) At(ctx context.Context, idx runtime.Int) (runtime.Value, error) {
	switch idx {
	case 0:
		return &Conn{H: p.W.App}, nil
	case 1:
		h, err := sdk.Acquire(ctx, p.W.Open("indexed"))
		if err != nil {
			return runtime.None, err
		}

		return &Conn{H: h}, nil
	default:
		return runtime.None, nil
	}
}

// Length counts remotely. The count cursor is temporary provider-local work.
func (p *Provider) Length(ctx context.Context) (runtime.Int, error) {
	var n runtime.Int

	err := sdk.Scope(ctx, func(ctx context.Context) error {
		h, err := sdk.Acquire(ctx, p.W.Open("count-cursor"))
		if err != nil {
			return err
		}

		if err := h.Use(); err != nil {
			return err
		}

		n = 7

		return nil
	})

	return n, err
}

func (t *Table) String() string      { return "table(" + t.name() + ")" }
func (t *Table) Copy() runtime.Value { return t }
func (t *Table) Hash() uint64        { return hashOf(t.name()) }

func (t *Table) name() string {
	if t.Name == "" {
		return "cursor"
	}

	return t.Name
}

// Iterate opens a fresh cursor. The acquisition is the declaration: a
// consumer that scopes the traversal ends it at loop exit.
func (t *Table) Iterate(ctx context.Context) (runtime.Iterator, error) {
	c := &cursor{t: t, ctx: ctx}

	if !t.Lazy {
		if err := c.open(); err != nil {
			return nil, err
		}
	}

	if t.OnIterate != nil {
		t.OnIterate(ctx)
	}

	if t.Closer {
		return &closerCursor{c}, nil
	}

	return c, nil
}

func (c *cursor) open() error {
	h, err := sdk.Acquire(c.ctx, c.t.W.Open(c.t.name()))
	if err != nil {
		return err
	}

	c.h, c.opened = h, true

	if c.t.FailRelease {
		h.ReleaseErr = ErrCleanup
	}

	return nil
}

func (c *cursor) Next(ctx context.Context) (runtime.Value, runtime.Value, error) {
	if !c.opened {
		if err := c.open(); err != nil {
			return runtime.None, runtime.None, err
		}
	}

	if err := c.h.Use(); err != nil {
		return runtime.None, runtime.None, err
	}

	if c.pos >= c.t.Rows {
		return runtime.None, runtime.None, io.EOF
	}

	c.pos++

	if c.t.FailAt == c.pos {
		return runtime.None, runtime.None, ErrBoom
	}

	if c.t.AcquireRows {
		// An independently acquired row: it is opened through the context
		// of this Next call and outlives the cursor.
		h, err := sdk.Acquire(ctx, c.t.W.Open(fmt.Sprintf("row%d", c.pos)))
		if err != nil {
			return runtime.None, runtime.None, err
		}

		return &Conn{H: h}, runtime.NewInt(c.pos - 1), nil
	}

	return runtime.NewInt(c.pos), runtime.NewInt(c.pos - 1), nil
}

// Close makes the cursor look like the closers that the legacy tracker
// inferred. It is the cursor's one physical release action, so a consumer that
// still closes by inference produces a recorded double release.
func (c *closerCursor) Close() error {
	if c.h == nil {
		return nil
	}

	return c.h.Release()
}

func (l *Lent) String() string      { return "lent" }
func (l *Lent) Copy() runtime.Value { return l }
func (l *Lent) Hash() uint64        { return hashOf("lent") }

// Iterate lends: nothing is acquired and nothing is registered.
func (l *Lent) Iterate(context.Context) (runtime.Iterator, error) {
	if err := l.W.App.Use(); err != nil {
		return nil, err
	}

	return &lentIter{rows: l.Rows}, nil
}

func (it *lentIter) Next(context.Context) (runtime.Value, runtime.Value, error) {
	if it.pos >= it.rows {
		return runtime.None, runtime.None, io.EOF
	}

	it.pos++

	return runtime.NewInt(it.pos), runtime.NewInt(it.pos - 1), nil
}

func (s *SelfCursor) String() string      { return "self(" + s.H.Name + ")" }
func (s *SelfCursor) Copy() runtime.Value { return s }
func (s *SelfCursor) Hash() uint64        { return hashOf(s.H.Name) }

// Iterate returns the value itself.
func (s *SelfCursor) Iterate(context.Context) (runtime.Iterator, error) {
	s.pos = 0

	return s, nil
}

func (s *SelfCursor) Next(context.Context) (runtime.Value, runtime.Value, error) {
	if err := s.H.Use(); err != nil {
		return runtime.None, runtime.None, err
	}

	if s.pos >= s.Rows {
		return runtime.None, runtime.None, io.EOF
	}

	s.pos++

	return runtime.NewInt(s.pos), runtime.NewInt(s.pos - 1), nil
}

// Close belongs to the application that owns the value.
func (s *SelfCursor) Close() error { return s.H.Release() }

func (s *Store) String() string      { return "store" }
func (s *Store) Copy() runtime.Value { return s }
func (s *Store) Hash() uint64        { return hashOf("store") }

// Set publishes the new backing before anything can fail after it.
func (s *Store) Set(ctx context.Context, key, _ runtime.Value) error {
	if _, err := sdk.Acquire(ctx, s.W.Open("backing-"+key.String())); err != nil {
		return err
	}

	if s.FailSets {
		return ErrBoom
	}

	return nil
}

// New builds an externally backed destination of the same family. The backing
// is acquired through the context New receives, so a consumer that scopes the
// construction keeps it private until population succeeds.
func (l *ExtList) New(ctx context.Context) (runtime.List, error) {
	h, err := sdk.Acquire(ctx, l.W.Open("destination"))
	if err != nil {
		return nil, err
	}

	dst := &ExtList{
		Array:         runtime.NewArray(8),
		W:             l.W,
		Backing:       h,
		FailAppendAt:  l.FailAppendAt,
		PanicAppendAt: l.PanicAppendAt,
		Closer:        l.Closer,
	}

	if l.Closer {
		return &closerExtList{dst}, nil
	}

	return dst, nil
}

// Append writes through to the backing. A failure happens after the mutation.
func (l *ExtList) Append(ctx context.Context, value runtime.Value) error {
	if l.Backing != nil {
		if err := l.Backing.Use(); err != nil {
			return err
		}
	}

	if err := l.Array.Append(ctx, value); err != nil {
		return err
	}

	l.appended++
	l.W.Log("append:%d", l.appended)

	if l.PanicAppendAt == l.appended {
		panic(ErrBoom)
	}

	if l.FailAppendAt == l.appended {
		return ErrBoom
	}

	return nil
}

// At reads through the backing, so a destination whose backing was released
// is observably unusable.
func (l *ExtList) At(ctx context.Context, idx runtime.Int) (runtime.Value, error) {
	if l.Backing != nil {
		if err := l.Backing.Use(); err != nil {
			return runtime.None, err
		}
	}

	return l.Array.At(ctx, idx)
}

func (l *ExtList) Copy() runtime.Value { return l }

func (l *closerExtList) Copy() runtime.Value { return l }

// Close is the destination's one physical release action seen through the
// legacy closer shape.
func (l *closerExtList) Close() error { return l.Backing.Release() }

// New builds an externally backed destination of the same family, as
// ExtList.New does.
func (m *ExtMap) New(ctx context.Context) (runtime.Map, error) {
	h, err := sdk.Acquire(ctx, m.W.Open("destination"))
	if err != nil {
		return nil, err
	}

	return &ExtMap{Object: runtime.NewObject(), W: m.W, Backing: h, FailSetAt: m.FailSetAt}, nil
}

// Set writes through to the backing. A failure happens after the mutation.
func (m *ExtMap) Set(ctx context.Context, key, value runtime.Value) error {
	if m.Backing != nil {
		if err := m.Backing.Use(); err != nil {
			return err
		}
	}

	if err := m.Object.Set(ctx, key, value); err != nil {
		return err
	}

	m.sets++
	m.W.Log("set:%d", m.sets)

	if m.FailSetAt == m.sets {
		return ErrBoom
	}

	return nil
}

// Get reads through the backing, so a destination whose backing was released
// is observably unusable.
func (m *ExtMap) Get(ctx context.Context, key runtime.Value) (runtime.Value, error) {
	if m.Backing != nil {
		if err := m.Backing.Use(); err != nil {
			return runtime.None, err
		}
	}

	return m.Object.Get(ctx, key)
}

func (m *ExtMap) Copy() runtime.Value { return m }
