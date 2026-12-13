package bench

import (
	"context"
	"fmt"

	"github.com/MontFerret/ferret/v2/pkg/engine"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/source"

	"github.com/MontFerret/ferret/v2/docs/maintainers/architecture/own-x2d/experiments/harness"
)

// Workload is one FQL program with its parameters.
type Workload struct {
	Params map[string]runtime.Value
	Name   string
	Query  string
}

// Ordinary returns the resource-free workload families of the brief. Every
// repeated family performs 128 operations of its kind per execution, so a
// recurring per-operation cost shows as 128 times itself and a fixed
// per-execution cost shows in the short programs.
func Ordinary() []Workload {
	p := map[string]runtime.Value{
		"a1":   ints(1),
		"a4":   ints(4),
		"a128": ints(128),
	}

	return []Workload{
		// Fixed execution cost.
		{Name: "const", Query: `RETURN 1`},
		{Name: "short-native-call", Query: `RETURN NOOP(1)`},
		{Name: "short-native-loop", Query: `RETURN (FOR i IN 1..3 RETURN i)`},
		{Name: "short-host-traversal", Query: `RETURN (FOR x IN HLIST(3) RETURN x)`},

		// Ordinary dispatch.
		{Name: "native-fixed1-128", Query: `LET xs = (FOR i IN 1..128 RETURN NOOP(i)) RETURN LENGTH(xs)`},
		{Name: "native-fixed2-128", Query: `LET xs = (FOR i IN 1..128 RETURN ADD2(i, 1)) RETURN LENGTH(xs)`},
		{Name: "native-variadic-128", Query: `LET xs = (FOR i IN 1..128 RETURN VSUM(i, 1, 2)) RETURN LENGTH(xs)`},
		{Name: "getter-128", Query: `LET p = PROV() LET xs = (FOR i IN 1..128 RETURN p.name) RETURN LENGTH(xs)`},
		{Name: "capability-index-128", Query: `LET p = PROV() LET xs = (FOR i IN 1..128 RETURN p[i]) RETURN LENGTH(xs)`},
		{Name: "capability-length-128", Query: `LET p = PROV() LET xs = (FOR i IN 1..128 RETURN LENGTH(p)) RETURN LENGTH(xs)`},

		// Traversal.
		{Name: "native-iteration-128", Query: `LET xs = (FOR x IN @a128 RETURN x) RETURN LENGTH(xs)`, Params: p},
		{Name: "native-short-traversals-128", Query: `LET xs = (FOR i IN 1..128 RETURN (FOR x IN @a1 RETURN x)) RETURN LENGTH(xs)`, Params: p},
		{Name: "host-long-traversal-128", Query: `LET xs = (FOR x IN HLIST(128) RETURN x) RETURN LENGTH(xs)`},
		{Name: "host-short-traversals-128", Query: `LET h = HLIST(1) LET xs = (FOR i IN 1..128 RETURN (FOR x IN h RETURN x)) RETURN LENGTH(xs)`},
		{Name: "nested-native-11x11", Query: `LET xs = (FOR a IN 1..11 FOR b IN 1..11 RETURN b) RETURN LENGTH(xs)`},
		{Name: "nested-host-11x11", Query: `LET h = HLIST(11) LET xs = (FOR a IN h FOR b IN h RETURN b) RETURN LENGTH(xs)`},

		// Traversal of values the VM builds itself.
		{Name: "sort-short-traversals-128", Query: `LET xs = (FOR i IN 1..128 RETURN (FOR x IN @a4 SORT x DESC RETURN x)) RETURN LENGTH(xs)`, Params: p},
		{Name: "collect-short-traversals-128", Query: `LET xs = (FOR i IN 1..128 RETURN (FOR x IN @a4 COLLECT g = x RETURN g)) RETURN LENGTH(xs)`, Params: p},
		{Name: "object-literal-traversals-128", Query: `LET xs = (FOR i IN 1..128 RETURN (FOR v IN { a: i } RETURN v)) RETURN LENGTH(xs)`},
		{Name: "loop-result-traversals-128", Query: `LET d = (FOR i IN 1..4 RETURN i) LET xs = (FOR i IN 1..128 RETURN (FOR x IN d RETURN x)) RETURN LENGTH(xs)`},

		// Runtime helpers.
		{Name: "count-native-128", Query: `LET xs = (FOR i IN 1..128 RETURN COUNT(@a1)) RETURN LENGTH(xs)`, Params: p},
		{Name: "count-host-128", Query: `LET h = HLIST(1) LET xs = (FOR i IN 1..128 RETURN COUNT(h)) RETURN LENGTH(xs)`},
		{Name: "to-array-host-128", Query: `LET h = HLIST(1) LET xs = (FOR i IN 1..128 RETURN TO_ARRAY(h)) RETURN LENGTH(xs)`},

		// Construction.
		{Name: "reverse-native-128", Query: `LET xs = (FOR i IN 1..128 RETURN REVERSE(@a4)) RETURN LENGTH(xs)`, Params: p},
		{Name: "reverse-host-128", Query: `LET d = HDEST(4) LET xs = (FOR i IN 1..128 RETURN REVERSE(d)) RETURN LENGTH(xs)`},
	}
}

// X1Free is the resource-free workload set of the OWN.X1 study, unchanged, so
// that the net comparison is made on the programs that study used:
// https://github.com/MontFerret/ferret/blob/a2a0860cea0aec1d92f0e7b704aba87663e0bdd6/docs/maintainers/architecture/own-x1/experiments/workloads/workloads.go
func X1Free() []Workload {
	return []Workload{
		{Name: "scalar-loop", Query: `LET xs = (FOR i IN 1..10000 RETURN i * 2 + 1) RETURN LENGTH(xs)`},
		{Name: "filter-loop", Query: `LET xs = (FOR i IN 1..10000 FILTER i % 3 == 0 RETURN i) RETURN LENGTH(xs)`},
		{Name: "object-build", Query: `RETURN FOR i IN 1..1000 RETURN { id: i, name: CONCAT("user-", i), tags: [i, i + 1, i + 2], meta: { even: i % 2 == 0 } }`},
		{Name: "nested-output", Query: `RETURN FOR a IN 1..10 RETURN { a, kids: (FOR b IN 1..10 RETURN { b, leaves: (FOR c IN 1..10 RETURN { c, v: [a, b, c] }) }) }`},
		{Name: "sort-collect", Query: `RETURN FOR u IN @users FILTER u.age > 30 SORT u.name COLLECT city = u.city INTO g RETURN { city, n: LENGTH(g) }`, Params: map[string]runtime.Value{"users": users(1000)}},
		{Name: "udf-calls", Query: `FUNC add(a, b) => a + b LET xs = (FOR i IN 1..10000 RETURN add(i, 1)) RETURN LENGTH(xs)`},
		{Name: "udf-recursion", Query: `FUNC fib(n) => n < 2 ? n : fib(n - 1) + fib(n - 2) RETURN fib(20)`},
		{Name: "host-calls-scalar", Query: `LET xs = (FOR i IN 1..10000 RETURN NOOP(i)) RETURN LENGTH(xs)`},
		{Name: "host-calls-value", Query: `LET xs = (FOR i IN 1..10000 RETURN PROV()) RETURN LENGTH(xs)`},
		{Name: "stdlib-strings", Query: `RETURN FOR i IN 1..1000 RETURN UPPER(CONCAT("item-", TO_STRING(i)))`},
	}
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

// Runner executes one prepared workload repeatedly.
type Runner struct {
	Run   func(ctx context.Context) error
	Close func()
}

// RawVM prepares w for the compiler and VM directly: one machine reused for
// every execution, the raw result closed by the caller.
func RawVM(w Workload, registrars ...harness.Registrar) (*Runner, error) {
	m, err := harness.Compile(w.Query, w.Params, append([]harness.Registrar{Register}, registrars...)...)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", w.Name, err)
	}

	return &Runner{
		Run: func(ctx context.Context) error {
			res, err := m.Run(ctx)
			if err != nil {
				return err
			}

			return res.Close()
		},
		Close: func() { _ = m.VM.Close() },
	}, nil
}

// Engine prepares w for the public embedding path. With reuse false every
// execution is a new session: session, run, encoded output, disposal. With
// reuse true one session runs repeatedly.
func Engine(w Workload, reuse bool, registrars ...harness.Registrar) (*Runner, error) {
	eng, err := engine.New(engine.WithFunctionsRegistrar(func(ns runtime.Namespace) {
		Register(ns.Function())

		for _, register := range registrars {
			register(ns.Function())
		}
	}))
	if err != nil {
		return nil, err
	}

	ctx := context.Background()

	plan, err := eng.Compile(ctx, source.NewAnonymous(w.Query))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", w.Name, err)
	}

	opts := make([]engine.SessionOption, 0, len(w.Params))
	for name, value := range w.Params {
		opts = append(opts, engine.WithSessionRuntimeParam(name, value))
	}

	runIn := func(ctx context.Context, session *engine.Session) error {
		out, err := session.Run(ctx)
		if err != nil {
			return err
		}

		if _, err := out.Collect(ctx); err != nil {
			_ = out.Close()

			return err
		}

		return out.Close()
	}

	closeAll := func() {
		_ = plan.Close()
		_ = eng.Close()
	}

	if !reuse {
		return &Runner{
			Run: func(ctx context.Context) error {
				session, err := plan.NewSession(ctx, opts...)
				if err != nil {
					return err
				}

				if err := runIn(ctx, session); err != nil {
					_ = session.Close()

					return err
				}

				return session.Close()
			},
			Close: closeAll,
		}, nil
	}

	session, err := plan.NewSession(ctx, opts...)
	if err != nil {
		return nil, err
	}

	return &Runner{
		Run: func(ctx context.Context) error { return runIn(ctx, session) },
		Close: func() {
			_ = session.Close()

			closeAll()
		},
	}, nil
}
