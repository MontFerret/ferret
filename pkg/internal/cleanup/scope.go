package cleanup

import (
	"context"
	"errors"
	"sync"
)

// maxPending bounds the failures one scope holds for its boundary. Further
// deposits are reported at once instead of being queued or dropped.
const maxPending = 64

type (
	// Scope collects the cleanup failures of one execution boundary that
	// could not be returned because a panic was unwinding. The boundary takes
	// them when it completes: it joins them to the error it returns, or
	// reports them before a panic propagates. A scope is bounded, belongs to
	// one boundary and is sealed when that boundary ends, so nothing it held
	// can reach a later execution.
	Scope struct {
		reporter func(error)
		pending  []error
		mu       sync.Mutex
		sealed   bool
	}

	scopeKey struct{}
)

// NewScope creates an open scope whose overflow and late deposits are
// reported through reporter (nil selects the fallback).
func NewScope(reporter func(error)) *Scope {
	return &Scope{reporter: reporter}
}

// Init prepares an embedded zero scope. It must precede any sharing.
func (s *Scope) Init(reporter func(error)) {
	s.reporter = reporter
}

// Reporter returns the route this scope reports through.
func (s *Scope) Reporter() func(error) {
	if s == nil {
		return nil
	}

	return s.reporter
}

// Defer records one cleanup failure for the owning boundary. A nil err is
// ignored. Once the scope is sealed or full the failure has no boundary left
// to return it, so it is reported immediately. No reporter runs under the
// scope lock.
func (s *Scope) Defer(err error) {
	if err == nil {
		return
	}

	if s == nil {
		Report(nil, err)

		return
	}

	s.mu.Lock()

	if s.sealed || len(s.pending) >= maxPending {
		s.mu.Unlock()
		Report(s.reporter, err)

		return
	}

	s.pending = append(s.pending, err)
	s.mu.Unlock()
}

// Len returns a mark for TakeSince: the number of failures currently held.
func (s *Scope) Len() int {
	if s == nil {
		return 0
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	return len(s.pending)
}

// TakeSince removes and joins, in deposit order, the failures recorded at or
// after mark. Earlier entries stay for the enclosing boundary that owns them.
// Each occurrence is returned once, also when several share an error value.
func (s *Scope) TakeSince(mark int) error {
	if s == nil {
		return nil
	}

	s.mu.Lock()

	if mark < 0 {
		mark = 0
	}

	if mark >= len(s.pending) {
		s.mu.Unlock()

		return nil
	}

	taken := make([]error, len(s.pending)-mark)
	copy(taken, s.pending[mark:])
	clear(s.pending[mark:])
	s.pending = s.pending[:mark]
	s.mu.Unlock()

	return errors.Join(taken...)
}

// Seal ends the owning boundary. It returns what was still pending and makes
// every later deposit report directly instead of waiting for a boundary that
// no longer exists.
func (s *Scope) Seal() error {
	if s == nil {
		return nil
	}

	s.mu.Lock()
	taken := s.pending
	s.pending = nil
	s.sealed = true
	s.mu.Unlock()

	return errors.Join(taken...)
}

// WithScope returns a context whose operations deposit into scope.
func WithScope(ctx context.Context, scope *Scope) context.Context {
	return context.WithValue(ctx, scopeKey{}, scope)
}

// IsScopeKey reports whether a context Value lookup asks for the scope. A
// context type that carries a scope itself answers it with that scope.
func IsScopeKey(key any) bool {
	_, ok := key.(scopeKey)

	return ok
}

// ScopeOf returns the nearest scope ctx carries, or nil. Holding a scope
// confers nothing but a place to record a cleanup failure.
func ScopeOf(ctx context.Context) *Scope {
	if ctx == nil {
		return nil
	}

	scope, _ := ctx.Value(scopeKey{}).(*Scope)

	return scope
}

// Unwinding delivers a cleanup failure that its operation cannot return
// because a panic is unwinding through it. The enclosing boundary receives it
// when ctx carries a scope. A standalone Go operation has no such boundary
// and uses the fallback.
func Unwinding(ctx context.Context, err error) {
	if err == nil {
		return
	}

	if scope := ScopeOf(ctx); scope != nil {
		scope.Defer(err)

		return
	}

	Report(nil, err)
}

// Settle delivers closeErr, the result of the one cleanup attempt a private
// operation makes when it ends. returned reports whether the operation's work
// returned normally: then the failure is joined after *err, the operation's
// own result. Otherwise a panic, or runtime.Goexit, is unwinding through the
// operation and nothing it assigns can be returned, so the failure goes to the
// boundary ctx belongs to. The operation never recovers the panic, which
// continues with its original payload and traceback.
func Settle(ctx context.Context, returned bool, err *error, closeErr error) {
	switch {
	case closeErr == nil:
	case returned:
		*err = errors.Join(*err, closeErr)
	default:
		Unwinding(ctx, closeErr)
	}
}
