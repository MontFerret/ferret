package xqualification

import (
	"context"
	"errors"
	"io"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/compiler"
	r "github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/sdk"
	"github.com/MontFerret/ferret/v2/pkg/vm"
)

// A host source that acquires privately while opening and may then fail.
type openingSource struct {
	r.Value
	w     *witness
	fail  error
	rows  int
	saved []context.Context
}

func (s *openingSource) Iterate(ctx context.Context) (r.Iterator, error) {
	s.saved = append(s.saved, ctx)
	if _, _, e := sdk.AcquireGrant(ctx, sdk.Private, s.w.open); e != nil {
		return nil, e
	}
	if s.fail != nil {
		return nil, s.fail
	}
	return &openedRows{left: s.rows}, nil
}

type openedRows struct{ left int }

func (i *openedRows) Next(context.Context) (r.Value, r.Value, error) {
	if i.left == 0 {
		return r.None, r.None, io.EOF
	}
	i.left--
	return r.Int(i.left), r.Int(i.left), nil
}

// A traversal whose source fails while opening has already pushed its
// guard. What the source acquired before failing is released once before
// the run returns, and with it every enclosing traversal. This observes the
// outcome, not which exit released it: the terminal unwind would as well.
func TestOpeningFailureUnwindsGuard(t *testing.T) {
	fault := errors.New("opening failure")
	for _, level := range []compiler.OptimizationLevel{compiler.None, compiler.Basic, compiler.Full} {
		for name, query := range map[string]string{
			"single": "FOR x IN @inner RETURN x",
			"nested": "FOR o IN @outer FOR x IN @inner RETURN x",
		} {
			outer := &openingSource{Value: r.ZeroInt, w: new(witness), rows: 2}
			inner := &openingSource{Value: r.ZeroInt, w: new(witness), fail: fault}
			m, env := program(t, level, query, 2, vm.WithParam("outer", outer), vm.WithParam("inner", inner))
			res, e := m.Run(t.Context(), env)
			if !errors.Is(e, fault) || res != nil {
				t.Fatal(name, level, e)
			}
			inner.w.check(t, 1, 1)
			if name == "nested" {
				outer.w.check(t, 1, 1)
			}
			for _, old := range append(inner.saved, outer.saved...) {
				refused(t, old, sdk.ErrExpiredAuthority)
			}
			// The same VM then runs the same program with a source that opens.
			good := &openingSource{Value: r.ZeroInt, w: new(witness), rows: 1}
			again := &openingSource{Value: r.ZeroInt, w: new(witness), rows: 1}
			env2, e := vm.NewEnvironment([]vm.EnvironmentOption{vm.WithParam("outer", again), vm.WithParam("inner", good)})
			ok(t, e)
			res, e = m.Run(t.Context(), env2)
			ok(t, e)
			good.w.check(t, 1, 1)
			ok(t, res.Close())
			ok(t, m.Close())
		}
	}
}

// The outer source of a nested traversal keeps its private context and the
// grant it acquired there.
type outerSource struct {
	r.Value
	w     *witness
	ctx   context.Context
	grant sdk.Grant
}

func (s *outerSource) Iterate(ctx context.Context) (r.Iterator, error) {
	_, g, e := sdk.AcquireGrant(ctx, sdk.Private, s.w.open)
	if e != nil {
		return nil, e
	}
	s.ctx, s.grant = ctx, g
	return &openedRows{left: 1}, nil
}

// The inner source acquires privately. While it holds that duty, its first
// row tries to release the outer duty through the outer context.
type innerSource struct {
	r.Value
	w     *witness
	outer *outerSource
	early []error
	left  int
}

func (s *innerSource) Iterate(ctx context.Context) (r.Iterator, error) {
	if _, _, e := sdk.AcquireGrant(ctx, sdk.Private, s.w.open); e != nil {
		return nil, e
	}
	s.left = 1
	return s, nil
}

func (s *innerSource) Next(context.Context) (r.Value, r.Value, error) {
	if s.left == 0 {
		return r.None, r.None, io.EOF
	}
	s.left--
	s.early = append(s.early, s.outer.grant.Release(s.outer.ctx))
	return r.Int(1), r.Int(1), nil
}

// A nested host traversal is a scope of the enclosing traversal, although
// the VM hands both the same request context. The enclosing scope therefore
// refuses an early release while the nested one still holds a duty.
func TestNestedTraversalIsEnclosed(t *testing.T) {
	for _, level := range []compiler.OptimizationLevel{compiler.None, compiler.Basic, compiler.Full} {
		outer := &outerSource{Value: r.ZeroInt, w: new(witness)}
		inner := &innerSource{Value: r.ZeroInt, w: new(witness), outer: outer}
		m, env := program(t, level, "FOR o IN @outer FOR x IN @inner RETURN x", 2, vm.WithParam("outer", outer), vm.WithParam("inner", inner))
		res, e := m.Run(t.Context(), env)
		ok(t, e)
		if len(inner.early) != 1 || inner.early[0] != sdk.ErrResourceBusy {
			t.Fatal(level, "early release through the enclosing traversal", inner.early)
		}
		outer.w.check(t, 1, 1)
		inner.w.check(t, 1, 1)
		ok(t, res.Close())
		ok(t, m.Close())
		outer.w.check(t, 1, 1)
		inner.w.check(t, 1, 1)
	}
}
