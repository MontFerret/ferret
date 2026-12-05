package session

import (
	"context"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/encoding"
	j "github.com/MontFerret/ferret/v2/pkg/encoding/json"
	m "github.com/MontFerret/ferret/v2/pkg/encoding/msgpack"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/vm"
	"github.com/MontFerret/ferret/v2/test/spec"
)

type decoratedJSON struct{ j.Codec }

func (decoratedJSON) EncodeWith() encoding.EncoderConfigurer {
	return j.Default.EncodeWith().PreHook(func(context.Context, runtime.Value) error { return nil })
}

func BenchmarkProductionMaterialization(b *testing.B) {
	prog, err := spec.Compile("RETURN @root")
	if err != nil {
		b.Fatal(err)
	}
	instance, err := vm.New(prog)
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(func() {
		if err := instance.Close(); err != nil {
			b.Error(err)
		}
	})
	env := vm.NewDefaultEnvironment()
	benchmarkMaterialization(b, func(b *testing.B, registry *encoding.Registry, media string, root runtime.Value) {
		env.Params["root"] = root
		for b.Loop() {
			result, err := instance.Run(b.Context(), env)
			if err != nil {
				b.Fatal(err)
			}
			_, err = Materialize(b.Context(), registry, media, result)
			if err != nil {
				b.Fatal(err)
			}
			if err := result.Close(); err != nil {
				b.Fatal(err)
			}
		}
	})
}

func benchmarkMaterialization(b *testing.B, run func(*testing.B, *encoding.Registry, string, runtime.Value)) {
	small := runtime.NewArrayWith(runtime.Int(1), runtime.Int(2))
	wide := runtime.NewArray(256)
	aliases := runtime.NewArray(256)
	for range 256 {
		if err := wide.Append(b.Context(), runtime.NewArrayWith(runtime.Int(1), runtime.Int(2))); err != nil {
			b.Fatal(err)
		}
		if err := aliases.Append(b.Context(), small); err != nil {
			b.Fatal(err)
		}
	}
	for _, codec := range []struct {
		c    encoding.Codec
		name string
	}{{name: "json", c: j.Default}, {name: "msgpack", c: m.Default}, {name: "decorated", c: decoratedJSON{j.Default}}} {
		registry := encoding.NewRegistry(codec.c)
		for _, v := range []struct {
			v    runtime.Value
			name string
		}{{name: "scalar", v: runtime.Int(42)}, {name: "small", v: small}, {name: "nested", v: wide}, {name: "alias", v: aliases}} {
			b.Run(codec.name+"/"+v.name, func(b *testing.B) { b.ReportAllocs(); run(b, registry, codec.c.ContentType(), v.v) })
		}
	}
}
