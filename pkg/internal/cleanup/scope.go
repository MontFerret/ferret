package cleanup

import (
	"context"
	"errors"
	"sync"
)

type (
	// Scope collects the cleanup failures of one execution boundary that
	// could not be returned because a panic was unwinding. The boundary takes
	// them when it completes: it joins them to the error it returns, or
	// reports them before a panic propagates. A scope holds only actual failures of
	// one active boundary and is sealed when that boundary ends, so nothing it held
	// can reach a later execution.
	Scope struct {
		reporter func(error)
		pending  []error
		mu       sync.Mutex
		sealed   bool
	}

	scopeKey struct{}

	scopedContext struct {
		context.Context
		scope *Scope
	}

	scopedContextWithAfterFunc struct {
		scopedContext
		afterFuncHook
	}

	afterFuncHook interface {
		AfterFunc(func()) func() bool
	}

	contextWithAfterFunc struct {
		context.Context
		afterFuncHook
	}
)

// NewScope creates an open scope whose late deposits are
// reported through reporter (nil selects the fallback).
func NewScope(reporter func(error)) *Scope {
	return &Scope{reporter: reporter}
}

// Init prepares an embedded zero scope. It must precede any sharing.
func (s *Scope) Init(reporter func(error)) {
	s.reporter = reporter
}

// Reporter returns the immutable delivery policy for a child boundary.
func (s *Scope) Reporter() func(error) { return s.reporter }

// Defer records one cleanup failure for the owning boundary. A nil err is
// ignored. Once the scope is sealed the failure has no boundary left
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

	if s.sealed {
		s.mu.Unlock()
		Report(s.reporter, err)

		return
	}

	s.pending = append(s.pending, err)
	s.mu.Unlock()
}

// Take drains failures already incurred by this boundary while leaving it
// open for additional work.
func (s *Scope) Take() error {
	s.mu.Lock()
	pending := s.pending
	s.pending = nil
	s.mu.Unlock()
	return errors.Join(pending...)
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
	if ctx == nil {
		panic("nil parent context")
	}

	base := scopedContext{Context: ctx, scope: scope}
	if hook, ok := ctx.(afterFuncHook); ok {
		return &scopedContextWithAfterFunc{base, hook}
	}

	return &base
}

func (c *scopedContext) Value(key any) any {
	if IsScopeKey(key) {
		return c.scope
	}

	return c.Context.Value(key)
}

// PreserveAfterFunc restores the parent's optional hook after value-only
// decoration. Both contexts must have the same cancellation lifetime.
func PreserveAfterFunc(ctx, parent context.Context) context.Context {
	if hook, ok := parent.(afterFuncHook); ok {
		return &contextWithAfterFunc{ctx, hook}
	}

	return ctx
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
		*err = WithFailures(*err, closeErr)
	default:
		Unwinding(ctx, closeErr)
	}
}

// Finish settles work that may have called private operations. Callers set
// returned immediately before returning their ordinary result.
func Finish(scope *Scope, reporter func(error), returned bool, err *error) {
	if secondary := scope.Seal(); secondary != nil {
		if returned {
			*err = WithFailures(*err, secondary)
		} else {
			Report(reporter, secondary)
		}
	}
}
