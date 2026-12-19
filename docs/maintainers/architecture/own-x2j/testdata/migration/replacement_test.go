package xqualification

import (
	"context"
	"errors"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/compiler"
	r "github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/sdk"
	src "github.com/MontFerret/ferret/v2/pkg/source"
	"github.com/MontFerret/ferret/v2/pkg/vm"
)

func TestJFrameFailure(t *testing.T) {
	primary, cleanup := errors.New("callee"), errors.New("release")
	for _, level := range []compiler.OptimizationLevel{compiler.None, compiler.Basic, compiler.Full} {
		t.Run(level.String(), func(t *testing.T) {
			var v *legacyFile
			var used bool
			m, env := program(t, level, `FUNC finalj(x) { RETURN FAILJ(x) }
FUNC forwardj() { LET x = MAKEJ() RETURN finalj(x) }
RETURN forwardj()`, 1,
				vm.WithFunction("MAKEJ", func(c context.Context, _ ...r.Value) (r.Value, error) {
					return sdk.Acquire(c, func(context.Context) (r.Value, func() error, error) {
						v = &legacyFile{Value: r.Int(7), data: []byte("live"), fault: cleanup}
						return v, v.Close, nil
					})
				}),
				vm.WithFunction("FAILJ", func(_ context.Context, args ...r.Value) (r.Value, error) {
					used = len(args) == 1 && args[0] == v && v.read() == "live"
					return r.None, primary
				}))
			res, err := m.Run(t.Context(), env)
			ok(t, m.Close())
			if v == nil || res != nil || !errors.Is(err, primary) || !used || v.attempts != 1 || v.read() != "" {
				t.Fatalf("use=%v result=%v err=%v backing=%#v", used, res, err, v)
			}
			t.Logf("last use=%v attempts=%d primary=%t cleanup=%t", used, v.attempts, errors.Is(err, primary), errors.Is(err, cleanup))
			// Preserve the old public error assertion independently of the obsolete register test.
			if errors.Is(err, cleanup) {
				t.Error("cleanup error changed raw execution error reporting")
			}
		})
	}
}

func TestJReturnBorrow(t *testing.T) {
	loan := &legacyFile{Value: r.Int(3), data: []byte("loan")}
	var discarded *legacyFile
	var read bool
	m, env := program(t, compiler.Full, `FUNC passj(a,b,loan) { SEEJ(a,b) RETURN loan }
 LET v = MAKEJ()
 RETURN passj(v,v,@input)`, 1, vm.WithParam("input", loan),
		vm.WithFunction("MAKEJ", func(c context.Context, _ ...r.Value) (r.Value, error) {
			return sdk.Acquire(c, func(context.Context) (r.Value, func() error, error) {
				discarded = &legacyFile{Value: r.Int(4), data: []byte("alias")}
				return discarded, discarded.Close, nil
			})
		}), vm.WithFunction("SEEJ", func(_ context.Context, args ...r.Value) (r.Value, error) {
			read = len(args) == 2 && args[0] == discarded && args[1] == discarded && discarded.read() == "alias"
			return r.None, nil
		}))
	res, err := m.Run(t.Context(), env)
	ok(t, err)
	ok(t, m.Close())
	if !read || res.Root() != loan || loan.read() != "loan" || discarded.read() != "alias" {
		t.Fatal("alias or loan lost")
	}
	ok(t, res.Close())
	if loan.read() != "loan" || loan.attempts != 0 || discarded.read() != "" || discarded.attempts != 1 {
		t.Fatal("incorrect settlement")
	}
	t.Log("both aliases read, discarded publication held through handoff, one release at close, returned loan still readable")
}

func TestJPoolStale(t *testing.T) {
	c, err := compiler.New()
	ok(t, err)
	p, err := c.Compile(t.Context(), src.NewAnonymous("RETURN MAKEJ()"))
	ok(t, err)
	pool := vm.NewPoolWithLimits(p, 1, 1)
	var stale context.Context
	var values []*legacyFile
	starts := 0
	env, err := vm.NewEnvironment([]vm.EnvironmentOption{vm.WithFunction("MAKEJ", func(c context.Context, _ ...r.Value) (r.Value, error) {
		open := func(context.Context) (r.Value, func() error, error) {
			starts++
			v := &legacyFile{Value: r.Int(starts), data: []byte("pool")}
			values = append(values, v)
			return v, v.Close, nil
		}
		if stale != nil {
			_, e := sdk.Acquire(stale, open)
			want(t, e, sdk.ErrExpiredAuthority)
		}
		stale = c
		return sdk.Acquire(c, open)
	})})
	ok(t, err)
	var prior *vm.VM
	for i := range 2 {
		m, err := pool.Acquire()
		ok(t, err)
		if i > 0 && prior != m {
			t.Fatal("no reuse")
		}
		res, err := m.Run(t.Context(), env)
		ok(t, err)
		pool.Release(m)
		prior = m
		if i == 1 {
			ok(t, pool.Close())
			if values[0].read() != "" {
				t.Fatal("revived backing")
			}
		}
		if starts != i+1 || values[i].read() != "pool" {
			t.Fatal("stale factory or early close")
		}
		ok(t, res.Close())
		if values[i].attempts != 1 || values[i].read() != "" {
			t.Fatal("stale view passed")
		}
	}
	t.Log("one VM reused, stale acquisition refused before open, idle shutdown preserved live result, each backing released once")
}
