// Package fixture is the host side of the OWN.X2c experiments: instrumented
// physical resources and providers that implement the released runtime
// interfaces unchanged. It imports only the proposed sdkx helpers, never the
// owner, the VM or any managed counterpart interface.
package fixture

import (
	"context"
	"errors"
	"fmt"
	"hash/fnv"
	"sync"
	"sync/atomic"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

type (
	// World counts physical opens and closes and records their order.
	World struct {
		// App is an application resource. Providers lend it and never own it.
		App *Handle

		hooks    map[string]Hook
		order    []string
		retained []context.Context
		opens    atomic.Int64
		closes   atomic.Int64
		starts   atomic.Int64
		mu       sync.Mutex
	}

	// Hook is test-supplied native behavior with the released signature shape.
	Hook func(ctx context.Context, arg runtime.Value) (runtime.Value, error)

	// Handle is one physical resource. It is an io.Closer and deliberately not
	// a runtime.Value: FQL sees views of it.
	Handle struct {
		w        *World
		CloseErr error
		Name     string
		closed   atomic.Int32
	}

	// Conn is the FQL view of a handle. It has no Close method, so the
	// baseline's shape-based tracking ignores it.
	Conn struct {
		H *Handle
	}
)

// ErrClosed is returned when a view is used after its handle was closed.
var ErrClosed = errors.New("fixture: resource is closed")

// NewWorld creates a world with one open application resource.
func NewWorld() *World {
	w := &World{}
	w.App = &Handle{w: w, Name: "app"}

	return w
}

// Open is the factory body for a fresh handle. It counts the factory entry.
func (w *World) Open(name string) func(context.Context) (*Handle, error) {
	return func(context.Context) (*Handle, error) {
		w.starts.Add(1)
		w.opens.Add(1)

		return &Handle{w: w, Name: name}, nil
	}
}

// Starts is the number of factories entered.
func (w *World) Starts() int { return int(w.starts.Load()) }

// Opens is the number of physical opens.
func (w *World) Opens() int { return int(w.opens.Load()) }

// Closes is the number of physical close attempts.
func (w *World) Closes() int { return int(w.closes.Load()) }

// Active is the number of handles opened and not yet closed.
func (w *World) Active() int { return int(w.opens.Load() - w.closes.Load()) }

// Order returns the names of closed handles in close order.
func (w *World) Order() []string {
	w.mu.Lock()
	defer w.mu.Unlock()

	return append([]string(nil), w.order...)
}

// ClosedCount reports how many times the named handle was closed.
func (w *World) ClosedCount(name string) int {
	w.mu.Lock()
	defer w.mu.Unlock()

	n := 0

	for _, closed := range w.order {
		if closed == name {
			n++
		}
	}

	return n
}

// SetHook installs the behavior of HOOK(name, arg).
func (w *World) SetHook(name string, hook Hook) {
	w.mu.Lock()
	defer w.mu.Unlock()

	if w.hooks == nil {
		w.hooks = make(map[string]Hook)
	}

	w.hooks[name] = hook
}

func (w *World) hook(name string) Hook {
	w.mu.Lock()
	defer w.mu.Unlock()

	return w.hooks[name]
}

// Retain saves a context past the call that received it.
func (w *World) Retain(ctx context.Context) {
	w.mu.Lock()
	w.retained = append(w.retained, ctx)
	w.mu.Unlock()
}

// Retained returns the i-th saved context.
func (w *World) Retained(i int) context.Context {
	w.mu.Lock()
	defer w.mu.Unlock()

	if i >= len(w.retained) {
		return nil
	}

	return w.retained[i]
}

// Close releases the physical resource and records the attempt.
func (h *Handle) Close() error {
	h.closed.Add(1)
	h.w.closes.Add(1)
	h.w.mu.Lock()
	h.w.order = append(h.w.order, h.Name)
	h.w.mu.Unlock()

	return h.CloseErr
}

// Use fails when the physical resource is gone.
func (h *Handle) Use() error {
	if h.closed.Load() != 0 {
		return fmt.Errorf("%s: %w", h.Name, ErrClosed)
	}

	return nil
}

// Closed reports the number of close attempts.
func (h *Handle) Closed() int { return int(h.closed.Load()) }

func (c *Conn) String() string      { return "conn(" + c.H.Name + ")" }
func (c *Conn) Copy() runtime.Value { return c }
func (c *Conn) Hash() uint64        { return hashOf(c.H.Name) }

func hashOf(s string) uint64 {
	h := fnv.New64a()
	_, _ = h.Write([]byte(s))

	return h.Sum64()
}
