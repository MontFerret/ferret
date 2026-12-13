package lab

import (
	"context"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/stdlib/collections"
	"github.com/MontFerret/ferret/v2/pkg/vm"
)

// Keep the timed function, caller frame and loop identical. Add one inert
// WithValue layer as a control for the standard context delegation chain.
func BenchmarkExplain(b *testing.B) {
	type inert struct{}
	plain := context.Background()
	layer := context.WithValue(plain, inert{}, 1)
	active, r := begin(plain, 1, nil, nil)
	defer func() { must(b, finish(active, r)) }()
	var order []string
	arms := map[string]func() error{}
	add := func(name string, base, test func() error) {
		order = append(order, name+"/plain", name+"/shared")
		arms[name+"/plain"], arms[name+"/shared"] = base, test
	}
	forward := func(ctx context.Context, body func(context.Context) error) func() error {
		return func() error { return body(ctx) }
	}
	wrap := func(body func(context.Context) error) func() error {
		return func() error {
			out, err := Run(plain, 1, nil, body)
			if err != nil {
				return err
			}

			return out.Close()
		}
	}
	array := runtime.NewArrayWith(runtime.Int(1), runtime.Int(2))
	reverse := func(ctx context.Context) error {
		var err error
		observedValue, err = collections.Reverse(ctx, array)

		return err
	}
	errCall := func(ctx context.Context) error { return ctx.Err() }
	for _, op := range []struct {
		name string
		call func(context.Context) error
	}{{"err", errCall}, {"reverse", reverse}} {
		add("layer/"+op.name, forward(plain, op.call), forward(layer, op.call))
		add("key/"+op.name, forward(layer, op.call), forward(active, op.call))
	}

	add("build/empty", forward(active, reverse), func() error { return Build(active, reverse) })
	env, err := vm.NewEnvironment([]vm.EnvironmentOption{vm.WithFunctions(library(b))})
	must(b, err)
	for _, n := range []int{1, 128, 1024} {
		call := func(ctx context.Context) error {
			var last runtime.Value
			for range n {
				v, err := method(ctx, benchGetter{})
				if err != nil {
					return err
				}

				last = v
			}

			observedValue = last

			return nil
		}
		id := fmt.Sprintf("get%d", n)
		add("hot/"+id, forward(plain, call), forward(active, call))
		add("total/"+id, forward(plain, call), wrap(call))
		if n > 128 {
			continue
		}

		m := machine(b, "RETURN "+strings.Repeat("PICK(", n)+"1"+strings.Repeat(")", n))
		body := func(ctx context.Context) error {
			v, err := m.Run(ctx, env)
			if err != nil {
				return err
			}

			observedValue = v.Root()

			return v.Close()
		}
		id = fmt.Sprintf("vm%d", n)
		add("layer/"+id, forward(plain, body), forward(layer, body))
		add("key/"+id, forward(layer, body), forward(active, body))
		add("total/"+id, forward(plain, body), wrap(body))
		// Same allocation, lock, seal and disposal. Change only which
		// pre-existing context is forwarded to the full VM workload.
		add("fixed/"+id, wrap(func(context.Context) error { return body(plain) }), wrap(body))
	}

	if os.Getenv("BACKWARD") != "" {
		slices.Reverse(order)
	}

	for _, name := range order {
		b.Run(name, func(b *testing.B) {
			op := arms[name]
			b.ReportAllocs()
			for b.Loop() {
				if err := op(); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
