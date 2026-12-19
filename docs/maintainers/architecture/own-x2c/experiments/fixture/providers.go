package fixture

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/MontFerret/ferret/v2/pkg/runtime"

	"github.com/MontFerret/ferret/v2/docs/maintainers/architecture/own-x2c/experiments/sdkx"
)

// Every type below implements a released capability interface with its
// released method set. Acquiring methods call sdkx.Acquire with the context
// they were given; lending methods register nothing.

type (
	// Provider is keyed and indexed: KeyReadable, KeyLookup, IndexReadable,
	// IndexLookup, Measurable.
	Provider struct {
		W *World
	}

	// Table is an Iterable whose cursor is a fresh external resource.
	Table struct {
		W *World

		// Rows is the number of rows.
		Rows int

		// AcquireRows makes every row an independently acquired resource.
		AcquireRows bool

		// ReleaseAtEOF settles the cursor's duty when the iterator is
		// exhausted or fails, without any consumer cooperation.
		ReleaseAtEOF bool

		// FailAt makes Next fail at this one-based row; zero disables it.
		FailAt int
	}

	cursor struct {
		t     *Table
		h     *Handle
		grant sdkx.Grant
		pos   int
	}

	// Lent is an Iterable over the application resource. It lends.
	Lent struct {
		W    *World
		Rows int
	}

	lentIter struct {
		l   *Lent
		pos int
	}

	// SelfCursor is a published resource that returns itself from Iterate.
	SelfCursor struct {
		Conn
		Rows int
		pos  int
	}

	// Store is Queryable and KeyWritable/Appendable with external backing.
	Store struct {
		W *World
	}

	// Doc is a live query result that keeps using its backing.
	Doc struct {
		Backing *Handle
		W       *World
		Name    string
	}

	// ExtList is a runtime.List whose Factory builds external destinations.
	ExtList struct {
		*runtime.Array
		W    *World
		Dest *Handle
	}

	// Snapshot is Cloneable with independent external backing per clone.
	Snapshot struct {
		Conn
		W *World
	}

	// Topic is Observable. Each subscription is a fresh duty.
	Topic struct {
		W *World

		// FailSubscribe makes Subscribe fail after opening nothing.
		FailSubscribe bool

		// Payloads makes every message carry an independently acquired value.
		Payloads bool

		// Messages is the number of messages each stream emits.
		Messages int
	}

	stream struct {
		t     *Topic
		h     *Handle
		grant sdkx.Grant
	}
)

var (
	// ErrBoom is the injected provider failure.
	ErrBoom = errors.New("fixture: boom")

	_ runtime.KeyReadable   = (*Provider)(nil)
	_ runtime.KeyLookup     = (*Provider)(nil)
	_ runtime.IndexReadable = (*Provider)(nil)
	_ runtime.IndexLookup   = (*Provider)(nil)
	_ runtime.Measurable    = (*Provider)(nil)
	_ runtime.Iterable      = (*Table)(nil)
	_ runtime.Iterable      = (*Lent)(nil)
	_ runtime.Iterable      = (*SelfCursor)(nil)
	_ runtime.Iterator      = (*SelfCursor)(nil)
	_ runtime.Queryable     = (*Store)(nil)
	_ runtime.Queryable     = (*Doc)(nil)
	_ runtime.KeyWritable   = (*Store)(nil)
	_ runtime.Appendable    = (*Store)(nil)
	_ runtime.List          = (*ExtList)(nil)
	_ runtime.Cloneable     = (*Snapshot)(nil)
	_ runtime.Observable    = (*Topic)(nil)
	_ runtime.Stream        = (*stream)(nil)
)

func (p *Provider) String() string      { return "provider" }
func (p *Provider) Copy() runtime.Value { return p }
func (p *Provider) Hash() uint64        { return hashOf("provider") }

// Get lends the application resource and acquires an independent checkout.
func (p *Provider) Get(ctx context.Context, key runtime.Value) (runtime.Value, error) {
	value, _, err := p.Lookup(ctx, key)

	return value, err
}

// Lookup preserves the difference between an absent key and a present None.
func (p *Provider) Lookup(ctx context.Context, key runtime.Value) (runtime.Value, bool, error) {
	switch key.String() {
	case "app":
		return &Conn{H: p.W.App}, true, nil
	case "connection":
		h, err := sdkx.Acquire(ctx, p.W.Open("checkout"))
		if err != nil {
			return runtime.None, false, err
		}

		return &Conn{H: h}, true, nil
	case "none":
		return runtime.None, true, nil
	case "broken":
		return runtime.None, false, ErrBoom
	default:
		return runtime.None, false, nil
	}
}

// At lends at index 0 and acquires at index 1.
func (p *Provider) At(ctx context.Context, idx runtime.Int) (runtime.Value, error) {
	value, _, err := p.LookupAt(ctx, idx)

	return value, err
}

func (p *Provider) LookupAt(ctx context.Context, idx runtime.Int) (runtime.Value, bool, error) {
	switch idx {
	case 0:
		return &Conn{H: p.W.App}, true, nil
	case 1:
		h, err := sdkx.Acquire(ctx, p.W.Open("indexed"))
		if err != nil {
			return runtime.None, false, err
		}

		return &Conn{H: h}, true, nil
	case 2:
		return runtime.None, true, nil
	default:
		return runtime.None, false, nil
	}
}

// Length counts remotely. The count cursor is private work of this call.
func (p *Provider) Length(ctx context.Context) (runtime.Int, error) {
	var n runtime.Int

	err := sdkx.Scope(ctx, func(ctx context.Context) error {
		h, err := sdkx.Acquire(ctx, p.W.Open("count-cursor"))
		if err != nil {
			return err
		}

		if err := h.Use(); err != nil {
			return err
		}

		n = 3

		return nil
	})

	return n, err
}

func (t *Table) String() string      { return "table" }
func (t *Table) Copy() runtime.Value { return t }
func (t *Table) Hash() uint64        { return hashOf("table") }

// Iterate opens a fresh cursor. Whether it is private to a traversal or
// published is decided by the context the consumer passed.
func (t *Table) Iterate(ctx context.Context) (runtime.Iterator, error) {
	h, grant, err := sdkx.AcquireGrant(ctx, t.W.Open("cursor"))
	if err != nil {
		return nil, err
	}

	return &cursor{t: t, h: h, grant: grant}, nil
}

func (c *cursor) Next(ctx context.Context) (runtime.Value, runtime.Value, error) {
	if err := c.h.Use(); err != nil {
		return runtime.None, runtime.None, err
	}

	if c.pos >= c.t.Rows {
		return runtime.None, runtime.None, c.end(io.EOF)
	}

	c.pos++

	if c.t.FailAt == c.pos {
		return runtime.None, runtime.None, c.end(ErrBoom)
	}

	key := runtime.NewInt(c.pos - 1)

	if !c.t.AcquireRows {
		return runtime.NewInt(c.pos), key, nil
	}

	h, err := sdkx.Acquire(ctx, c.t.W.Open(fmt.Sprintf("row%d", c.pos)))
	if err != nil {
		return runtime.None, runtime.None, c.end(err)
	}

	return &Conn{H: h}, key, nil
}

func (c *cursor) end(err error) error {
	if !c.t.ReleaseAtEOF {
		return err
	}

	if closeErr := c.grant.Release(); closeErr != nil {
		return errors.Join(err, closeErr)
	}

	return err
}

func (l *Lent) String() string      { return "lent" }
func (l *Lent) Copy() runtime.Value { return l }
func (l *Lent) Hash() uint64        { return hashOf("lent") }

// Iterate lends a view of the application resource.
func (l *Lent) Iterate(context.Context) (runtime.Iterator, error) {
	return &lentIter{l: l}, nil
}

func (i *lentIter) Next(context.Context) (runtime.Value, runtime.Value, error) {
	if err := i.l.W.App.Use(); err != nil {
		return runtime.None, runtime.None, err
	}

	if i.pos >= i.l.Rows {
		return runtime.None, runtime.None, io.EOF
	}

	i.pos++

	return runtime.NewInt(i.pos), runtime.NewInt(i.pos - 1), nil
}

// Iterate lends the published resource itself.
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

func (s *Store) String() string      { return "store" }
func (s *Store) Copy() runtime.Value { return s }
func (s *Store) Hash() uint64        { return hashOf("store") }

// Query returns live documents. Each keeps its own backing published.
func (s *Store) Query(ctx context.Context, q runtime.Query) (runtime.List, error) {
	out := runtime.NewArray(2)

	for i := 0; i < 2; i++ {
		name := fmt.Sprintf("%s#%d", q.Expression, i)

		h, err := sdkx.Acquire(ctx, s.W.Open(name))
		if err != nil {
			return nil, err
		}

		if err := out.Append(ctx, &Doc{Backing: h, W: s.W, Name: name}); err != nil {
			return nil, err
		}
	}

	return out, nil
}

func (s *Store) QueryOne(ctx context.Context, q runtime.Query) (runtime.Value, error) {
	return runtime.DefaultQueryOne(ctx, q, s.Query)
}

func (s *Store) QueryCount(ctx context.Context, q runtime.Query) (runtime.Int, error) {
	return runtime.DefaultQueryCount(ctx, q, s.Query)
}

func (s *Store) QueryExists(ctx context.Context, q runtime.Query) (runtime.Boolean, error) {
	return runtime.DefaultQueryExists(ctx, q, s.Query)
}

// Set publishes backing for the stored value and then may fail. The
// publication must survive the failure.
func (s *Store) Set(ctx context.Context, key, _ runtime.Value) error {
	if _, err := sdkx.Acquire(ctx, s.W.Open("slot:"+key.String())); err != nil {
		return err
	}

	switch key.String() {
	case "bad":
		return ErrBoom
	case "panic":
		panic("setter panic")
	default:
		return nil
	}
}

// Append rolls its own backing back when it fails.
func (s *Store) Append(ctx context.Context, value runtime.Value) error {
	_, grant, err := sdkx.AcquireGrant(ctx, s.W.Open("append:"+value.String()))
	if err != nil {
		return err
	}

	if value.String() == "bad" {
		return errors.Join(ErrBoom, grant.Release())
	}

	return nil
}

func (d *Doc) String() string      { return "doc(" + d.Name + ")" }
func (d *Doc) Copy() runtime.Value { return d }
func (d *Doc) Hash() uint64        { return hashOf(d.Name) }

// Query is a nested query against live backing.
func (d *Doc) Query(ctx context.Context, q runtime.Query) (runtime.List, error) {
	if err := d.Backing.Use(); err != nil {
		return nil, err
	}

	name := d.Name + "/" + q.Expression.String()

	h, err := sdkx.Acquire(ctx, d.W.Open(name))
	if err != nil {
		return nil, err
	}

	return runtime.NewArrayWith(&Doc{Backing: h, W: d.W, Name: name}), nil
}

func (d *Doc) QueryOne(ctx context.Context, q runtime.Query) (runtime.Value, error) {
	return runtime.DefaultQueryOne(ctx, q, d.Query)
}

func (d *Doc) QueryCount(ctx context.Context, q runtime.Query) (runtime.Int, error) {
	return runtime.DefaultQueryCount(ctx, q, d.Query)
}

func (d *Doc) QueryExists(ctx context.Context, q runtime.Query) (runtime.Boolean, error) {
	return runtime.DefaultQueryExists(ctx, q, d.Query)
}

// NewExtList wraps values in a list whose factory acquires destinations.
func NewExtList(w *World, values ...runtime.Value) *ExtList {
	return &ExtList{Array: runtime.NewArrayWith(values...), W: w}
}

// New is Factory[List].New: it builds an external destination.
func (l *ExtList) New(ctx context.Context) (runtime.List, error) {
	h, err := sdkx.Acquire(ctx, l.W.Open("destination"))
	if err != nil {
		return nil, err
	}

	return &ExtList{Array: runtime.NewArray(0), W: l.W, Dest: h}, nil
}

// Append fails on the injected value after the destination was published.
func (l *ExtList) Append(ctx context.Context, value runtime.Value) error {
	if value == runtime.NewString("bad") {
		return ErrBoom
	}

	return l.Array.Append(ctx, value)
}

// Clone acquires independent backing for the copy.
func (s *Snapshot) Clone(ctx context.Context) (runtime.Cloneable, error) {
	h, err := sdkx.Acquire(ctx, s.W.Open(s.H.Name+"-clone"))
	if err != nil {
		return nil, err
	}

	return &Snapshot{Conn: Conn{H: h}, W: s.W}, nil
}

func (t *Topic) String() string      { return "topic" }
func (t *Topic) Copy() runtime.Value { return t }
func (t *Topic) Hash() uint64        { return hashOf("topic") }

// Subscribe opens a fresh subscription. The released Stream contract already
// makes the consumer close it; registration adds admission and a terminal
// backstop when the consumer does not.
func (t *Topic) Subscribe(ctx context.Context, sub runtime.Subscription) (runtime.Stream, error) {
	if t.FailSubscribe {
		return nil, ErrBoom
	}

	h, grant, err := sdkx.AcquireGrant(ctx, t.W.Open("sub:"+sub.EventName.String()))
	if err != nil {
		return nil, err
	}

	return &stream{t: t, h: h, grant: grant}, nil
}

// Read has no error result, so acquisition failures travel in the message.
// The payloads are acquired after Read returned, on the stream's goroutine.
func (s *stream) Read(ctx context.Context) <-chan runtime.Message {
	out := make(chan runtime.Message)

	go func() {
		defer close(out)

		for i := 0; i < s.t.Messages; i++ {
			var msg runtime.Message

			if s.t.Payloads {
				h, err := sdkx.Acquire(ctx, s.t.W.Open(fmt.Sprintf("payload%d", i)))
				if err != nil {
					msg = runtime.NewErrorMessage(err)
				} else {
					msg = runtime.NewValueMessage(&Conn{H: h})
				}
			} else {
				msg = runtime.NewValueMessage(runtime.NewInt(i))
			}

			select {
			case out <- msg:
			case <-ctx.Done():
				return
			}
		}
	}()

	return out
}

// Close settles the subscription's duty early; repeated close is inert.
func (s *stream) Close() error {
	return s.grant.Release()
}
