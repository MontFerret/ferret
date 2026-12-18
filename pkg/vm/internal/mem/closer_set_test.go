package mem

import (
	"errors"
	"io"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

// errCloser is a test closer that returns a fixed error.
type errCloser struct {
	err error
}

func (c *errCloser) Close() error {
	return c.err
}

type sliceCloser []int

func (sliceCloser) Close() error {
	return nil
}

type udResource struct {
	err    error
	name   string
	id     uint64
	closed bool
}

func newUdResource(id uint64, name string) *udResource {
	return &udResource{
		id:   id,
		name: name,
	}
}

func (u *udResource) Close() error {
	return u.err
}

func (u *udResource) ResourceID() uint64 {
	return u.id
}

func (u *udResource) String() string {
	return u.name
}

func (u *udResource) Hash() uint64 {
	//TODO implement me
	panic("implement me")
}

func (u *udResource) Copy() runtime.Value {
	return &udResource{}
}

func TestCloserSetAddIsIdempotent(t *testing.T) {
	var s CloserSet
	c := newTestCloser("dup")

	if !s.Add(c) {
		t.Fatal("expected first Add to succeed")
	}

	if s.Add(c) {
		t.Fatal("expected duplicate Add to return false")
	}

	if got := s.Len(); got != 1 {
		t.Fatalf("expected 1 closer, got %d", got)
	}

	r := newUdResource(1, "res")

	if !s.Add(r) {
		t.Fatal("expected first Add to succeed")
	}

	if s.Add(r) {
		t.Fatal("expected duplicate Add to return false")
	}

	if got := s.Len(); got != 2 {
		t.Fatalf("expected 2 closers, got %d", got)
	}
}

func TestCloserSetAddRejectsNil(t *testing.T) {
	var s CloserSet

	if s.Add(nil) {
		t.Fatal("expected nil closer to be rejected")
	}

	if got := s.Len(); got != 0 {
		t.Fatalf("expected 0 closers, got %d", got)
	}
}

func TestCloserSetCloseAllJoinsErrors(t *testing.T) {
	var s CloserSet
	e1 := errors.New("err1")
	e2 := errors.New("err2")

	s.Add(&errCloser{err: e1})
	s.Add(&errCloser{err: e2})

	err := s.CloseAll()
	if err == nil {
		t.Fatal("expected error from CloseAll")
	}

	if !errors.Is(err, e1) || !errors.Is(err, e2) {
		t.Fatalf("expected joined errors, got %v", err)
	}

	if got := s.Len(); got != 0 {
		t.Fatalf("expected reset after CloseAll, got %d closers", got)
	}
}

func TestCloserSetMergeDeduplicates(t *testing.T) {
	var a, b CloserSet
	shared := newTestCloser("shared")
	only := newTestCloser("only")

	a.Add(shared)
	b.Add(shared)
	b.Add(only)

	a.Merge(&b)

	if got := a.Len(); got != 2 {
		t.Fatalf("expected 2 closers after merge, got %d", got)
	}

	if got := b.Len(); got != 0 {
		t.Fatalf("expected source reset after merge, got %d", got)
	}
}

func TestCloserSetForEachPreservesOrder(t *testing.T) {
	var s CloserSet
	c1 := newTestCloser("first")
	c2 := newTestCloser("second")
	c3 := newTestCloser("third")

	s.Add(c1)
	s.Add(c2)
	s.Add(c3)

	var order []io.Closer
	s.ForEach(func(c io.Closer) {
		order = append(order, c)
	})

	if len(order) != 3 || order[0] != c1 || order[1] != c2 || order[2] != c3 {
		t.Fatalf("expected insertion order, got %v", order)
	}
}

func TestCloserSetCloseAllCallsEveryCloser(t *testing.T) {
	var s CloserSet
	c1 := newTestCloser("a")
	c2 := newTestCloser("b")

	s.Add(c1)
	s.Add(c2)

	if err := s.CloseAll(); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if c1.closed != 1 || c2.closed != 1 {
		t.Fatalf("expected each closer called once, got c1=%d c2=%d", c1.closed, c2.closed)
	}
}

func TestCloserSetAddAcceptsNonComparableValueClosers(t *testing.T) {
	var s CloserSet
	closer := sliceCloser{1, 2, 3}

	if !s.Add(closer) {
		t.Fatal("expected first add to succeed")
	}

	if !s.Add(closer) {
		t.Fatal("expected second add to succeed without dedupe")
	}

	if got, want := s.Len(), 2; got != want {
		t.Fatalf("expected %d closers after adding non-comparable closer twice, got %d", want, got)
	}
}

func TestCloserSetDynamicallyNonComparableIdentity(t *testing.T) {
	calls := 0
	var set CloserSet
	value := interfaceCloser{marker: []int{1}, closes: &calls}

	for range 2 {
		if !set.Add(value) {
			t.Fatal("non-comparable value rejected")
		}
	}

	if err := set.CloseAll(); err != nil {
		t.Fatal(err)
	}

	if calls != 2 {
		t.Fatalf("cleanup count: %d", calls)
	}

	value.marker = 1
	if !set.Add(value) || set.Add(value) {
		t.Fatal("safe value identity lost deduplication")
	}
}

// sequenceCloser records the order of its single close attempt and then
// returns an error or panics.
type sequenceCloser struct {
	err    error
	panic  any
	order  *[]int
	id     int
	closes int
}

func (c *sequenceCloser) Close() error {
	c.closes++
	*c.order = append(*c.order, c.id)

	if c.panic != nil {
		panic(c.panic)
	}

	return c.err
}

// Every closer gets one attempt whatever an earlier one did. With the
// sequence panic, success, error, success all four run in insertion order,
// the panic is kept as a structured cleanup error with its payload and stack,
// the returned error follows it, and a second drain attempts nothing.
func TestCloserSetAttemptsEveryCloserAfterAPanic(t *testing.T) {
	payload, sentinel := errors.New("close panicked"), errors.New("close failed")

	var (
		set      CloserSet
		order    []int
		observed []io.Closer
	)

	closers := []*sequenceCloser{
		{id: 1, order: &order, panic: payload},
		{id: 2, order: &order},
		{id: 3, order: &order, err: sentinel},
		{id: 4, order: &order},
	}
	for _, closer := range closers {
		set.Add(closer)
	}

	var err error

	recovered := func() (recovered any) {
		defer func() { recovered = recover() }()

		err = set.CloseEach(func(closer io.Closer) { observed = append(observed, closer) })

		return nil
	}()
	if recovered != nil {
		t.Fatalf("closer panic escaped the set: %v", recovered)
	}

	if len(order) != 4 || order[0] != 1 || order[1] != 2 || order[2] != 3 || order[3] != 4 {
		t.Fatalf("attempts = %v, want every closer once in insertion order", order)
	}

	if len(observed) != 4 || observed[0] != closers[0] || observed[3] != closers[3] {
		t.Fatalf("observer saw %d closers, want each after its attempt", len(observed))
	}

	failures := err.(interface{ Unwrap() []error }).Unwrap()
	if len(failures) != 2 || failures[1] != sentinel {
		t.Fatalf("failures = %v, want the panic followed by the returned error", failures)
	}

	var cleanupPanic *runtime.CleanupPanic
	if !errors.As(failures[0], &cleanupPanic) || cleanupPanic.Payload != payload || len(cleanupPanic.Stack) == 0 {
		t.Fatalf("first failure = %v, want the structured cleanup panic", failures[0])
	}

	if !errors.Is(err, payload) || !errors.Is(err, sentinel) {
		t.Fatalf("lost failure identity: %v", err)
	}

	if set.Len() != 0 {
		t.Fatalf("set holds %d closers after the drain", set.Len())
	}

	if err := set.CloseAll(); err != nil {
		t.Fatalf("second drain = %v, want nothing left to attempt", err)
	}

	for _, closer := range closers {
		if closer.closes != 1 {
			t.Fatalf("closer %d attempted %d times, want one", closer.id, closer.closes)
		}
	}
}

// Two closers that fail with the same error value are two occurrences, and the
// drain returns them as the leaves of one join, in attempt order.
func TestCloserSetKeepsEveryOccurrenceOfOneError(t *testing.T) {
	sentinel := errors.New("close failed")

	var (
		set   CloserSet
		order []int
	)

	set.Add(&sequenceCloser{id: 1, order: &order, err: sentinel})
	set.Add(&sequenceCloser{id: 2, order: &order, err: sentinel})

	failures := set.CloseAll().(interface{ Unwrap() []error }).Unwrap()
	if len(failures) != 2 || failures[0] != sentinel || failures[1] != sentinel {
		t.Fatalf("failures = %#v, want the two occurrences as the leaves of one join", failures)
	}
}
