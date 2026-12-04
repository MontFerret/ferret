package sdk_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/MontFerret/ferret/v2"
	"github.com/MontFerret/ferret/v2/pkg/module"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/sdk"
	"github.com/MontFerret/ferret/v2/pkg/source"
)

func TestNewModule(t *testing.T) {
	t.Run("registers through callback", func(t *testing.T) {
		called := false
		mod := sdk.NewModule("example", func(_ module.Bootstrap) error {
			called = true
			return nil
		})

		if mod.Name() != "example" {
			t.Fatalf("unexpected name %q", mod.Name())
		}

		if err := mod.Register(nil); err != nil {
			t.Fatalf("unexpected registration error: %v", err)
		}

		if !called {
			t.Fatal("expected registration callback to be called")
		}
	})

	t.Run("defers invalid constructor input", func(t *testing.T) {
		if err := sdk.NewModule("", func(_ module.Bootstrap) error { return nil }).Register(nil); err == nil {
			t.Fatal("expected empty name error")
		}

		if err := sdk.NewModule("example", nil).Register(nil); err == nil {
			t.Fatal("expected nil callback error")
		}
	})

	t.Run("adds module context to callback errors", func(t *testing.T) {
		sentinel := errors.New("failed")
		mod := sdk.NewModule("example", func(_ module.Bootstrap) error {
			return sentinel
		})

		err := mod.Register(nil)
		if !errors.Is(err, sentinel) {
			t.Fatalf("expected wrapped sentinel, got %v", err)
		}

		if !strings.Contains(err.Error(), `module "example": register`) {
			t.Fatalf("expected module context, got %v", err)
		}

		engine, err := ferret.New(ferret.WithModules(mod))
		if engine != nil || !errors.Is(err, sentinel) {
			t.Fatalf("expected engine registration failure, got engine=%v err=%v", engine, err)
		}
	})
}

func TestSDKModuleHostFunctionsResolveQualifiedNamesCaseInsensitively(t *testing.T) {
	t.Parallel()

	mod := sdk.NewModule("postgres", func(bootstrap module.Bootstrap) error {
		ns := bootstrap.Host().Library().Namespace("DB").Namespace("POSTGRES")

		return sdk.RegisterFunctions(ns, sdk.Func("QUERY", runtime.Function1(func(_ runtime.CallContext, arg runtime.Value) (runtime.Value, error) {
			return arg, nil
		})))
	})

	engine, err := ferret.New(ferret.WithoutStdlib(), ferret.WithModules(mod))
	if err != nil {
		t.Fatalf("new engine: %v", err)
	}
	defer func() { _ = engine.Close() }()

	for _, name := range []string{
		"db::postgres::query",
		"DB::POSTGRES::QUERY",
		"Db::Postgres::QuErY",
	} {
		query := `return ` + name + `("ok")`
		handle, runErr := engine.Run(t.Context(), source.NewAnonymous(query))
		if runErr != nil {
			t.Fatalf("run %q: %v", query, runErr)
		}

		output, err := handle.Collect(t.Context())
		if err != nil {
			t.Fatal(err)
		}

		if got := string(output.Data); got != `"ok"` {
			t.Fatalf("run %q = %s, want %q", query, got, `"ok"`)
		}
	}
}

func TestRegisterFunctions(t *testing.T) {
	library := runtime.NewLibrary()
	ns := library.Namespace("TEST")

	err := sdk.RegisterFunctions(ns,
		sdk.Func("ZERO", runtime.Function0(func(runtime.CallContext) (runtime.Value, error) {
			return runtime.None, nil
		})),
		sdk.Func("ONE", runtime.Function1(func(runtime.CallContext, runtime.Value) (runtime.Value, error) {
			return runtime.None, nil
		})),
		sdk.Func("TWO", runtime.Function2(func(runtime.CallContext, runtime.Value, runtime.Value) (runtime.Value, error) {
			return runtime.None, nil
		})),
		sdk.Func("THREE", runtime.Function3(func(runtime.CallContext, runtime.Value, runtime.Value, runtime.Value) (runtime.Value, error) {
			return runtime.None, nil
		})),
		sdk.Func("FOUR", runtime.Function4(func(runtime.CallContext, runtime.Value, runtime.Value, runtime.Value, runtime.Value) (runtime.Value, error) {
			return runtime.None, nil
		})),
		sdk.Func("VARIABLE", runtime.Function(func(runtime.CallContext, ...runtime.Value) (runtime.Value, error) {
			return runtime.None, nil
		})),
	)
	if err != nil {
		t.Fatalf("register functions: %v", err)
	}

	functions, err := library.Build()
	if err != nil {
		t.Fatalf("build library: %v", err)
	}

	for _, name := range []string{"ZERO", "ONE", "TWO", "THREE", "FOUR", "VARIABLE"} {
		if !functions.Has("TEST::" + name) {
			t.Errorf("expected %s to be registered", name)
		}
	}

	expected := []string{"TEST::FOUR", "TEST::ONE", "TEST::THREE", "TEST::TWO", "TEST::VARIABLE", "TEST::ZERO"}
	if actual := functions.List(); !slices.Equal(actual, expected) {
		t.Fatalf("expected declared function metadata %v, got %v", expected, actual)
	}
}

func TestRegisterFunctionsAllowsArityOverloads(t *testing.T) {
	library := runtime.NewLibrary()
	ns := library.Namespace("TEST")
	fn1 := runtime.Function1(func(_ runtime.CallContext, arg runtime.Value) (runtime.Value, error) {
		return arg, nil
	})
	fn2 := runtime.Function2(func(_ runtime.CallContext, left, _ runtime.Value) (runtime.Value, error) {
		return left, nil
	})
	variadic := runtime.Function(func(_ runtime.CallContext, args ...runtime.Value) (runtime.Value, error) {
		return runtime.NewInt(len(args)), nil
	})

	if err := sdk.RegisterFunctions(ns,
		sdk.Func("OVERLOAD", fn1),
		sdk.Func("Overload", fn2),
		sdk.Func("overload", variadic),
	); err != nil {
		t.Fatalf("register overloads: %v", err)
	}

	functions, err := library.Build()
	if err != nil {
		t.Fatalf("build library: %v", err)
	}
	if functions.Size() != 3 || len(functions.List()) != 1 {
		t.Fatalf("expected three definitions for one logical name, got size=%d list=%v", functions.Size(), functions.List())
	}
	if got := functions.List(); !slices.Equal(got, []string{"TEST::OVERLOAD"}) {
		t.Fatalf("expected first declared overload spelling, got %v", got)
	}
	if !functions.A1().Has("TEST::OVERLOAD") || !functions.A2().Has("TEST::OVERLOAD") || !functions.Var().Has("TEST::OVERLOAD") {
		t.Fatal("expected every arity overload to be registered")
	}

	if err := sdk.RegisterFunctions(ns, sdk.Func("overLOAD", fn1)); err == nil {
		t.Fatal("expected a duplicate name and arity to fail")
	}
}

func TestRegisterFunctionsIsAtomic(t *testing.T) {
	library := runtime.NewLibrary()
	ns := library.Namespace("TEST")
	valid := runtime.Function0(func(runtime.CallContext) (runtime.Value, error) {
		return runtime.None, nil
	})

	err := sdk.RegisterFunctions(ns,
		sdk.Func("VALID", valid),
		sdk.Func("", valid),
	)
	if err == nil {
		t.Fatal("expected validation error")
	}

	if ns.Function().Has("VALID") {
		t.Fatal("valid definition was registered after atomic validation failed")
	}

	err = sdk.RegisterFunctions(ns,
		sdk.Func("DUPLICATE", valid),
		sdk.Func("Duplicate", valid),
	)
	if err == nil {
		t.Fatal("expected duplicate error")
	}

	if ns.Function().Has("DUPLICATE") {
		t.Fatal("duplicate definition was partially registered")
	}

	if err := sdk.RegisterFunctions(ns, sdk.Func("EXISTING", valid)); err != nil {
		t.Fatalf("register existing function: %v", err)
	}

	sameNamespace := library.Namespace("test")
	err = sdk.RegisterFunctions(sameNamespace,
		sdk.Func("NEW", valid),
		sdk.Func("Existing", valid),
	)
	if err == nil {
		t.Fatal("expected existing definition error")
	}
	if sameNamespace.Function().Has("NEW") {
		t.Fatal("new definition was registered before existing-name validation failed")
	}

	var nilFunction runtime.Function0
	if err := sdk.RegisterFunctions(ns, sdk.Func("NIL", nilFunction)); err == nil {
		t.Fatal("expected nil function error")
	}
}

func TestTypedBinders(t *testing.T) {
	ctx := runtime.NewDirectCallContext(t.Context())

	zero := sdk.Bind0(func(runtime.CallContext) (runtime.Value, error) {
		return runtime.NewString("zero"), nil
	})
	one := sdk.Bind1(func(_ runtime.CallContext, value runtime.String) (runtime.Value, error) {
		return value, nil
	})
	two := sdk.Bind2(func(_ runtime.CallContext, left runtime.String, right runtime.Int) (runtime.Value, error) {
		return runtime.NewString(left.String() + right.String()), nil
	})
	three := sdk.Bind3(func(_ runtime.CallContext, first, second, third runtime.Int) (runtime.Value, error) {
		return first + second + third, nil
	})
	four := sdk.Bind4(func(_ runtime.CallContext, first, second, third, fourth runtime.Int) (runtime.Value, error) {
		return first + second + third + fourth, nil
	})

	value, err := zero(ctx)
	assertBoundResult(t, value, err, "zero")
	value, err = one(ctx, runtime.NewString("one"))
	assertBoundResult(t, value, err, "one")
	value, err = two(ctx, runtime.NewString("value"), runtime.NewInt(2))
	assertBoundResult(t, value, err, "value2")
	value, err = three(ctx, runtime.NewInt(1), runtime.NewInt(2), runtime.NewInt(3))
	assertBoundResult(t, value, err, "6")
	value, err = four(ctx, runtime.NewInt(1), runtime.NewInt(2), runtime.NewInt(3), runtime.NewInt(4))
	assertBoundResult(t, value, err, "10")
}

func TestTypedBinderErrorsAndNilResults(t *testing.T) {
	callCtx := runtime.NewDirectCallContext(t.Context())
	bound := sdk.Bind2(func(_ runtime.CallContext, left runtime.String, right runtime.Int) (runtime.Value, error) {
		return runtime.NewString(left.String() + right.String()), nil
	})

	_, err := bound(callCtx, runtime.NewString("ok"), runtime.NewString("wrong"))
	position, ok, _ := runtime.InvalidArgumentDetails(err)
	if !ok || position != 1 {
		t.Fatalf("expected argument position 1, got position=%d ok=%v err=%v", position, ok, err)
	}

	sentinel := errors.New("operation failed")
	failing := sdk.Bind0(func(runtime.CallContext) (runtime.Value, error) {
		return runtime.NewString("ignored"), sentinel
	})
	value, err := failing(callCtx)
	if value != runtime.None || !errors.Is(err, sentinel) {
		t.Fatalf("expected None and sentinel, got value=%v err=%v", value, err)
	}

	nilResult := sdk.Bind0(func(runtime.CallContext) (runtime.Value, error) {
		return nil, nil
	})
	value, err = nilResult(callCtx)
	if err != nil || value != runtime.None {
		t.Fatalf("expected nil result to normalize to None, got value=%v err=%v", value, err)
	}

	typedNilResult := sdk.Bind0(func(runtime.CallContext) (*sdk.HostValue[int], error) {
		return nil, nil
	})
	value, err = typedNilResult(callCtx)
	if err != nil || value != runtime.None {
		t.Fatalf("expected typed nil result to normalize to None, got value=%v err=%v", value, err)
	}
}

func TestTypedBinderArgumentPositions(t *testing.T) {
	bound := sdk.Bind4(func(_ runtime.CallContext, first, second, third, fourth runtime.Int) (runtime.Value, error) {
		return first + second + third + fourth, nil
	})

	for expected := 0; expected < 4; expected++ {
		args := []runtime.Value{
			runtime.NewInt(1),
			runtime.NewInt(2),
			runtime.NewInt(3),
			runtime.NewInt(4),
		}
		args[expected] = runtime.NewString("wrong")

		_, err := bound(runtime.NewDirectCallContext(t.Context()), args[0], args[1], args[2], args[3])
		position, ok, _ := runtime.InvalidArgumentDetails(err)
		if !ok || position != expected {
			t.Fatalf("expected argument position %d, got position=%d ok=%v err=%v", expected, position, ok, err)
		}
	}
}

func assertBoundResult(t *testing.T, value runtime.Value, err error, expected string) {
	t.Helper()

	if err != nil {
		t.Fatalf("unexpected bind error: %v", err)
	}

	if value.String() != expected {
		t.Fatalf("got %q, want %q", value.String(), expected)
	}
}
