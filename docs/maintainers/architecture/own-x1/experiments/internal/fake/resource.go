package fake

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strconv"
	"time"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

type (
	// Resource is a Ferret value holding a simulated external resource. It
	// implements runtime.Resource, the identity contract the baseline VM tracks.
	Resource struct {
		ledger     *Ledger
		closeErr   error
		parent     *Resource
		release    func() error
		forget     func() bool
		name       string
		id         uint64
		closeDelay time.Duration
		closePanic bool
	}

	// Plain is a closable Ferret value with no ResourceID. It exercises the
	// baseline's comparable-closer compatibility path.
	Plain struct {
		ledger *Ledger
		name   string
		id     uint64
	}

	// Wrapped hides a Resource inside an opaque host value that is neither an
	// io.Closer nor a runtime.Resource. It models opaque host containers.
	Wrapped struct {
		Inner *Resource
	}

	// Option configures a Resource.
	Option func(*Resource)
)

var (
	// ErrClosed is returned when a closed resource is used.
	ErrClosed = errors.New("fake: resource is closed")

	// ErrClosePanic is the value a resource panics with when it was opened
	// with WithClosePanic.
	ErrClosePanic = errors.New("fake: close panicked")
)

// WithCloseError makes the first Close return err.
func WithCloseError(err error) Option {
	return func(r *Resource) { r.closeErr = err }
}

// WithCloseDelay makes every Close block for d, modelling a slow teardown.
func WithCloseDelay(d time.Duration) Option {
	return func(r *Resource) { r.closeDelay = d }
}

// WithClosePanic makes the first Close panic after the close was recorded.
func WithClosePanic() Option {
	return func(r *Resource) { r.closePanic = true }
}

// WithParent makes the resource unusable once parent is closed, modelling a
// derived handle such as a transaction on a connection.
func WithParent(parent *Resource) Option {
	return func(r *Resource) { r.parent = parent }
}

// Open creates an open resource recorded in the ledger.
func (l *Ledger) Open(name string, opts ...Option) *Resource {
	r := &Resource{ledger: l, name: name}

	for _, opt := range opts {
		opt(r)
	}

	r.id = l.register(name)

	return r
}

// OpenPlain creates a closable value without a ResourceID.
func (l *Ledger) OpenPlain(name string) *Plain {
	return &Plain{ledger: l, name: name, id: l.register(name)}
}

// Use performs one operation on the resource. It fails when the resource or
// the resource it derives from has been closed.
func (r *Resource) Use() error {
	if r.parent != nil {
		if err := r.parent.Use(); err != nil {
			r.ledger.used(r.id)

			return fmt.Errorf("%s: parent: %w", r.name, err)
		}
	}

	if !r.ledger.used(r.id) {
		return fmt.Errorf("%s: %w", r.name, ErrClosed)
	}

	return nil
}

// Name returns the resource's name.
func (r *Resource) Name() string { return r.name }

// Close records the call. It never hides repeated calls from the ledger.
func (r *Resource) Close() error {
	if r.closeDelay > 0 {
		time.Sleep(r.closeDelay)
	}

	if r.ledger.closed(r.id) {
		if r.closePanic {
			panic(fmt.Errorf("%w: %s", ErrClosePanic, r.name))
		}

		return r.closeErr
	}

	return nil
}

// SetRelease installs the function that releases the resource through the
// scope it was registered with, when the runtime offers one.
func (r *Resource) SetRelease(release func() error) { r.release = release }

// Release ends the resource early. It goes through the registration when one
// exists, so the scope does not close the resource a second time; otherwise
// it closes the resource directly.
func (r *Resource) Release() error {
	if r.release != nil {
		return r.release()
	}

	return r.Close()
}

// SetForget installs the function that takes the resource back from the scope
// it was registered with, when the runtime offers one.
func (r *Resource) SetForget(forget func() bool) { r.forget = forget }

// Forget moves the resource out of the execution that owns it and reports
// whether the caller owns it now. Without a registration there is nothing to
// take back and it reports false.
func (r *Resource) Forget() bool {
	if r.forget != nil {
		return r.forget()
	}

	return false
}

// ResourceID satisfies runtime.Resource.
func (r *Resource) ResourceID() uint64 { return r.id }

func (r *Resource) String() string { return "<res:" + r.name + ">" }

// Hash satisfies runtime.Value.
func (r *Resource) Hash() uint64 { return r.id }

// Copy preserves identity, as real resource handles do.
func (r *Resource) Copy() runtime.Value { return r }

// MarshalJSON records an encoding-time use so premature cleanup is observable.
func (r *Resource) MarshalJSON() ([]byte, error) {
	if err := r.Use(); err != nil {
		return nil, err
	}

	return []byte(strconv.Quote(r.String())), nil
}

// Close records the call.
func (p *Plain) Close() error {
	p.ledger.closed(p.id)

	return nil
}

func (p *Plain) String() string { return "<plain:" + p.name + ">" }

// Hash satisfies runtime.Value.
func (p *Plain) Hash() uint64 { return p.id }

// Copy preserves identity.
func (p *Plain) Copy() runtime.Value { return p }

// MarshalJSON renders the display form.
func (p *Plain) MarshalJSON() ([]byte, error) {
	return []byte(strconv.Quote(p.String())), nil
}

func (w *Wrapped) String() string { return "<wrapped:" + w.Inner.name + ">" }

// Hash satisfies runtime.Value.
func (w *Wrapped) Hash() uint64 { return w.Inner.id ^ 0x9e3779b97f4a7c15 }

// Copy preserves identity.
func (w *Wrapped) Copy() runtime.Value { return w }

// MarshalJSON renders the display form.
func (w *Wrapped) MarshalJSON() ([]byte, error) {
	return []byte(strconv.Quote(w.String())), nil
}

type (
	// Cursor is an iterable whose iterators hold a simulated external cursor.
	Cursor struct {
		ledger *Ledger
		name   string
		size   int
		failAt int
		id     uint64
		seq    int
	}

	cursorIter struct {
		res    *Resource
		pos    int
		size   int
		failAt int
	}
)

// ErrCursor is the failure injected by a failing cursor.
var ErrCursor = errors.New("fake: cursor failure")

// NewCursor creates an iterable yielding size integers. A positive failAt makes
// Next fail when it reaches that position.
func (l *Ledger) NewCursor(name string, size, failAt int) *Cursor {
	l.mu.Lock()
	l.nextID++
	id := l.nextID
	l.mu.Unlock()

	return &Cursor{ledger: l, name: name, size: size, failAt: failAt, id: id}
}

// Iterate opens one external cursor per call.
func (c *Cursor) Iterate(_ context.Context) (runtime.Iterator, error) {
	c.seq++

	return &cursorIter{
		res:    c.ledger.Open(fmt.Sprintf("%s#%d", c.name, c.seq)),
		size:   c.size,
		failAt: c.failAt,
	}, nil
}

func (c *Cursor) String() string { return "<cursor:" + c.name + ">" }

// Hash satisfies runtime.Value.
func (c *Cursor) Hash() uint64 { return c.id }

// Copy preserves identity.
func (c *Cursor) Copy() runtime.Value { return c }

func (it *cursorIter) Next(_ context.Context) (runtime.Value, runtime.Value, error) {
	if err := it.res.Use(); err != nil {
		return runtime.None, runtime.None, err
	}

	if it.failAt > 0 && it.pos+1 == it.failAt {
		return runtime.None, runtime.None, ErrCursor
	}

	if it.pos >= it.size {
		return runtime.None, runtime.None, io.EOF
	}

	it.pos++

	return runtime.NewInt(it.pos), runtime.NewInt(it.pos - 1), nil
}

func (it *cursorIter) Close() error { return it.res.Close() }

type (
	// Emitter is an observable whose subscriptions are external resources.
	Emitter struct {
		ledger *Ledger
		name   string
		events int
		id     uint64
	}

	subscription struct {
		res    *Resource
		done   chan struct{}
		events int
	}

	// Box is a mutable host container that is opaque to the runtime: it is
	// not a list, not a map and not a closer.
	Box struct {
		Items []runtime.Value
		id    uint64
	}
)

// Lazy is a plain value, not a closer, that acquires its resource only when
// it is read: while it is being encoded, or when an embedder reads a live
// result.
type Lazy struct {
	ledger   *Ledger
	acquired func(*Resource)
	name     string
	id       uint64
}

// NewLazy creates a lazy value. acquired is called with the resource the
// value opens when it is read.
func (l *Ledger) NewLazy(name string, acquired func(*Resource)) *Lazy {
	return &Lazy{ledger: l, acquired: acquired, name: name, id: 0x9e3779b97f4a7c15}
}

func (z *Lazy) read() (string, error) {
	res := z.ledger.Open(z.name)

	if z.acquired != nil {
		z.acquired(res)
	}

	if err := res.Use(); err != nil {
		return "", err
	}

	return res.Name(), nil
}

// MarshalJSON acquires the resource and reads from it.
func (z *Lazy) MarshalJSON() ([]byte, error) {
	name, err := z.read()
	if err != nil {
		return nil, err
	}

	return []byte(strconv.Quote(name)), nil
}

// String acquires the resource and reads from it, as an embedder reading a
// live result would.
func (z *Lazy) String() string {
	name, err := z.read()
	if err != nil {
		return "<lazy:" + err.Error() + ">"
	}

	return strconv.Quote(name)
}

// Hash satisfies runtime.Value.
func (z *Lazy) Hash() uint64 { return z.id }

// Copy preserves identity.
func (z *Lazy) Copy() runtime.Value { return z }

type (
	// LazyList is an iterable, not a closer, whose elements come into
	// existence while it is read: each step opens a resource and yields it.
	LazyList struct {
		ledger   *Ledger
		acquired func(context.Context, *Resource)
		name     string
		size     int
		id       uint64
	}

	lazyListIter struct {
		list *LazyList
		pos  int
	}
)

// NewLazyList creates a lazy list of size elements. acquired is called with
// the context of the read and each resource the list opens.
func (l *Ledger) NewLazyList(name string, size int, acquired func(context.Context, *Resource)) *LazyList {
	return &LazyList{ledger: l, acquired: acquired, name: name, size: size, id: 0x85ebca6b}
}

// Iterate starts a read. The iterator holds nothing that needs closing.
func (z *LazyList) Iterate(context.Context) (runtime.Iterator, error) {
	return &lazyListIter{list: z}, nil
}

func (z *LazyList) String() string { return "<lazy-list:" + z.name + ">" }

// Hash satisfies runtime.Value.
func (z *LazyList) Hash() uint64 { return z.id }

// Copy preserves identity.
func (z *LazyList) Copy() runtime.Value { return z }

func (it *lazyListIter) Next(ctx context.Context) (runtime.Value, runtime.Value, error) {
	if it.pos >= it.list.size {
		return runtime.None, runtime.None, io.EOF
	}

	it.pos++

	res := it.list.ledger.Open(it.list.name + strconv.Itoa(it.pos))

	if it.list.acquired != nil {
		it.list.acquired(ctx, res)
	}

	return res, runtime.NewInt(it.pos - 1), nil
}

// PanicOnEncode is a value whose encoding panics.
type PanicOnEncode struct{}

func (PanicOnEncode) String() string               { return "<panic-on-encode>" }
func (PanicOnEncode) Hash() uint64                 { return 0x27d4eb2f }
func (p PanicOnEncode) Copy() runtime.Value        { return p }
func (PanicOnEncode) MarshalJSON() ([]byte, error) { panic(ErrEncode) }

// ErrEncode is returned by Unencodable values.
var ErrEncode = errors.New("fake: value cannot be encoded")

// Unencodable is a value whose encoding always fails.
type Unencodable struct{}

func (Unencodable) String() string               { return "<unencodable>" }
func (Unencodable) Hash() uint64                 { return 0x5bd1e995 }
func (u Unencodable) Copy() runtime.Value        { return u }
func (Unencodable) MarshalJSON() ([]byte, error) { return nil, ErrEncode }

// NewEmitter creates an observable that delivers the given number of events
// per subscription and then stays silent.
func (l *Ledger) NewEmitter(name string, events int) *Emitter {
	l.mu.Lock()
	l.nextID++
	id := l.nextID
	l.mu.Unlock()

	return &Emitter{ledger: l, name: name, events: events, id: id}
}

// NewBox creates an empty opaque container.
func (l *Ledger) NewBox() *Box {
	l.mu.Lock()
	l.nextID++
	id := l.nextID
	l.mu.Unlock()

	return &Box{id: id}
}

// Subscribe opens one external subscription.
func (e *Emitter) Subscribe(_ context.Context, _ runtime.Subscription) (runtime.Stream, error) {
	return &subscription{
		res:    e.ledger.Open(e.name + "/sub"),
		done:   make(chan struct{}),
		events: e.events,
	}, nil
}

func (e *Emitter) String() string { return "<emitter:" + e.name + ">" }

// Hash satisfies runtime.Value.
func (e *Emitter) Hash() uint64 { return e.id }

// Copy preserves identity.
func (e *Emitter) Copy() runtime.Value { return e }

func (s *subscription) Read(ctx context.Context) <-chan runtime.Message {
	out := make(chan runtime.Message)

	go func() {
		defer close(out)

		for i := 0; i < s.events; i++ {
			select {
			case out <- runtime.NewValueMessage(runtime.NewInt(i + 1)):
			case <-ctx.Done():
				return
			case <-s.done:
				return
			}
		}

		select {
		case <-ctx.Done():
		case <-s.done:
		}
	}()

	return out
}

func (s *subscription) Close() error {
	select {
	case <-s.done:
	default:
		close(s.done)
	}

	return s.res.Close()
}

func (b *Box) String() string { return "<box>" }

// Hash satisfies runtime.Value.
func (b *Box) Hash() uint64 { return b.id }

// Copy preserves identity.
func (b *Box) Copy() runtime.Value { return b }

// MarshalJSON renders the display form.
func (b *Box) MarshalJSON() ([]byte, error) {
	return []byte(strconv.Quote(b.String())), nil
}
