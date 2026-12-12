package providers

import (
	"context"
	"errors"
	"io"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/compiler"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/source"
	"github.com/MontFerret/ferret/v2/pkg/vm"
)

type (
	scope interface {
		Open(func() (runtime.Value, func() error, error)) (runtime.Value, *runtime.Acquisition, error)
		Publish(*runtime.Acquisition) error
	}
	factory func(context.Context, scope, ...runtime.Value) (runtime.Value, error)
	handle  interface {
		runtime.Value
		io.Closer
	}
)

var errProvider = errors.New("another provider holds the domain")

func publish(op scope, open func() (handle, error), release func(handle) error) (runtime.Value, error) {
	if mode == "stock" || mode == "A" {
		return open()
	}

	v, grant, err := op.Open(func() (runtime.Value, func() error, error) {
		h, err := open()
		if err != nil {
			return nil, nil, err
		}
		return h, func() error { return release(h) }, nil
	})
	if err != nil {
		return nil, err
	}
	if err = op.Publish(grant); err != nil {
		return nil, err
	}
	return v, nil
}

func fql(t *testing.T, query string, opts ...vm.EnvironmentOption) (*vm.VM, *vm.Environment) {
	t.Helper()
	c, err := compiler.New(compiler.WithOptimizationLevel(compiler.Full))
	if err != nil {
		t.Fatal(err)
	}
	program, err := c.Compile(t.Context(), source.NewAnonymous(query))
	if err != nil {
		t.Fatal(err)
	}
	machine, err := vm.New(program)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := machine.Close(); err != nil {
			t.Error(err)
		}
	})
	env, err := vm.NewEnvironment(opts)
	if err != nil {
		t.Fatal(err)
	}
	return machine, env
}

func run(t *testing.T, machine *vm.VM, env *vm.Environment) *vm.Result {
	t.Helper()
	res, err := machine.Run(t.Context(), env)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := res.Close(); err != nil {
			t.Error(err)
		}
	})
	return res
}
