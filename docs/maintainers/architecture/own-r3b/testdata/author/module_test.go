package author_test

import (
	"context"
	"testing"

	api "github.com/MontFerret/ferret/v2/docs/maintainers/architecture/own-r3a/testdata/api"
	"github.com/MontFerret/ferret/v2/docs/maintainers/architecture/own-r3b/testdata/author"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

type registry struct {
	one  map[string]api.One[author.Outcome]
	many map[string]api.Many[author.Outcome]
}

func (r registry) Add1(name string, fn api.One[author.Outcome])         { r.one[name] = fn }
func (r registry) AddVariadic(name string, fn api.Many[author.Outcome]) { r.many[name] = fn }

func TestRegistration(t *testing.T) {
	reg := registry{map[string]api.One[author.Outcome]{}, map[string]api.Many[author.Outcome]{}}
	never := func(context.Context) (author.Product, error) {
		t.Fatal("descriptor opened before runtime execution")
		return author.Product{}, nil
	}
	author.Register(reg, never, func(runtime.Value) author.Factory { return never })
	loan := runtime.NewArray(0)
	scalar, err := reg.one["SEVEN"](t.Context(), loan)
	if err != nil || scalar.Value != runtime.Int(7) || scalar.Run != nil {
		t.Fatal(scalar, err)
	}
	identity, err := reg.one["IDENTITY"](t.Context(), loan)
	if err != nil || identity.Value != loan || identity.Run != nil {
		t.Fatal(identity, err)
	}
	for _, name := range []string{"OPEN", "BEGIN"} {
		out, err := reg.one[name](t.Context(), loan)
		if err != nil || out.Run == nil {
			t.Fatal(name, err)
		}
	}
	maybe := reg.many["MAYBE"]
	out, err := maybe(t.Context(), loan, runtime.False)
	if err != nil || out.Value != loan || out.Run != nil {
		t.Fatal(out, err)
	}
	out, err = maybe(t.Context(), loan, runtime.True)
	if err != nil || out.Run == nil {
		t.Fatal(out, err)
	}
	if _, err = maybe(t.Context(), loan); err == nil {
		t.Fatal("arity")
	}
}
