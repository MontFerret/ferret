package author_test

import (
	"context"
	"errors"
	"testing"

	host "github.com/MontFerret/ferret/v2/docs/maintainers/architecture/own-r3b/testdata/author"
	a "github.com/MontFerret/ferret/v2/docs/maintainers/architecture/own-r3c/testdata/author"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

func TestNoImplicitExecution(t *testing.T) {
	ctx := t.Context()
	local := a.Local{Int: 7}
	remote := a.Remote{Parent: local, Child: func(context.Context) (host.Product, error) { panic("unauthorized factory") }}
	for _, src := range []runtime.KeyReadable{local, remote} {
		out, err := a.Native(a.Read(ctx, src, runtime.String("parentElement")))
		if err != nil || out.Run != nil || out.Value == nil {
			t.Fatal(out, err)
		}
	}

	x, err := a.Read(ctx, remote, runtime.String("child"))
	if err != nil {
		t.Fatal(err)
	}

	if _, ok := any(x).(runtime.Value); ok {
		t.Fatal("step became data")
	}

	if _, err = x.Within(ctx, nil); !errors.Is(err, runtime.ErrOwnershipUnavailable) {
		t.Fatal(err)
	}

	out, err := a.Native(x, nil)
	if err != nil || out.Run == nil || out.Value != nil {
		t.Fatal(out, err)
	}

	if _, err = remote.Get(ctx, runtime.String("child")); !errors.Is(err, runtime.ErrOwnershipUnavailable) {
		t.Fatal(err)
	}

	if v, ok := a.Now(a.Lookup{Value: runtime.None, Found: true}).Immediate(); !ok || !v.Found {
		t.Fatal(v)
	}
}
