//go:build ownx2d_managed

// Package fixture is the host side of the OWN.X2d experiments: instrumented
// physical resources and providers that implement the released runtime
// interfaces with their released method sets. It uses only the additive
// pkg/sdk helpers of the patched export, never the VM or a counterpart
// interface.
package fixture

import (
	"context"
	"errors"
	"fmt"
	"hash/fnv"
	"slices"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/sdk"
)

type (
	// World records every physical open and every release attempt in order.
	World struct {
		// App is an application resource. Providers lend it and never own it.
		App *Handle

		hooks    map[string]Hook
		events   []string
		retained []context.Context
		opens    atomic.Int64
		closes   atomic.Int64
		starts   atomic.Int64
		mu       sync.Mutex
	}

	// Hook is test-supplied native behavior.
	Hook func(ctx context.Context, arg runtime.Value) (runtime.Value, error)

	// Handle is one physical resource. Its release is deliberately not
	// idempotent: every attempt is counted, and a second one is recorded as
	// a violation in the world's event log instead of being absorbed.
	Handle struct {
		w          *World
		ReleaseErr error
		Name       string
		released   atomic.Int32
	}

	// Conn is the FQL view of a handle. It has no Close method.
	Conn struct {
		H *Handle
	}

	// Lease is a view that also carries its duty, for early release.
	Lease struct {
		Grant sdk.Grant
		Conn
	}
)

var (
	// ErrBoom is the injected provider failure.
	ErrBoom = errors.New("fixture: boom")

	// ErrCleanup is the injected failure of a release action.
	ErrCleanup = errors.New("fixture: cleanup failed")

	// ErrReleased is returned when a view is used after its release.
	ErrReleased = errors.New("fixture: resource was released")
)

// NewWorld creates a world with one open application resource.
func NewWorld() *World {
	w := &World{}
	w.App = &Handle{w: w, Name: "app"}

	return w
}

// Log appends an event.
func (w *World) Log(format string, args ...any) {
	w.mu.Lock()
	w.events = append(w.events, fmt.Sprintf(format, args...))
	w.mu.Unlock()
}

// Events returns the ordered event log.
func (w *World) Events() []string {
	w.mu.Lock()
	defer w.mu.Unlock()

	return slices.Clone(w.events)
}

// Before reports whether event a was recorded before event b.
func (w *World) Before(a, b string) bool {
	events := w.Events()
	ia, ib := slices.Index(events, a), slices.Index(events, b)

	return ia >= 0 && ib >= 0 && ia < ib
}

// Doubles returns the names released more than once.
func (w *World) Doubles() []string {
	var out []string

	for _, e := range w.Events() {
		if name, ok := strings.CutPrefix(e, "DOUBLE:"); ok {
			out = append(out, name)
		}
	}

	return out
}

// Released reports how many release attempts the named handle received.
func (w *World) Released(name string) int {
	n := 0

	for _, e := range w.Events() {
		if e == "release:"+name || e == "DOUBLE:"+name {
			n++
		}
	}

	return n
}

// Open is the factory body for a fresh handle: the view and its explicit
// release action. It counts the factory entry.
func (w *World) Open(name string) func(context.Context) (*Handle, func() error, error) {
	return func(context.Context) (*Handle, func() error, error) {
		w.starts.Add(1)
		w.opens.Add(1)
		w.Log("open:%s", name)

		h := &Handle{w: w, Name: name}

		return h, h.Release, nil
	}
}

// Starts is the number of factories entered.
func (w *World) Starts() int { return int(w.starts.Load()) }

// Opens is the number of physical opens.
func (w *World) Opens() int { return int(w.opens.Load()) }

// Closes is the number of release attempts.
func (w *World) Closes() int { return int(w.closes.Load()) }

// Active is the number of handles opened and not yet released.
func (w *World) Active() int { return int(w.opens.Load() - w.closes.Load()) }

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

// Release is the explicit release action of the handle.
func (h *Handle) Release() error {
	h.w.closes.Add(1)

	if h.released.Add(1) > 1 {
		h.w.Log("DOUBLE:%s", h.Name)

		return fmt.Errorf("fixture: %s released twice", h.Name)
	}

	h.w.Log("release:%s", h.Name)

	return h.ReleaseErr
}

// Use fails when the physical resource is gone.
func (h *Handle) Use() error {
	if h.released.Load() != 0 {
		return fmt.Errorf("%s: %w", h.Name, ErrReleased)
	}

	return nil
}

// Attempts reports the number of release attempts.
func (h *Handle) Attempts() int { return int(h.released.Load()) }

func (c *Conn) String() string      { return "conn(" + c.H.Name + ")" }
func (c *Conn) Copy() runtime.Value { return c }

func (l *Lease) Copy() runtime.Value { return l }
func (c *Conn) Hash() uint64         { return hashOf(c.H.Name) }

func hashOf(s string) uint64 {
	h := fnv.New64a()
	_, _ = h.Write([]byte(s))

	return h.Sum64()
}
