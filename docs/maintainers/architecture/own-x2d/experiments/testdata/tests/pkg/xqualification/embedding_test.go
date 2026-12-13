package xqualification

import (
	"context"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/compiler"
	"github.com/MontFerret/ferret/v2/pkg/engine"
	r "github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/sdk"
	src "github.com/MontFerret/ferret/v2/pkg/source"
	"github.com/MontFerret/ferret/v2/pkg/vm"
)

func TestEmbeddingRefusal(t *testing.T) {
	m, env := program(t, compiler.Full, "RETURN 1", 1)
	res, err := m.Run(t.Context(), env)
	ok(t, err)
	ok(t, m.Close())
	w, other := new(witness), new(witness)
	_, fn, _ := w.open(t.Context())
	_, fn2, _ := other.open(t.Context())
	g, h := sdk.NewGrant(fn), sdk.NewGrant(fn2)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	want(t, vm.TransferToResult(ctx, res, g), context.Canceled)
	w.check(t, 1, 0)
	ok(t, vm.TransferToResult(t.Context(), res, g))
	want(t, vm.TransferToResult(t.Context(), res, g), sdk.ErrInvalidGrant)
	want(t, vm.TransferToResult(t.Context(), res, h), sdk.ErrResourceLimit)
	w.check(t, 1, 0)
	other.check(t, 1, 0)
	ok(t, res.Close())
	w.check(t, 1, 1)
	other.check(t, 1, 0)
	ok(t, h.Release(ctx))
	other.check(t, 1, 1)
}

type brokenEncoding struct{ r.Value }

func (*brokenEncoding) MarshalJSON() ([]byte, error) { panic("encoder panic") }

func TestEmbeddingPanic(t *testing.T) {
	w := new(witness)
	eng, err := engine.New(engine.WithFunctionsRegistrar(func(ns r.Namespace) {
		ns.Function().A0().Add("OPENX", func(ctx context.Context) (r.Value, error) {
			_, err := sdk.Acquire(ctx, w.open)
			return &brokenEncoding{r.Int(3)}, err
		})
	}))
	ok(t, err)
	func() {
		defer func() {
			if p := recover(); p != "encoder panic" {
				t.Fatal("encoder panic", p)
			}
		}()
		_, _ = eng.Run(t.Context(), src.NewAnonymous("RETURN OPENX()"))
	}()
	w.check(t, 1, 1)
	ok(t, eng.Close())
	w.check(t, 1, 1)
}
