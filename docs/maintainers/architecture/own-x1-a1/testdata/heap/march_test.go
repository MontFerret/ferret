package heap_test

import (
	"context"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/compiler"
	"github.com/MontFerret/ferret/v2/pkg/file"
	fr "github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/vm"
)

type (
	machine struct {
		t        *testing.T
		instance *vm.VM
	}

	observation struct{ value fr.Value }
)

func historical() bool      { return true }
func additional(*testing.T) {}

func historicalControl(t *testing.T) {
	// Match OWN.X1's original top-level FOR and discarded raw value.
	ordinary(t, "original", "FOR i IN 1..128 RETURN BLOBX(i)")
}

func bind(name string, f invoke) vm.EnvironmentOption {
	return vm.WithFunction(name, fr.Function(f))
}

func compile(t *testing.T, query string) *machine {
	prog, err := compiler.New(compiler.WithOptimizationLevel(compiler.O1)).Compile(file.NewSource("heap", query))
	check(t, err)

	return &machine{t, vm.New(prog)}
}

func (m *machine) run(ctx context.Context, env *vm.Environment) *observation {
	r, err := m.instance.Run(ctx, env)
	check(m.t, err)

	return &observation{r}
}

func (m *machine) park()              {}
func (m *machine) resume()            {}
func (m *machine) dispose()           { m.instance = nil }
func (o *observation) root() fr.Value { return o.value }
func (o *observation) close() error {
	o.value = nil

	return nil
}

func (m *machine) clear() { m.instance.X1ClearRegisters() }
