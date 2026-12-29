// Package micro isolates the primitive operations of each candidate lifetime
// mechanism so that their costs can be compared without a virtual machine
// around them. Nothing here depends on Ferret.
package micro

import (
	"io"
	"sync"
	"sync/atomic"
)

type (
	// Registry is the common shape of "remember this closer, close it later".
	Registry interface {
		Add(closer io.Closer) int
		Release(slot int, closer io.Closer)
		CloseAll()
	}

	// Stack is an append-only list closed in reverse order. Releasing an entry
	// early leaves a tombstone; tombstones on top are popped.
	Stack struct {
		entries []io.Closer
	}

	// LockedStack is Stack behind a mutex: registration from any goroutine.
	LockedStack struct {
		stack Stack
		mu    sync.Mutex
	}

	// IdentityMap keys closers by identity, as a value-tracking design must in
	// order to recognise the same resource arriving twice.
	IdentityMap struct {
		entries map[io.Closer]struct{}
	}

	// Handle is a counted closer. Counter is the per-resource state that
	// reference counting and generation checks need.
	Handle struct {
		ID     uint64
		Refs   int32
		Closed bool
	}

	// Table is a generation-checked handle table: values hold (index,
	// generation) instead of a pointer, and every use validates the pair.
	Table struct {
		slots []slot
		free  []uint32
	}

	slot struct {
		closer io.Closer
		gen    uint32
	}

	// Ref is what a value holds when resources live in a Table.
	Ref struct {
		Index uint32
		Gen   uint32
	}

	// Idle is a registry that holds nothing when its execution ends, which is
	// the state of every execution that opens no resource. Ending it has to
	// refuse every later registration and must not miss one that another
	// goroutine has just started. Its methods are the ways to do that.
	Idle struct {
		mu          sync.Mutex
		state       atomic.Uint32
		used        atomic.Bool
		closed      atomic.Bool
		plainUsed   bool
		plainClosed bool
	}
)

// EndUnsynchronized is only correct when no other goroutine can register. It
// is the floor the others are compared with.
//
//go:noinline
func (s *Idle) EndUnsynchronized() bool {
	s.plainClosed = true

	return !s.plainUsed
}

// EndTwoFlags sets one atomic flag and reads another. A registration sets the
// second flag and then reads the first, so whichever happens later sees the
// other.
//
//go:noinline
func (s *Idle) EndTwoFlags() bool {
	s.closed.Store(true)

	return !s.used.Load()
}

// EndCompareAndSwap moves one atomic state from idle to closed, which fails
// if a registration moved it to used first.
//
//go:noinline
func (s *Idle) EndCompareAndSwap() bool {
	return s.state.CompareAndSwap(0, 2)
}

// EndLocked takes the registry's mutex.
//
//go:noinline
func (s *Idle) EndLocked() bool {
	s.mu.Lock()
	idle := !s.plainUsed
	s.plainClosed = true
	s.mu.Unlock()

	return idle
}

// The Reopen methods undo the matching End, as storage that the next
// execution reuses must.

//go:noinline
func (s *Idle) ReopenPlain() {
	s.plainClosed = false
}

//go:noinline
func (s *Idle) ReopenTwoFlags() {
	s.closed.Store(false)
}

//go:noinline
func (s *Idle) ReopenCompareAndSwap() {
	s.state.Store(0)
}

func (h *Handle) Close() error {
	h.Closed = true

	return nil
}

func (s *Stack) Add(closer io.Closer) int {
	s.entries = append(s.entries, closer)

	return len(s.entries) - 1
}

func (s *Stack) Release(slot int, closer io.Closer) {
	if slot >= len(s.entries) || s.entries[slot] != closer {
		return
	}

	s.entries[slot] = nil

	n := len(s.entries)
	for n > 0 && s.entries[n-1] == nil {
		n--
	}

	s.entries = s.entries[:n]

	_ = closer.Close()
}

func (s *Stack) CloseAll() {
	for i := len(s.entries) - 1; i >= 0; i-- {
		if closer := s.entries[i]; closer != nil {
			_ = closer.Close()
		}
	}

	clear(s.entries)
	s.entries = s.entries[:0]
}

func (s *LockedStack) Add(closer io.Closer) int {
	s.mu.Lock()
	slot := s.stack.Add(closer)
	s.mu.Unlock()

	return slot
}

func (s *LockedStack) Release(slot int, closer io.Closer) {
	s.mu.Lock()
	s.stack.Release(slot, closer)
	s.mu.Unlock()
}

func (s *LockedStack) CloseAll() {
	s.mu.Lock()
	s.stack.CloseAll()
	s.mu.Unlock()
}

func (m *IdentityMap) Add(closer io.Closer) int {
	if m.entries == nil {
		m.entries = make(map[io.Closer]struct{})
	}

	m.entries[closer] = struct{}{}

	return 0
}

func (m *IdentityMap) Release(_ int, closer io.Closer) {
	if _, ok := m.entries[closer]; ok {
		delete(m.entries, closer)

		_ = closer.Close()
	}
}

func (m *IdentityMap) CloseAll() {
	for closer := range m.entries {
		_ = closer.Close()
	}

	clear(m.entries)
}

// Open stores closer and returns the reference a value would carry.
func (t *Table) Open(closer io.Closer) Ref {
	if n := len(t.free); n > 0 {
		idx := t.free[n-1]
		t.free = t.free[:n-1]
		t.slots[idx].closer = closer

		return Ref{Index: idx, Gen: t.slots[idx].gen}
	}

	t.slots = append(t.slots, slot{closer: closer, gen: 1})

	return Ref{Index: uint32(len(t.slots) - 1), Gen: 1}
}

// Get validates ref and returns the live closer, or nil when it was revoked.
func (t *Table) Get(ref Ref) io.Closer {
	if int(ref.Index) >= len(t.slots) {
		return nil
	}

	s := &t.slots[ref.Index]
	if s.gen != ref.Gen {
		return nil
	}

	return s.closer
}

// Close revokes ref: later Gets fail and the slot is reused.
func (t *Table) Close(ref Ref) {
	closer := t.Get(ref)
	if closer == nil {
		return
	}

	s := &t.slots[ref.Index]
	s.closer = nil
	s.gen++
	t.free = append(t.free, ref.Index)

	_ = closer.Close()
}

// CloseAll revokes every live reference.
func (t *Table) CloseAll() {
	for i := len(t.slots) - 1; i >= 0; i-- {
		if closer := t.slots[i].closer; closer != nil {
			_ = closer.Close()
		}
	}

	clear(t.slots)
	t.slots = t.slots[:0]
	t.free = t.free[:0]
}

// CopyPlain is a register move with no lifetime bookkeeping.
func CopyPlain(reg []any, dst, src int) {
	reg[dst] = reg[src]
}

// CopyCounted is a register move under reference counting: the incoming
// value gains a reference and the overwritten one loses its own. Both sides
// need a type test even when neither is a resource.
func CopyCounted(reg []any, dst, src int) {
	v := reg[src]

	if h, ok := v.(*Handle); ok {
		h.Refs++
	}

	if old, ok := reg[dst].(*Handle); ok {
		old.Refs--

		if old.Refs == 0 {
			_ = old.Close()
		}
	}

	reg[dst] = v
}
