//go:build ownx2d_managed

// Package extmod stands for a third-party module. It defines its own
// context-aware capability interfaces, which Ferret has never heard of, and
// acquires through them. It imports the released runtime package and the
// additive SDK helpers only: no VM package, no owner type, no managed
// counterpart interface, and no registration of its interfaces with Ferret.
package extmod

import (
	"context"
	"errors"
	"hash/fnv"
	"sync/atomic"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/sdk"
)

type (
	// Fetcher is the module's own capability.
	Fetcher interface {
		Fetch(ctx context.Context, id string) (*Session, error)
	}

	// Scanner is a second capability of the module's own design: it opens a
	// cursor that the caller reads to the end. Nothing in Ferret knows it.
	Scanner interface {
		Scan(ctx context.Context) (Cursor, error)
	}

	// Cursor is the module's own cursor shape. It has no Close method.
	Cursor interface {
		Read(ctx context.Context) (string, bool, error)
	}

	// Session is the module's physical resource. Its release is not
	// idempotent: every attempt is counted.
	Session struct {
		backend  *Backend
		ID       string
		released atomic.Int32
	}

	// Backend opens one fresh session per fetch and one per scan.
	Backend struct {
		Opens    atomic.Int64
		Releases atomic.Int64
		Doubles  atomic.Int64
	}

	// Shared lends one application-owned session.
	Shared struct {
		Session *Session
	}

	// View is the FQL value of a session.
	View struct {
		S *Session
	}

	scan struct {
		session *Session
		left    int
	}
)

var (
	// ErrReleased reports use of a released session.
	ErrReleased = errors.New("extmod: session is released")

	_ Fetcher = (*Backend)(nil)
	_ Fetcher = (*Shared)(nil)
	_ Scanner = (*Backend)(nil)
)

func (b *Backend) open(id string) func(context.Context) (*Session, func() error, error) {
	return func(context.Context) (*Session, func() error, error) {
		b.Opens.Add(1)

		s := &Session{backend: b, ID: id}

		return s, s.release, nil
	}
}

// Fetch acquires a fresh session under whatever authority ctx carries.
func (b *Backend) Fetch(ctx context.Context, id string) (*Session, error) {
	return sdk.Acquire(ctx, b.open(id))
}

// Scan opens a cursor backed by a fresh session.
func (b *Backend) Scan(ctx context.Context) (Cursor, error) {
	s, err := sdk.Acquire(ctx, b.open("scan"))
	if err != nil {
		return nil, err
	}

	return &scan{session: s, left: 3}, nil
}

// Fetch lends the shared session and registers nothing.
func (s *Shared) Fetch(context.Context, string) (*Session, error) {
	return s.Session, nil
}

func (s *Session) release() error {
	if s.released.Add(1) > 1 {
		s.backend.Doubles.Add(1)

		return errors.New("extmod: session released twice")
	}

	s.backend.Releases.Add(1)

	return nil
}

// Released reports the number of release attempts.
func (s *Session) Released() int { return int(s.released.Load()) }

func (c *scan) Read(context.Context) (string, bool, error) {
	if c.session.Released() != 0 {
		return "", false, ErrReleased
	}

	if c.left == 0 {
		return "", false, nil
	}

	c.left--

	return "row", true, nil
}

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

// Register installs FETCH(id), FETCH_STATE(view) and SCAN_COUNT().
func Register(fns runtime.FunctionDefs, fetcher Fetcher, scanner Scanner) {
	fns.A0().
		Add("SCAN_COUNT", func(ctx context.Context) (runtime.Value, error) {
			n, err := CountRows(ctx, scanner)

			return runtime.NewInt(n), err
		})

	fns.A1().
		Add("FETCH", func(ctx context.Context, id runtime.Value) (runtime.Value, error) {
			return resolve(ctx, fetcher, id.String())
		}).
		Add("FETCH_STATE", func(_ context.Context, v runtime.Value) (runtime.Value, error) {
			view, ok := v.(*View)
			if !ok {
				return runtime.None, errors.New("not a session")
			}

			if view.S.Released() != 0 {
				return runtime.None, ErrReleased
			}

			return runtime.NewString(view.S.ID), nil
		})
}

// CountRows is the module's own consumer of its own interface. The scan is
// temporary work, so the module gives it an operation-local lifetime. It
// needs no knowledge of what Scan acquires.
func CountRows(ctx context.Context, scanner Scanner) (int, error) {
	n := 0

	err := sdk.Scope(ctx, func(ctx context.Context) error {
		cursor, err := scanner.Scan(ctx)
		if err != nil {
			return err
		}

		for {
			_, ok, err := cursor.Read(ctx)
			if err != nil {
				return err
			}

			if !ok {
				return nil
			}

			n++
		}
	})

	return n, err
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
