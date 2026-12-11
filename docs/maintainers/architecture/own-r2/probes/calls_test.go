package probes

import (
	"context"
	"testing"

	"github.com/dop251/goja"
	"go.starlark.net/starlark"
)

type contextKey struct{}

var modes = []string{"scalar", "context", "borrowed", "wrap-existing", "new-handle"}
var starSink starlark.Value
var jsSink goja.Value

// Each guest calls the same host function with the same literal argument.
// A new handle models the Go wrapper only. File I/O and disposal are excluded.
func BenchmarkStarlark(b *testing.B) {
	for _, mode := range modes {
		b.Run(mode, func(b *testing.B) {
			thread := &starlark.Thread{Name: "benchmark"}
			scalar := starlark.MakeInt(1)
			thread.SetLocal("context", context.WithValue(context.Background(), contextKey{}, scalar))
			existing := &handle{label: "borrowed"}
			var borrowed starlark.Value = existing
			host := starlark.NewBuiltin("host", func(th *starlark.Thread, _ *starlark.Builtin, args starlark.Tuple, _ []starlark.Tuple) (starlark.Value, error) {
				switch mode {
				case "scalar":
					return args[0], nil
				case "context":
					return th.Local("context").(context.Context).Value(contextKey{}).(starlark.Value), nil
				case "borrowed":
					return borrowed, nil
				case "wrap-existing":
					return existing, nil
				default:
					return &handle{label: "new"}, nil
				}
			})

			globals, err := starlark.ExecFile(thread, "bench.star", "def dispatch(): return host(1)", starlark.StringDict{"host": host})
			if err != nil {
				b.Fatal(err)
			}

			dispatch := globals["dispatch"]
			b.ReportAllocs()

			for b.Loop() {
				starSink, err = starlark.Call(thread, dispatch, nil, nil)
				if err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func BenchmarkGoja(b *testing.B) {
	for _, mode := range modes {
		b.Run(mode, func(b *testing.B) {
			vm := goja.New()
			ctx := context.WithValue(context.Background(), contextKey{}, vm.ToValue(1))
			existing := &handle{label: "borrowed"}
			borrowed := vm.ToValue(existing)
			err := vm.Set("host", func(call goja.FunctionCall, r *goja.Runtime) goja.Value {
				switch mode {
				case "scalar":
					return call.Argument(0)
				case "context":
					return ctx.Value(contextKey{}).(goja.Value)
				case "borrowed":
					return borrowed
				case "wrap-existing":
					return r.ToValue(existing)
				default:
					return r.ToValue(&handle{label: "new"})
				}
			})
			if err != nil {
				b.Fatal(err)
			}

			v, err := vm.RunString("(function dispatch(){return host(1)})")
			if err != nil {
				b.Fatal(err)
			}

			dispatch, ok := goja.AssertFunction(v)
			if !ok {
				b.Fatal("expected a callable")
			}

			b.ReportAllocs()

			for b.Loop() {
				jsSink, err = dispatch(goja.Undefined())
				if err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
