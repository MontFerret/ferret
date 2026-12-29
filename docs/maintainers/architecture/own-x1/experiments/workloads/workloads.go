package workloads

import (
	"context"
	"fmt"

	ferret "github.com/MontFerret/ferret/v2"
	"github.com/MontFerret/ferret/v2/pkg/compiler"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/source"
	"github.com/MontFerret/ferret/v2/pkg/stdlib"
	"github.com/MontFerret/ferret/v2/pkg/vm"
)

type (
	// Workload is one FQL program with its parameters.
	Workload struct {
		Params map[string]runtime.Value
		Name   string
		Query  string

		// Resources is the number of external resources one execution opens.
		Resources int
	}

	// Runner executes one prepared workload repeatedly.
	Runner struct {
		Stats *Stats
		run   func(ctx context.Context) error
		close func() error
	}
)

// Free is the set of workloads that touch no external resource. They are the
// ordinary executions whose cost an ownership design must not raise.
func Free() []Workload {
	return []Workload{
		{Name: "scalar-loop", Query: `LET xs = (FOR i IN 1..10000 RETURN i * 2 + 1) RETURN LENGTH(xs)`},
		{Name: "filter-loop", Query: `LET xs = (FOR i IN 1..10000 FILTER i % 3 == 0 RETURN i) RETURN LENGTH(xs)`},
		{Name: "object-build", Query: `RETURN FOR i IN 1..1000 RETURN { id: i, name: CONCAT("user-", i), tags: [i, i + 1, i + 2], meta: { even: i % 2 == 0 } }`},
		{Name: "nested-output", Query: `RETURN FOR a IN 1..10 RETURN { a, kids: (FOR b IN 1..10 RETURN { b, leaves: (FOR c IN 1..10 RETURN { c, v: [a, b, c] }) }) }`},
		{Name: "sort-collect", Query: `RETURN FOR u IN @users FILTER u.age > 30 SORT u.name COLLECT city = u.city INTO g RETURN { city, n: LENGTH(g) }`, Params: map[string]runtime.Value{"users": users(1000)}},
		{Name: "udf-calls", Query: `FUNC add(a, b) => a + b LET xs = (FOR i IN 1..10000 RETURN add(i, 1)) RETURN LENGTH(xs)`},
		{Name: "udf-recursion", Query: `FUNC fib(n) => n < 2 ? n : fib(n - 1) + fib(n - 2) RETURN fib(20)`},
		{Name: "host-calls-scalar", Query: `LET xs = (FOR i IN 1..10000 RETURN NOOP(i)) RETURN LENGTH(xs)`},
		{Name: "host-calls-value", Query: `LET xs = (FOR i IN 1..10000 RETURN TOKEN(i)) RETURN LENGTH(xs)`},
		{Name: "stdlib-strings", Query: `RETURN FOR i IN 1..1000 RETURN UPPER(CONCAT("item-", TO_STRING(i)))`},
	}
}

// Tiny is the set of resource-free workloads of a few instructions each. A
// cost paid once per execution, however small, shows here and nowhere else.
func Tiny() []Workload {
	n := map[string]runtime.Value{"n": runtime.NewInt(20)}

	return []Workload{
		{Name: "tiny-constant", Query: `RETURN 42`},
		{Name: "tiny-arithmetic", Query: `LET a = @n LET b = a * 2 + 1 RETURN b`, Params: n},
		{Name: "tiny-object", Query: `RETURN { id: @n, tags: [1, 2, 3] }`, Params: n},
		{Name: "tiny-udf", Query: `FUNC add(a, b) => a + b RETURN add(@n, 1)`, Params: n},
		{Name: "tiny-host-call", Query: `RETURN NOOP(@n)`, Params: n},
		{Name: "tiny-loop", Query: `RETURN FOR i IN 1..3 RETURN i + @n`, Params: n},
	}
}

// Resourceful is the set of workloads that open external resources.
func Resourceful() []Workload {
	var out []Workload

	for _, n := range []int{1, 10, 100, 1000} {
		out = append(out, Workload{
			Name:      fmt.Sprintf("res-loop/n=%d", n),
			Query:     `RETURN FOR i IN 1..@n LET r = OPEN(i) RETURN USE(r)`,
			Params:    map[string]runtime.Value{"n": runtime.NewInt(n)},
			Resources: n,
		})
	}

	for _, n := range []int{10, 1000} {
		out = append(out, Workload{
			Name:      fmt.Sprintf("res-result/n=%d", n),
			Query:     `RETURN FOR i IN 1..@n RETURN OPEN(i)`,
			Params:    map[string]runtime.Value{"n": runtime.NewInt(n)},
			Resources: n,
		})
	}

	for _, n := range []int{10, 1000} {
		out = append(out, Workload{
			Name:      fmt.Sprintf("res-released/n=%d", n),
			Query:     `RETURN FOR i IN 1..@n LET r = OPEN(i) LET u = USE(r) LET x = RELEASE(r) RETURN u`,
			Params:    map[string]runtime.Value{"n": runtime.NewInt(n)},
			Resources: n,
		})
	}

	for _, n := range []int{10, 1000} {
		out = append(out, Workload{
			Name:      fmt.Sprintf("cursor/n=%d", n),
			Query:     `LET xs = (FOR i IN 1..@n LET vs = (FOR v IN CURSOR(4) RETURN v) RETURN LENGTH(vs)) RETURN LENGTH(xs)`,
			Params:    map[string]runtime.Value{"n": runtime.NewInt(n)},
			Resources: n,
		})
	}

	out = append(out, Workload{
		Name:      "one-resource-plus-scalar-loop",
		Query:     `LET r = OPEN(1) LET xs = (FOR i IN 1..10000 RETURN i * 2 + 1) RETURN [USE(r), LENGTH(xs)]`,
		Resources: 1,
	})

	return out
}

func users(n int) runtime.Value {
	cities := []string{"Lisbon", "Oslo", "Kyoto", "Quito", "Perth", "Accra", "Turin"}
	arr := runtime.NewArray(n)
	ctx := context.Background()

	for i := 0; i < n; i++ {
		_ = arr.Append(ctx, runtime.NewObjectWith(map[string]runtime.Value{
			"name": runtime.NewString(fmt.Sprintf("user-%04d", (i*7919)%n)),
			"age":  runtime.NewInt(18 + (i*31)%60),
			"city": runtime.NewString(cities[i%len(cities)]),
		}))
	}

	return arr
}

// Engine prepares w for execution through the public embedding API: one
// engine and one compiled plan, a new session per execution, output encoded
// and collected.
func Engine(w Workload) (*Runner, error) {
	stats := &Stats{}

	eng, err := ferret.New(ferret.WithFunctionsRegistrar(func(ns runtime.Namespace) {
		stats.Register(ns.Function())
	}))
	if err != nil {
		return nil, err
	}

	plan, err := eng.Compile(context.Background(), ferret.NewAnonymousSource(w.Query))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", w.Name, err)
	}

	opts := make([]ferret.SessionOption, 0, len(w.Params))
	for name, value := range w.Params {
		opts = append(opts, ferret.WithSessionRuntimeParam(name, value))
	}

	return &Runner{
		Stats: stats,
		run: func(ctx context.Context) error {
			session, err := plan.NewSession(ctx, opts...)
			if err != nil {
				return err
			}

			output, err := session.Run(ctx)
			if err != nil {
				_ = session.Close()

				return err
			}

			if _, err := output.Collect(ctx); err != nil {
				_ = output.Close()
				_ = session.Close()

				return err
			}

			if err := output.Close(); err != nil {
				return err
			}

			return session.Close()
		},
		close: func() error {
			if err := plan.Close(); err != nil {
				return err
			}

			return eng.Close()
		},
	}, nil
}

// VM prepares w for execution through the compiler and VM directly: one
// machine reused for every execution, live result closed by the caller.
func VM(w Workload) (*Runner, error) {
	stats := &Stats{}

	c, err := compiler.New()
	if err != nil {
		return nil, err
	}

	program, err := c.Compile(context.Background(), source.NewAnonymous(w.Query))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", w.Name, err)
	}

	machine, err := vm.New(program)
	if err != nil {
		return nil, err
	}

	envOpts := []vm.EnvironmentOption{
		vm.WithNamespace(stdlib.New()),
		vm.WithFunctionsRegistrar(stats.Register),
	}

	for name, value := range w.Params {
		envOpts = append(envOpts, vm.WithParam(name, value))
	}

	env, err := vm.NewEnvironment(envOpts)
	if err != nil {
		return nil, err
	}

	return &Runner{
		Stats: stats,
		run: func(ctx context.Context) error {
			result, err := machine.Run(ctx, env)
			if err != nil {
				return err
			}

			return result.Close()
		},
		close: machine.Close,
	}, nil
}

// Run executes the workload once.
func (r *Runner) Run(ctx context.Context) error {
	return r.run(ctx)
}

// Close releases the prepared engine or machine.
func (r *Runner) Close() error {
	return r.close()
}
