package partner

import (
	"context"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/engine"
	r "github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/sdk"
	"github.com/MontFerret/ferret/v2/pkg/source"
)

type (
	catalog interface {
		Resolve(context.Context, r.Int) (r.Int, error)
	}
	adapter struct {
		r.Value
		opens, closes int
	}
	token struct{}
)

func (a *adapter) Get(c context.Context, key r.Value) (r.Value, error) {
	return sdk.Acquire(c, func(context.Context) (r.Int, func() error, error) {
		a.opens++
		return r.Int(7), func() error { a.closes++; return nil }, nil
	})
}

func (a *adapter) Resolve(c context.Context, id r.Int) (r.Int, error) {
	var p r.KeyReadable = a
	v, e := p.Get(context.WithValue(c, token{}, id), id)
	if e != nil {
		return 0, e
	}
	return v.(r.Int), nil
}

func TestCX12Catalog(t *testing.T) {
	a := &adapter{Value: r.Int(5)}
	var client catalog = a
	eng, e := engine.New(engine.WithFunctionsRegistrar(func(ns r.Namespace) {
		ns.Function().A1().Add("CATALOGX", sdk.Bind1(client.Resolve))
	}))
	if e != nil {
		t.Fatal(e)
	}
	defer eng.Close()
	out, e := eng.Run(t.Context(), source.NewAnonymous("RETURN CATALOGX(1)"))
	if e != nil {
		t.Fatal(e)
	}
	body, e := out.Collect(t.Context())
	if e != nil || string(body.Data) != "7" || a.opens != 1 || a.closes != 1 {
		t.Fatal(body, e, a)
	}
	if e = out.Close(); e != nil {
		t.Fatal(e)
	}
	if _, e = client.Resolve(context.Background(), 1); e != sdk.ErrMissingAuthority || a.opens != 1 {
		t.Fatal(e)
	}
}

// Embedding the concrete provider preserves optional methods without an
// ownership-bearing wrapper or counterpart capability.
type ordinaryForwarder struct{ *adapter }

func (a *adapter) Label() string { return "catalog" }
func TestOptional(t *testing.T) {
	var c catalog = ordinaryForwarder{&adapter{Value: r.Int(0)}}
	if c.(interface{ Label() string }).Label() != "catalog" {
		t.Fatal("optional method lost")
	}
	ctx, end := sdk.Standalone(t.Context(), 1)
	v, e := c.Resolve(ctx, 1)
	if e != nil || v != 7 {
		t.Fatal(v, e)
	}
	if e = end(); e != nil {
		t.Fatal(e)
	}
}
