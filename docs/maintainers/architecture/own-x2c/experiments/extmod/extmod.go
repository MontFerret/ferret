// Package extmod stands for a third-party module. It defines its own
// context-aware capability interface, which Ferret has never heard of, and
// acquires through it. It imports the proposed sdkx helpers and the released
// runtime package only: no VM, no owner, no managed counterpart interface.
package extmod

import (
	"context"
	"errors"
	"hash/fnv"
	"sync/atomic"

	"github.com/MontFerret/ferret/v2/pkg/runtime"

	"github.com/MontFerret/ferret/v2/docs/maintainers/architecture/own-x2c/experiments/sdkx"
)

type (
	// Fetcher is the module's own capability. Ferret needs no counterpart.
	Fetcher interface {
		Fetch(ctx context.Context, id string) (*Session, error)
	}

	// Session is the module's physical resource.
	Session struct {
		backend *Backend
		ID      string
		closed  atomic.Int32
	}

	// Backend opens one fresh session per fetch.
	Backend struct {
		Opens  atomic.Int64
		Closes atomic.Int64
	}

	// Shared lends one application-owned session.
	Shared struct {
		Session *Session
	}

	// View is the FQL value of a session.
	View struct {
		S *Session
	}
)

// ErrClosed reports use of a closed session.
var ErrClosed = errors.New("extmod: session is closed")

// Fetch acquires a fresh session under whatever authority ctx carries.
func (b *Backend) Fetch(ctx context.Context, id string) (*Session, error) {
	return sdkx.Acquire(ctx, func(context.Context) (*Session, error) {
		b.Opens.Add(1)

		return &Session{backend: b, ID: id}, nil
	})
}

// Fetch lends the shared session and registers nothing.
func (s *Shared) Fetch(context.Context, string) (*Session, error) {
	return s.Session, nil
}

// Close releases the session.
func (s *Session) Close() error {
	s.closed.Add(1)

	if s.backend != nil {
		s.backend.Closes.Add(1)
	}

	return nil
}

// Closed reports the number of close attempts.
func (s *Session) Closed() int { return int(s.closed.Load()) }

func (v *View) String() string      { return "session(" + v.S.ID + ")" }
func (v *View) Copy() runtime.Value { return v }

func (v *View) Hash() uint64 {
	h := fnv.New64a()
	_, _ = h.Write([]byte(v.S.ID))

	return h.Sum64()
}

// Get makes the view a KeyReadable: reading "peer" fetches again through the
// custom interface, so the acquisition is reached getter, helper, interface.
func (v *View) Get(ctx context.Context, key runtime.Value) (runtime.Value, error) {
	if key.String() != "peer" {
		return runtime.None, nil
	}

	return resolve(ctx, v.S.backend, v.S.ID+"/peer")
}

// Register installs FETCH(id) and FETCH_STATE(view).
func Register(fns runtime.FunctionDefs, fetcher Fetcher) {
	fns.A1().
		Add("FETCH", func(ctx context.Context, id runtime.Value) (runtime.Value, error) {
			return resolve(ctx, fetcher, id.String())
		}).
		Add("FETCH_STATE", func(_ context.Context, v runtime.Value) (runtime.Value, error) {
			view, ok := v.(*View)
			if !ok {
				return runtime.None, errors.New("not a session")
			}

			if view.S.Closed() != 0 {
				return runtime.None, ErrClosed
			}

			return runtime.NewString(view.S.ID), nil
		})
}

// resolve is an ordinary helper between the native function and the
// interface. It only forwards the context.
func resolve(ctx context.Context, fetcher Fetcher, id string) (runtime.Value, error) {
	if fetcher == nil {
		return runtime.None, errors.New("extmod: no fetcher")
	}

	session, err := fetcher.Fetch(ctx, id)
	if err != nil {
		return runtime.None, err
	}

	return &View{S: session}, nil
}
