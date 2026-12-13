package xqualification

import (
	"context"
	"errors"
	"io"
	"runtime"
	"testing"
	"weak"

	"github.com/MontFerret/ferret/v2/pkg/compiler"
	r "github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/sdk"
	"github.com/MontFerret/ferret/v2/pkg/stdlib/collections"
	"github.com/MontFerret/ferret/v2/pkg/vm"
)

type retainedSource struct {
	r.Value
	ctx context.Context
	ref weak.Pointer[payload]
	w   witness
}

type retainedCursor struct{ data *payload }

func (c *retainedCursor) Next(context.Context) (r.Value, r.Value, error) {
	runtime.KeepAlive(c.data)
	return r.None, r.None, io.EOF
}

func (s *retainedSource) Iterate(ctx context.Context) (r.Iterator, error) {
	s.ctx = ctx
	it, _, err := sdk.AcquireGrant(ctx, sdk.Private, func(context.Context) (*retainedCursor, func() error, error) {
		p := new(payload)
		s.ref = weak.Make(p)
		_, close, _ := s.w.open(ctx)
		return &retainedCursor{p}, close, nil
	})
	return it, err
}

func TestVMRetainedGuard(t *testing.T) {
	s := &retainedSource{Value: r.ZeroInt}
	m, env := program(t, compiler.Full, "RETURN (FOR x IN @src RETURN x)", 1, vm.WithParam("src", s))
	res, err := m.Run(t.Context(), env)
	ok(t, err)
	s.w.check(t, 1, 1)
	refused(t, s.ctx, sdk.ErrExpiredAuthority)
	runtime.GC()
	runtime.GC()
	if s.ref.Value() != nil {
		t.Fatal("expired guard retained cursor payload")
	}
	runtime.KeepAlive(s.ctx)
	ok(t, res.Close())
	ok(t, m.Close())
}

type faultSource struct {
	r.Value
	w                   witness
	readErr, releaseErr error
}

func (s *faultSource) Iterate(ctx context.Context) (r.Iterator, error) {
	_, _, err := sdk.AcquireGrant(ctx, sdk.Private, func(ctx context.Context) (int, func() error, error) {
		_, release, _ := s.w.open(ctx)
		return 1, func() error { return errors.Join(release(), s.releaseErr) }, nil
	})
	return s, err
}
func (s *faultSource) Next(context.Context) (r.Value, r.Value, error) {
	return r.None, r.None, s.readErr
}

func TestExplicitTraversalErrors(t *testing.T) {
	for _, read := range []error{io.EOF, injected} {
		c, end := sdk.Standalone(t.Context(), 1)
		s := &faultSource{Value: r.ZeroInt, readErr: read, releaseErr: errors.New("release failure")}
		_, err := collections.Count(c, s)
		want(t, err, s.releaseErr)
		if read != io.EOF {
			want(t, err, read)
		}
		s.w.check(t, 1, 1)
		ok(t, end())
		s.w.check(t, 1, 1)
	}
}
