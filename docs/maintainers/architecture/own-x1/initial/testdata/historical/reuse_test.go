package ownx1_test

import (
	"errors"
	"testing"

	fr "github.com/MontFerret/ferret/v2/pkg/runtime"
)

func TestReuse(t *testing.T) {
	outer := lifetimeTrial(t, "Scope", 16)
	inner := lifetimeTrial(t, "Scope", 1)
	sentinel := errors.New("reject delivery")

	for i := range 10000 {
		err := outer.run(func(v fr.Value) error {
			if i%100 == 0 {
				if err := inner.run(nil); err != nil {
					t.Fatal(err)
				}
			}

			if err := checkRows(v, outer.f, 16); err != nil {
				t.Fatal(err)
			}

			if i%2 == 0 {
				return sentinel
			}

			return nil
		})
		if (i%2 == 0 && err != sentinel) || (i%2 == 1 && err != nil) || outer.f.open != 0 {
			t.Fatal(i, err, outer.f.source)
		}
	}

	checkLifetime(t, outer.f, 160000, 16)
	checkLifetime(t, inner.f, 100, 1)
	t.Logf("outer=%+v inner=%+v", outer.f.source, inner.f.source)
}

func TestIndependent(t *testing.T) {
	for _, mode := range []string{"Caller", "Scope", "Local"} {
		t.Run(mode, func(t *testing.T) {
			x := lifetimeTrial(t, mode, 16)
			t.Parallel()

			for range 500 {
				if err := x.run(nil); err != nil {
					t.Fatal(err)
				}
			}

			checkLifetime(t, x.f, 8000, 16)
		})
	}
}

func TestDeliveryPanic(t *testing.T) {
	x := lifetimeTrial(t, "Scope", 16)
	sentinel := errors.New("consumer failed")
	defer func() {
		if recover() != sentinel {
			t.Fatal("lost original panic")
		}

		checkLifetime(t, x.f, 16, 16)
	}()

	_ = x.run(func(fr.Value) error { panic(sentinel) })
}
