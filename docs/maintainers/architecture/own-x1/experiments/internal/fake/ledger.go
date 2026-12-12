// Package fake provides instrumented stand-ins for external resources.
//
// A Ledger observes every open, use and close so that an experiment can state
// what actually happened to a resource instead of inferring it. Nothing here is
// tolerant on purpose: Close is counted, not deduplicated, so double closes and
// leaks stay visible.
package fake

import (
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"
)

type (
	// Ledger records the lifecycle of every resource created through it.
	Ledger struct {
		byID          map[uint64]*record
		names         map[string]int
		hostPrefix    string
		closeOrder    []string
		events        []string
		nextID        uint64
		open          int
		maxOpen       int
		opened        int
		useAfterClose int
		mu            sync.Mutex
	}

	record struct {
		closedAt   time.Time
		name       string
		closeCalls int
		uses       int
		usesClosed int
		host       bool
	}

	// Snapshot is an immutable copy of the ledger's counters.
	Snapshot struct {
		// LastClose is when the most recent first Close happened.
		LastClose time.Time

		CloseCalls    map[string]int
		CloseOrder    []string
		Events        []string
		Opened        int
		Open          int
		MaxOpen       int
		UseAfterClose int
	}
)

// NewLedger creates an empty ledger. Resources whose name starts with
// hostPrefix belong to the embedding host: they are tracked, but they do not
// count as opened, open or peak-open resources of a run.
func NewLedger(hostPrefix string) *Ledger {
	return &Ledger{
		byID:       make(map[uint64]*record),
		names:      make(map[string]int),
		hostPrefix: hostPrefix,
	}
}

func (l *Ledger) register(name string) uint64 {
	l.mu.Lock()
	defer l.mu.Unlock()

	l.nextID++
	id := l.nextID

	// Names identify resources in reports, so a reused name gets a suffix
	// instead of silently merging two resources into one row.
	l.names[name]++
	if n := l.names[name]; n > 1 {
		name = fmt.Sprintf("%s~%d", name, n)
	}

	host := l.hostPrefix != "" && strings.HasPrefix(name, l.hostPrefix)
	l.byID[id] = &record{name: name, host: host}
	l.events = append(l.events, "open:"+name)

	if host {
		return id
	}

	l.opened++
	l.open++

	if l.open > l.maxOpen {
		l.maxOpen = l.open
	}

	return id
}

// closed records one Close call and reports whether it was the first.
func (l *Ledger) closed(id uint64) bool {
	l.mu.Lock()
	defer l.mu.Unlock()

	rec := l.byID[id]
	rec.closeCalls++
	l.events = append(l.events, "close:"+rec.name)

	if rec.closeCalls > 1 {
		return false
	}

	rec.closedAt = time.Now()
	l.closeOrder = append(l.closeOrder, rec.name)

	if !rec.host {
		l.open--
	}

	return true
}

// used records one use and reports whether the resource was still open.
func (l *Ledger) used(id uint64) bool {
	l.mu.Lock()
	defer l.mu.Unlock()

	rec := l.byID[id]
	rec.uses++

	if rec.closeCalls > 0 {
		rec.usesClosed++
		l.useAfterClose++
		l.events = append(l.events, "use-after-close:"+rec.name)

		return false
	}

	l.events = append(l.events, "use:"+rec.name)

	return true
}

// Mark appends a caller-defined event, used to order lifecycle events against
// execution milestones such as "run-returned".
func (l *Ledger) Mark(event string) {
	l.mu.Lock()
	defer l.mu.Unlock()

	l.events = append(l.events, event)
}

// OpenCount returns the number of currently open run resources.
func (l *Ledger) OpenCount() int {
	l.mu.Lock()
	defer l.mu.Unlock()

	return l.open
}

// Snapshot copies the current counters.
func (l *Ledger) Snapshot() Snapshot {
	l.mu.Lock()
	defer l.mu.Unlock()

	calls := make(map[string]int, len(l.byID))

	var last time.Time

	for _, rec := range l.byID {
		calls[rec.name] += rec.closeCalls

		if rec.closedAt.After(last) {
			last = rec.closedAt
		}
	}

	return Snapshot{
		LastClose:     last,
		CloseCalls:    calls,
		CloseOrder:    append([]string(nil), l.closeOrder...),
		Events:        append([]string(nil), l.events...),
		Opened:        l.opened,
		Open:          l.open,
		MaxOpen:       l.maxOpen,
		UseAfterClose: l.useAfterClose,
	}
}

// Leaked lists resources that were never closed, sorted by name.
func (s Snapshot) Leaked() []string {
	var out []string

	for name, calls := range s.CloseCalls {
		if calls == 0 {
			out = append(out, name)
		}
	}

	sort.Strings(out)

	return out
}

// DoubleClosed lists resources whose Close was called more than once.
func (s Snapshot) DoubleClosed() []string {
	var out []string

	for name, calls := range s.CloseCalls {
		if calls > 1 {
			out = append(out, name)
		}
	}

	sort.Strings(out)

	return out
}

// IndexOf returns the position of the first matching event, or -1.
func (s Snapshot) IndexOf(event string) int {
	for i, e := range s.Events {
		if e == event {
			return i
		}
	}

	return -1
}

// Summary renders the counters as one stable line.
func (s Snapshot) Summary() string {
	parts := []string{
		fmt.Sprintf("opened=%d", s.Opened),
		fmt.Sprintf("open=%d", s.Open),
		fmt.Sprintf("maxOpen=%d", s.MaxOpen),
	}

	if leaked := s.Leaked(); len(leaked) > 0 {
		parts = append(parts, "leaked="+strings.Join(leaked, ","))
	}

	if doubled := s.DoubleClosed(); len(doubled) > 0 {
		parts = append(parts, "doubleClosed="+strings.Join(doubled, ","))
	}

	if s.UseAfterClose > 0 {
		parts = append(parts, fmt.Sprintf("useAfterClose=%d", s.UseAfterClose))
	}

	return strings.Join(parts, " ")
}
