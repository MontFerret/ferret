package own

import (
	"context"
	"fmt"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// trace is an ordered event log shared by the witnesses of one test. Tests
// assert on order and on physical state at a barrier, never on totals alone.
type trace struct {
	mu     sync.Mutex
	events []string
}

func (t *trace) add(format string, args ...any) {
	t.mu.Lock()
	t.events = append(t.events, fmt.Sprintf(format, args...))
	t.mu.Unlock()
}

func (t *trace) list() []string {
	t.mu.Lock()
	defer t.mu.Unlock()

	return slices.Clone(t.events)
}

// res is a non-idempotent resource witness. Every release attempt is counted;
// a second attempt is recorded as a violation instead of being absorbed.
type res struct {
	t       *trace
	name    string
	opened  atomic.Int32
	closes  atomic.Int32
	entered chan struct{} // closed when the release action starts
	gate    chan struct{} // when non-nil the release action blocks on it
	fail    error
	panics  any
	onClose func()
}

func newRes(t *trace, name string) *res {
	return &res{t: t, name: name, entered: make(chan struct{})}
}

func (r *res) blocked() *res {
	r.gate = make(chan struct{})

	return r
}

func (r *res) release() error {
	n := r.closes.Add(1)
	if n > 1 {
		r.t.add("DOUBLE:%s", r.name)

		return fmt.Errorf("double release of %s", r.name)
	}

	r.t.add("release:%s", r.name)
	close(r.entered)

	if r.onClose != nil {
		r.onClose()
	}

	if r.gate != nil {
		<-r.gate
	}

	r.t.add("released:%s", r.name)

	if r.panics != nil {
		panic(r.panics)
	}

	return r.fail
}

func (r *res) open(context.Context) (*res, func() error, error) {
	r.opened.Add(1)
	r.t.add("open:%s", r.name)

	return r, r.release, nil
}

func (r *res) live() bool { return r.opened.Load() == 1 && r.closes.Load() == 0 }

func mustAcquire(t *testing.T, ctx context.Context, r *res) Grant {
	t.Helper()

	_, g, err := AcquireGrant(ctx, r.open)
	if err != nil {
		t.Fatalf("acquire %s: %v", r.name, err)
	}

	return g
}

func wantEvents(t *testing.T, tr *trace, want ...string) {
	t.Helper()

	if got := tr.list(); !slices.Equal(got, want) {
		t.Fatalf("events\n got: %v\nwant: %v", got, want)
	}
}

func wantNoDouble(t *testing.T, tr *trace) {
	t.Helper()

	for _, e := range tr.list() {
		if len(e) > 7 && e[:7] == "DOUBLE:" {
			t.Fatalf("duplicate release recorded: %s", e)
		}
	}
}

// before reports whether event a precedes event b in the trace.
func before(tr *trace, a, b string) bool {
	events := tr.list()
	ia, ib := slices.Index(events, a), slices.Index(events, b)

	return ia >= 0 && ib >= 0 && ia < ib
}

func wait(t *testing.T, ch <-chan struct{}, what string) {
	t.Helper()

	select {
	case <-ch:
	case <-time.After(10 * time.Second):
		t.Fatalf("timed out waiting for %s", what)
	}
}

// settleWindow gives a goroutine that should be blocked behind a barrier time
// to misbehave. A correct implementation never depends on it: the assertion
// that follows can only fail when the barrier is missing.
func settleWindow() { time.Sleep(20 * time.Millisecond) }

func notDone(t *testing.T, ch <-chan struct{}, what string) {
	t.Helper()

	select {
	case <-ch:
		t.Fatalf("%s completed while its dependency was still blocked", what)
	default:
	}
}
