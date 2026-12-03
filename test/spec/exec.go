package spec

import (
	"bytes"
	"context"
	j "encoding/json"
	"errors"
	"fmt"

	"github.com/MontFerret/ferret/v2/pkg/bytecode"
	"github.com/MontFerret/ferret/v2/pkg/compiler"
	ferretencoding "github.com/MontFerret/ferret/v2/pkg/encoding"
	encodingjson "github.com/MontFerret/ferret/v2/pkg/encoding/json"
	encodingmsgpack "github.com/MontFerret/ferret/v2/pkg/encoding/msgpack"
	"github.com/MontFerret/ferret/v2/pkg/rnd"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/source"
	"github.com/MontFerret/ferret/v2/pkg/vm"
)

type contextKey string

const testSaltKey contextKey = "test-salt"

func Compile(expression string, level ...compiler.OptimizationLevel) (*bytecode.Program, error) {
	var oplevel compiler.OptimizationLevel

	if len(level) > 0 {
		oplevel = level[0]
	}

	c := mustNewCompiler(compiler.WithOptimizationLevel(oplevel))

	return c.Compile(context.Background(), source.New("", expression))
}

func newTestContext() context.Context {
	type Salt struct{}

	ctx := context.WithValue(context.Background(), testSaltKey, &Salt{})
	ctx = rnd.WithContext(ctx, rnd.NewSeed(0))

	return ferretencoding.WithRegistry(ctx, ferretencoding.NewRegistry(encodingjson.Default, encodingmsgpack.Default))
}

func encodeResult(ctx context.Context, out *vm.Result) ([]byte, error) {
	return vm.Materialize[[]byte](out, func(value runtime.Value) (vm.Materialized[[]byte], error) {
		enc := encodingjson.Default.EncodeWith().PreHook(func(_ context.Context, value runtime.Value) error {
			out.AdoptValue(value)
			return nil
		}).Encoder()

		data, err := ferretencoding.EncodeBytes(ctx, enc, value)
		if err != nil {
			return vm.Materialized[[]byte]{}, err
		}

		return vm.Materialized[[]byte]{Value: data}, nil
	})
}

func materializeJSONResult(ctx context.Context, out *vm.Result) (data []byte, err error) {
	defer func() { err = joinCloseError(err, "result", out.Close()) }()
	data, err = encodeResult(ctx, out)
	if err != nil {
		return nil, fmt.Errorf("result materialization: %w", err)
	}
	return data, nil
}

func joinCloseError(err error, owner string, closeErr error) error {
	if closeErr == nil {
		return err
	}
	return errors.Join(err, fmt.Errorf("%s close: %w", owner, closeErr))
}

func Run(p *bytecode.Program, opts ...vm.EnvironmentOption) ([]byte, error) {
	return RunWith(p, nil, opts...)
}

func RunWith(p *bytecode.Program, vmOpts []vm.Option, opts ...vm.EnvironmentOption) (data []byte, err error) {
	instance, err := vm.NewWith(p, vmOpts...)
	if err != nil {
		return nil, fmt.Errorf("VM construction: %w", err)
	}
	defer func() { err = joinCloseError(err, "VM", instance.Close()) }()

	env, err := vm.NewEnvironment(opts)
	if err != nil {
		return nil, fmt.Errorf("environment construction: %w", err)
	}

	return RunInstance(instance, env)
}

func RunInstance(instance *vm.VM, env *vm.Environment) ([]byte, error) {
	if env == nil {
		env = vm.NewDefaultEnvironment()
	}

	ctx := newTestContext()

	out, err := instance.Run(ctx, env)

	if err != nil {
		return nil, err
	}

	return materializeJSONResult(ctx, out)
}

func Exec(p *bytecode.Program, raw bool, opts ...vm.EnvironmentOption) (any, error) {
	return ExecWith(p, raw, nil, opts...)
}

func ExecWith(p *bytecode.Program, raw bool, vmOpts []vm.Option, opts ...vm.EnvironmentOption) (any, error) {
	out, err := RunWith(p, vmOpts, opts...)
	if err != nil {
		return nil, err
	}
	return decodeOutput(out, raw)
}

func ExecInstance(instance *vm.VM, raw bool, env *vm.Environment) (any, error) {
	out, err := RunInstance(instance, env)

	if err != nil {
		return nil, err
	}

	return decodeOutput(out, raw)
}

func decodeOutput(out []byte, raw bool) (any, error) {
	if raw {
		return string(out), nil
	}

	if !j.Valid(out) {
		return nil, errors.New("result decoding: invalid JSON document")
	}

	decoder := j.NewDecoder(bytes.NewReader(out))
	decoder.UseNumber()
	var value any
	if err := decoder.Decode(&value); err != nil {
		return nil, fmt.Errorf("result decoding: %w", err)
	}
	return value, nil
}
