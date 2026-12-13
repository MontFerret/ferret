package partner

import (
	"context"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/engine"
	r "github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/sdk"
	"github.com/MontFerret/ferret/v2/pkg/source"
)

func TestOrdinary(t *testing.T) {
	one := sdk.Bind1(func(_ context.Context, x r.Int) (r.Int, error) { return x + 1, nil })
	eng, e := engine.New(engine.WithFunctionsRegistrar(func(ns r.Namespace) {
		if err := sdk.RegisterFunctions(ns,
			sdk.Func("PLAINX", one),
			sdk.Func("MANYX", sdk.Bind(func(_ context.Context, x ...r.Int) (r.Int, error) { return r.Int(len(x)), nil })),
		); err != nil {
			t.Fatal(err)
		}
	}))
	if e != nil {
		t.Fatal(e)
	}
	defer eng.Close()
	o, e := eng.Run(t.Context(), source.NewAnonymous("RETURN PLAINX(40)+MANYX(1)"))
	if e != nil {
		t.Fatal(e)
	}
	v, e := o.Collect(t.Context())
	if e != nil || string(v.Data) != "42" {
		t.Fatal(v, e)
	}
	if e = o.Close(); e != nil {
		t.Fatal(e)
	}
}

var (
	_ r.Function0 = sdk.Bind0[r.Int](nil)
	_ r.Function1 = sdk.Bind1[r.Int, r.Int](nil)
	_ r.Function2 = sdk.Bind2[r.Int, r.Int, r.Int](nil)
	_ r.Function3 = sdk.Bind3[r.Int, r.Int, r.Int, r.Int](nil)
	_ r.Function4 = sdk.Bind4[r.Int, r.Int, r.Int, r.Int, r.Int](nil)
)
