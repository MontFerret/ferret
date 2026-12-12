package ferret_test

import (
	"context"
	"errors"
	"io"
	"testing"

	"github.com/MontFerret/ferret/v2"
	"github.com/MontFerret/ferret/v2/pkg/compiler"
	"github.com/MontFerret/ferret/v2/pkg/file"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/vm"
)

func TestX1Scalar(t *testing.T) {
	ctx := context.Background()
	src := file.NewAnonymousSource("RETURN ACQUIRE()")
	h := &x1Handle{closeErr: errors.New("close failed")}
	acquire := vm.WithFunction("ACQUIRE", func(context.Context, ...runtime.Value) (runtime.Value, error) {
		return h, nil
	})
	program, err := compiler.New().Compile(src)
	x1Check(t, err)
	env, err := vm.NewEnvironment([]vm.EnvironmentOption{acquire})
	x1Check(t, err)
	v, err := vm.New(program).Run(ctx, env)
	x1Check(t, err)

	if v != h || h.closes != 0 {
		t.Fatalf("raw VM value %T, closes %d", v, h.closes)
	}

	var hooks string
	e := x1Engine(t,
		ferret.WithSessionCloseHook(func() error {
			hooks += "session "

			return nil
		}),
		ferret.WithPlanCloseHook(func() error {
			hooks += "plan"

			return nil
		}),
	)
	r, err := e.Run(ctx, src, acquire)
	x1Check(t, err)

	if hooks != "session plan" || !ferret.IsScalar(r) || h.closes != 0 {
		t.Fatalf("hooks %q, result %T, closes %d", hooks, r, h.closes)
	}

	x1Next(t, r, h)
	_, err = r.Next(ctx)
	if !errors.Is(err, io.EOF) || h.closes != 0 {
		t.Fatalf("second read %v, closes %d", err, h.closes)
	}

	for i := 1; i <= 2; i++ {
		if err := r.Close(); err != h.closeErr || h.closes != i {
			t.Fatalf("close %d returned %v, closes %d", i, err, h.closes)
		}
	}

	t.Logf("raw and scalar same pointer, hooks before Next [%s], closes at EOF 0, after two failed Close calls %d", hooks, h.closes)
}

func TestX1Session(t *testing.T) {
	ctx := context.Background()
	e := x1Engine(t)
	p, err := e.Compile(ctx, file.NewAnonymousSource("RETURN @handle"))
	x1Check(t, err)
	h := &x1Handle{}
	s, err := p.NewSession(ferret.WithSessionParam("handle", h))
	x1Check(t, err)
	first, err := s.Run(ctx)
	x1Check(t, err)
	second, err := s.Run(ctx)
	x1Check(t, err)
	x1Check(t, s.Close())
	x1Check(t, p.Close())
	if h.closes != 0 {
		t.Fatalf("closes after session and plan %d", h.closes)
	}

	x1Next(t, first, h)
	x1Check(t, first.Close())
	x1Next(t, second, h)
	if h.closes != 1 {
		t.Fatalf("closes at second read %d", h.closes)
	}

	x1Check(t, second.Close())
	if h.closes != 2 {
		t.Fatalf("final closes %d", h.closes)
	}

	t.Log("same parameter on sequential runs, closes after session + plan / first result / second result = 0 / 1 / 2")
}

func TestX1Graph(t *testing.T) {
	ctx := context.Background()
	h, retained, r := x1Retain(t, `
        FUNC passthrough(x) => x
        LET x = passthrough(ACQUIRE()) RETURN RETAIN({left: [x], right: x})`)
	item, right := x1ReadGraph(t, retained)
	if item != h || right != h {
		t.Fatalf("expected one handle via both paths, got %T %v and %T %v", item, item, right, right)
	}

	obj := retained.(runtime.Map)
	added := &x1Handle{}
	x1Check(t, obj.Set(ctx, runtime.String("right"), added))
	v, err := r.Next(ctx)
	x1Check(t, err)
	right, err = v.(runtime.Map).Get(ctx, runtime.String("right"))
	x1Check(t, err)

	if v != retained || right != added {
		t.Fatal("retained mutation missing from result")
	}

	x1Check(t, r.Close())
	if h.closes != 0 || added.closes != 0 {
		t.Fatalf("original closes %d, added closes %d", h.closes, added.closes)
	}

	t.Log("left[0] == right initially, host replacement visible on Next, original and replacement closes 0 / 0")
}

// The two graph queries exercise different locations for object construction.
func TestX1GraphInsideFunction(t *testing.T) {
	h, retained, r := x1Retain(t, `
        FUNC wrap(x) => {left: [x], right: x}
        RETURN RETAIN(wrap(ACQUIRE()))`)
	item, right := x1ReadGraph(t, retained)
	x1Next(t, r, retained)
	x1Check(t, r.Close())
	t.Logf("inside wrap, left[0] %T, right %T, closes %d", item, right, h.closes)
	if item != nil || right != runtime.None || h.closes != 0 {
		t.Fatal("unexpected graph or close count")
	}
}

func TestX1CallExits(t *testing.T) {
	fail := errors.New("native failure")
	for _, tc := range []struct {
		name, query, callback string
		wantErr               error
	}{
		{"discard", "RETURN SINK(ACQUIRE())", "sink", nil},
		{"value_and_error", "RETURN FAILVALUE(ACQUIRE())", "error", fail},
		{"protected", "RETURN FAILVALUE(ACQUIRE())?", "error", nil},
		{"panic", "RETURN PANICVALUE(ACQUIRE())?", "panic", fail},
		{"after_hook", "RETURN ACQUIRE()", "hook", fail},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var (
				h    *x1Handle
				path string
			)

			e := x1Engine(t, ferret.WithAfterRunHook(func(_ context.Context, err error) error {
				if tc.name == "after_hook" && err == nil {
					path = "hook"

					return fail
				}

				return nil
			}))
			r, err := e.Run(context.Background(), file.NewAnonymousSource(tc.query),
				vm.WithFunction("ACQUIRE", func(context.Context, ...runtime.Value) (runtime.Value, error) {
					h = &x1Handle{}

					return h, nil
				}),
				vm.WithFunction("SINK", func(context.Context, ...runtime.Value) (runtime.Value, error) {
					path = "sink"

					return runtime.None, nil
				}),
				vm.WithFunction("FAILVALUE", func(_ context.Context, args ...runtime.Value) (runtime.Value, error) {
					path = "error"

					return args[0], fail
				}),
				vm.WithFunction("PANICVALUE", func(context.Context, ...runtime.Value) (runtime.Value, error) {
					path = "panic"
					panic(fail)
				}),
			)
			if !errors.Is(err, tc.wantErr) || (r == nil) != (err != nil) || h == nil || path != tc.callback {
				t.Fatalf("result %T, run error %v, acquired %t, callback %q", r, err, h != nil, path)
			}

			if r != nil {
				x1Next(t, r, runtime.None)
				x1Check(t, r.Close())
			}

			if h.closes != 0 {
				t.Fatalf("unexpected closes %d", h.closes)
			}

			t.Logf("callback %q, run error %t, closes %d", path, err != nil, h.closes)
		})
	}
}

func x1Engine(t *testing.T, opts ...ferret.Option) *ferret.Engine {
	t.Helper()
	e, err := ferret.New(opts...)
	x1Check(t, err)
	t.Cleanup(func() { x1Check(t, e.Close()) })

	return e
}

func x1Check(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func x1Next(t *testing.T, r ferret.Result, want runtime.Value) {
	t.Helper()
	v, err := r.Next(context.Background())
	x1Check(t, err)

	if v != want {
		t.Fatalf("read %T %v, want %T %v", v, v, want, want)
	}
}

func x1Retain(t *testing.T, query string) (*x1Handle, runtime.Value, ferret.Result) {
	t.Helper()
	var (
		h        *x1Handle
		retained runtime.Value
	)

	e := x1Engine(t)
	r, err := e.Run(context.Background(), file.NewAnonymousSource(query),
		vm.WithFunction("ACQUIRE", func(context.Context, ...runtime.Value) (runtime.Value, error) {
			h = &x1Handle{}

			return h, nil
		}),
		vm.WithFunction("RETAIN", func(_ context.Context, args ...runtime.Value) (runtime.Value, error) {
			retained = args[0]

			return retained, nil
		}),
	)
	x1Check(t, err)

	if h == nil || retained == nil || !ferret.IsScalar(r) {
		t.Fatal("expected acquisition and retention in a scalar result")
	}

	return h, retained, r
}

func x1ReadGraph(t *testing.T, retained runtime.Value) (runtime.Value, runtime.Value) {
	t.Helper()
	ctx := context.Background()
	obj := retained.(runtime.Map)
	left, err := obj.Get(ctx, runtime.String("left"))
	x1Check(t, err)
	item, err := left.(*runtime.Array).At(ctx, 0)
	x1Check(t, err)
	right, err := obj.Get(ctx, runtime.String("right"))
	x1Check(t, err)

	return item, right
}
