package heap_test

import (
	"context"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/compiler"
	fr "github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/source"
	"github.com/MontFerret/ferret/v2/pkg/vm"
)

type (
	machine struct {
		t        *testing.T
		pool     *vm.Pool
		instance *vm.VM
	}

	observation struct{ result *vm.Result }
)

func historical() bool             { return false }
func historicalControl(*testing.T) {}

func bind(name string, f invoke) vm.EnvironmentOption {
	return vm.WithFunction(name, func(c fr.CallContext, args ...fr.Value) (fr.Value, error) {
		return f(c, args...)
	})
}

func compile(t *testing.T, query string) *machine {
	level := compiler.Full
	if query[:4] == "FUNC" {
		level = compiler.None
	}

	c, err := compiler.New(compiler.WithOptimizationLevel(level))
	check(t, err)
	program, err := c.Compile(context.Background(), source.New("heap", query))
	check(t, err)
	m := &machine{t: t, pool: vm.NewPool(program, 1)}
	m.resume()

	return m
}

func (m *machine) run(ctx context.Context, env *vm.Environment) *observation {
	r, err := m.instance.Run(ctx, env)
	check(m.t, err)

	return &observation{r}
}

func (m *machine) park() {
	m.pool.Release(m.instance)
	m.instance = nil
}

func (m *machine) resume() {
	instance, err := m.pool.Acquire()
	check(m.t, err)
	m.instance = instance
}

func (m *machine) dispose() {
	m.park()
	check(m.t, m.pool.Close())
}

func (o *observation) root() fr.Value { return o.result.Root() }

func (o *observation) close() error { return o.result.Close() }

func (m *machine) clear() {}
