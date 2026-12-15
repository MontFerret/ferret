package runtime_test

import (
	"context"
	"testing"

	r "github.com/MontFerret/ferret/v2/pkg/runtime"
)

func TestJRow(t *testing.T) {
	p := new(jParent)
	p.open = func(context.Context) (r.Iterator, error) { p.start(); return p, nil }
	row, err := p.short(t, t.Context())
	if err != nil || row == nil || row.read() != "" || p.order != "C" || p.refs != 0 {
		t.Fatal("unexpected lifetime", err)
	}
	t.Log("P undeclared self-iterator, escaped read found no backing")
}
