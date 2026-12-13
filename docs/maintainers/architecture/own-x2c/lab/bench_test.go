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

var (
	observedContext context.Context
	observedValue   runtime.Value
	observedRegion  *region
	observedErr     error
)

func BenchmarkStudy(b *testing.B) {
	parent := context.Background()
	shared, r := begin(parent, 128, nil, nil)
	defer func() { must(b, finish(shared, r)) }()
	expired, dead := begin(parent, 1, nil, nil)
	must(b, finish(expired, dead))
	lib := library(b)
	f, ok := lib.A1().Get("pick")
	if !ok {
		b.Fatal("binding")
	}

	env, err := vm.NewEnvironment([]vm.EnvironmentOption{vm.WithFunctions(lib)})
	must(b, err)
	array := runtime.NewArrayWith(runtime.Int(1), runtime.Int(2))
	var scan runtime.Value = benchScan{}
	var names []string
	cases := map[string]func() error{}
	add := func(name string, op func() error) {
		names = append(names, name)
		cases[name] = op
	}
	// The same executable and loop serve both arms. Setup is outside the timed work.
	pair := func(name string, op func(context.Context) error) {
		add(name+"/plain", func() error { return op(parent) })
		add(name+"/shared", func() error { return op(shared) })
	}
	complete := func(name string, op func(context.Context) error) {
		add(name+"/plain", func() error { return op(parent) })
		add(name+"/shared", func() error {
			out, err := Run(parent, 128, nil, op)
			if err != nil {
				return err
			}

			return out.Close()
		})
	}
	pair("dispatch/pass", func(ctx context.Context) error { pass(ctx); return nil })
	pair("dispatch/native", func(ctx context.Context) error { var err error; observedValue, err = native(ctx, f); return err })
	pair("dispatch/get", func(ctx context.Context) error {
		var err error
		observedValue, err = method(ctx, benchGetter{})

		return err
	})
	pair("dispatch/measured", func(ctx context.Context) error {
		var err error
		observedValue, err = collections.Count(ctx, array)

		return err
	})
	scanOp := func(ctx context.Context) error {
		var err error
		observedValue, err = collections.Count(ctx, scan)

		return err
	}
	reverse := func(ctx context.Context) error {
		var err error
		observedValue, err = collections.Reverse(ctx, array)

		return err
	}
	pair("dispatch/scan", scanOp)
	pair("dispatch/reverse", reverse)
	for name, op := range map[string]func(context.Context) error{"scan": scanOp, "reverse": reverse} {
		add("guard/"+name+"/plain", func() error { return op(shared) })
		add("guard/"+name+"/shared", func() error { return WithScope(shared, op) })
	}

	slices.Sort(names)
	for _, n := range []int{0, 1, 16, 128} {
		query := "RETURN 1"
		if n > 0 {
			query = "RETURN " + strings.Repeat("PICK(", n) + "1" + strings.Repeat(")", n)
		}

		m := machine(b, query)
		run := func(ctx context.Context) error {
			raw, err := m.Run(ctx, env)
			if err != nil {
				return err
			}

			observedValue = raw.Root()
			if observedValue != runtime.Int(1) {
				b.Fatal(observedValue)
			}

			return raw.Close()
		}
		complete(fmt.Sprintf("vm/n%d", n), run)
		pair(fmt.Sprintf("forward/n%d", n), run)
		if n == 1 {
			add("noise/n1/plain", func() error { return run(parent) })
			add("noise/n1/shared", func() error { return run(parent) })
		}

		if n > 0 {
			complete(fmt.Sprintf("calls/get%d", n), func(ctx context.Context) error {
				for range n {
					v, err := method(ctx, benchGetter{})
					if err != nil {
						return err
					}

					observedValue = v
				}

				return nil
			})
		}

		if os.Getenv("CONFIRM") != "" {
			continue
		}

		for _, scoped := range []bool{false, true} {
			body := func(ctx context.Context) error {
				for i := range 128 {
					if i*n/128 == (i+1)*n/128 {
						v, err := native(ctx, f)
						if err != nil {
							return err
						}

						observedValue = v

						continue
					}

					if _, err := Acquire(ctx, fresh); err != nil {
						return err
					}
				}

				return nil
			}
			add(fmt.Sprintf("density/n%d/scope%t", n, scoped), func() error {
				op := body
				if scoped {
					op = func(ctx context.Context) error { return WithScope(ctx, body) }
				}

				out, err := Run(parent, 128, nil, op)
				if err != nil {
					return err
				}

				if n > 0 && out.book.used != n {
					b.Fatal("charge mismatch")
				}

				return out.Close()
			})
		}
	}

	if os.Getenv("CONFIRM") == "" {
		add("component/create", func() error { observedContext, observedRegion = begin(parent, 1, nil, nil); return nil })
		add("component/empty", func() error {
			out, err := Run(parent, 1, nil, noWork)
			if err != nil {
				return err
			}

			return out.Close()
		})
		add("component/scope", func() error { return WithScope(shared, noWork) })
		add("component/lookup", func() error { var err error; observedRegion, err = find(shared); return err })
		add("component/expired", func() error {
			_, observedErr = Acquire(expired, fresh)
			if observedErr != ErrExpired {
				b.Fatal(observedErr)
			}

			return nil
		})
		add("component/check", func() error {
			p, err := find(shared)
			if err != nil {
				return err
			}

			if err = locked(p, conditions(shared, p)); err != nil {
				return err
			}

			p.root.mu.Unlock()

			return nil
		})
		add("component/first", func() error {
			out, err := Run(parent, 1, nil, func(ctx context.Context) error { _, err := Acquire(ctx, fresh); return err })
			if err != nil {
				return err
			}

			return out.Close()
		})
		add("component/repeat", func() error {
			_, g, err := acquire(shared, false, fresh)
			if err != nil {
				return err
			}

			return Settle(shared, g)
		})
	}

	if os.Getenv("BACKWARD") != "" {
		slices.Reverse(names)
	}

	for _, name := range names {
		b.Run(name, func(b *testing.B) {
			op := cases[name]
			b.ReportAllocs()
			for b.Loop() {
				if err := op(); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

//go:noinline
func pass(ctx context.Context) { observedContext = ctx }

//go:noinline
func native(ctx context.Context, fn runtime.Function1) (runtime.Value, error) {
	return fn(ctx, runtime.Int(1))
}

//go:noinline
func method(ctx context.Context, p runtime.KeyReadable) (runtime.Value, error) {
	return p.Get(ctx, runtime.Int(1))
}

func noWork(context.Context) error { return nil }

func noCost() error { return nil }

func fresh(context.Context) (int, func() error, error) { return 1, noCost, nil }
