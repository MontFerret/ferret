// Package harness compiles FQL and runs it on the real VM of whichever
// experimental build the module is pointed at, through the low-level API where
// the caller receives a live raw result.
package harness

import (
	"context"
	"fmt"

	"github.com/MontFerret/ferret/v2/pkg/compiler"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/source"
	"github.com/MontFerret/ferret/v2/pkg/stdlib"
	"github.com/MontFerret/ferret/v2/pkg/vm"
)

// Machine is one compiled program on one reusable VM.
type Machine struct {
	VM  *vm.VM
	Env *vm.Environment
}

// Registrar installs host functions.
type Registrar func(runtime.FunctionDefs)

// Levels are the optimizer levels the scenarios run at.
var Levels = []struct {
	Name  string
	Level compiler.OptimizationLevel
}{
	{"none", compiler.None},
	{"basic", compiler.Basic},
	{"full", compiler.Full},
}

// Compile builds a machine for query at the default optimizer level.
func Compile(query string, params map[string]runtime.Value, registrars ...Registrar) (*Machine, error) {
	return CompileAt(compiler.Full, query, params, registrars...)
}

// CompileAt builds a machine for query with the standard library and the
// given host functions and parameters.
func CompileAt(level compiler.OptimizationLevel, query string, params map[string]runtime.Value, registrars ...Registrar) (*Machine, error) {
	c, err := compiler.New(compiler.WithOptimizationLevel(level))
	if err != nil {
		return nil, fmt.Errorf("compiler: %w", err)
	}

	program, err := c.Compile(context.Background(), source.NewAnonymous(query))
	if err != nil {
		return nil, fmt.Errorf("compile: %w", err)
	}

	machine, err := vm.New(program)
	if err != nil {
		return nil, fmt.Errorf("vm: %w", err)
	}

	opts := []vm.EnvironmentOption{vm.WithNamespace(stdlib.New())}

	for _, register := range registrars {
		opts = append(opts, vm.WithFunctionsRegistrar(register))
	}

	for name, value := range params {
		opts = append(opts, vm.WithParam(name, value))
	}

	env, err := vm.NewEnvironment(opts)
	if err != nil {
		return nil, fmt.Errorf("environment: %w", err)
	}

	return &Machine{VM: machine, Env: env}, nil
}

// Run executes the program with ctx exactly as given.
func (m *Machine) Run(ctx context.Context) (*vm.Result, error) {
	return m.VM.Run(ctx, m.Env)
}
