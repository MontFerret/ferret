package partner

import (
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/compiler"
	r "github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/source"
	"github.com/MontFerret/ferret/v2/pkg/vm"
)

type backing struct {
	r.Value
	body     []byte
	attempts int
}

func opened() *backing          { return &backing{Value: r.Int(9), body: []byte("readable")} }
func (b *backing) Close() error { b.attempts++; b.body = nil; return nil }
func (b *backing) live() bool   { return b != nil && string(b.body) == "readable" }

type opaque struct{ r.Value }

func check(t *testing.T, e error) {
	t.Helper()
	if e != nil {
		t.Fatal(e)
	}
}
func machine(t *testing.T, q string, opts ...vm.Option) *vm.VM {
	t.Helper()
	c, e := compiler.New()
	check(t, e)
	p, e := c.Compile(t.Context(), source.NewAnonymous(q))
	check(t, e)
	m, e := vm.NewWith(p, opts...)
	check(t, e)
	t.Cleanup(func() { check(t, m.Close()) })
	return m
}
func plain(t *testing.T, opts ...vm.Option) *vm.Result {
	t.Helper()
	v, e := machine(t, "RETURN 7", opts...).Run(t.Context(), vm.NewDefaultEnvironment())
	check(t, e)
	return v
}
