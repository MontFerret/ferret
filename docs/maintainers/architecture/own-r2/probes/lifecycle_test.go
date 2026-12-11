package probes

import (
	"context"
	"strings"
	"testing"

	"github.com/dop251/goja"
	"go.starlark.net/starlark"
)

func TestStarlarkLifetime(t *testing.T) {
	thread := &starlark.Thread{Name: "producer"}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	thread.SetLocal("context", ctx)
	borrowed := openHandle(t)
	var acquired []*handle
	var retained context.Context
	host := starlark.NewBuiltin("get_handle", func(th *starlark.Thread, _ *starlark.Builtin, args starlark.Tuple, _ []starlark.Tuple) (starlark.Value, error) {
		retained = th.Local("context").(context.Context)
		if args[0] == starlark.False {
			return borrowed, nil
		}

		h := openHandle(t)
		acquired = append(acquired, h)

		return h, nil
	})

	globals, err := starlark.ExecFile(thread, "probe.star", `
def produce():
    h = get_handle(True)
    return [get_handle(False), h, lambda: h]

def broken():
    h = get_handle(True)
    fail("after acquisition")
`, starlark.StringDict{"get_handle": host})
	if err != nil {
		t.Fatal(err)
	}

	run := func() *starlark.List {
		t.Helper()

		v, err := starlark.Call(thread, globals["produce"], nil, nil)
		if err != nil {
			t.Fatal(err)
		}

		return v.(*starlark.List)
	}
	first, second := run(), run()
	if len(acquired) != 2 || first.Index(0) != borrowed || second.Index(0) != borrowed ||
		first.Index(1) != acquired[0] || second.Index(1) != acquired[1] {
		t.Fatal("unexpected acquisition or alias")
	}

	alias, err := starlark.Call(&starlark.Thread{Name: "consumer"}, first.Index(2), nil, nil)
	if err != nil || alias != acquired[0] {
		t.Fatalf("retained closure: %v, %v", alias, err)
	}

	acquired[0].checkOpen(t)
	acquired[0].dispose(t)
	acquired[1].checkOpen(t)
	borrowed.checkOpen(t)

	_, err = starlark.Call(thread, globals["broken"], nil, nil)
	if err == nil || !strings.Contains(err.Error(), "after acquisition") || len(acquired) != 3 {
		t.Fatalf("expected failure after acquiring a third handle: %v", err)
	}

	acquired[2].checkOpen(t)
	acquired[2].dispose(t)
	acquired[1].dispose(t)
	cancel()

	if retained != ctx || retained.Err() != context.Canceled {
		t.Fatal("unexpected context after host cancellation")
	}

	borrowed.checkOpen(t)
	borrowed.dispose(t)
}

func TestGojaLifetime(t *testing.T) {
	vm := goja.New()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	borrowed := openHandle(t)
	var acquired []*handle
	var retained context.Context
	borrowedValue := vm.ToValue(borrowed)
	err := vm.Set("get_handle", func(call goja.FunctionCall, r *goja.Runtime) goja.Value {
		retained = ctx
		if !call.Argument(0).ToBoolean() {
			return borrowedValue
		}

		h := openHandle(t)
		acquired = append(acquired, h)

		return r.ToValue(h)
	})
	if err != nil {
		t.Fatal(err)
	}

	_, err = vm.RunString(`
	function produce() {
		const h = get_handle(true);
		return { borrowed: get_handle(false), h, later: () => h };
	}
	`)
	if err != nil {
		t.Fatal(err)
	}

	run := func() *goja.Object {
		t.Helper()

		v, err := vm.RunString("produce()")
		if err != nil {
			t.Fatal(err)
		}

		return v.ToObject(vm)
	}
	first, second := run(), run()
	if len(acquired) != 2 || first.Get("borrowed").Export() != borrowed || second.Get("borrowed").Export() != borrowed ||
		first.Get("h").Export() != acquired[0] || second.Get("h").Export() != acquired[1] {
		t.Fatal("unexpected acquisition or alias")
	}

	later, ok := goja.AssertFunction(first.Get("later"))
	if !ok {
		t.Fatal("expected a callable")
	}

	alias, err := later(goja.Undefined())
	if err != nil || alias.Export() != acquired[0] {
		t.Fatalf("retained closure: %v, %v", alias, err)
	}

	acquired[0].checkOpen(t)
	acquired[0].dispose(t)
	acquired[1].checkOpen(t)
	borrowed.checkOpen(t)

	_, err = vm.RunString("get_handle(true); throw new Error('after acquisition')")
	if err == nil || !strings.Contains(err.Error(), "after acquisition") || len(acquired) != 3 {
		t.Fatalf("expected failure after acquiring a third handle: %v", err)
	}

	acquired[2].checkOpen(t)
	acquired[2].dispose(t)
	acquired[1].dispose(t)
	cancel()

	if retained != ctx || retained.Err() != context.Canceled {
		t.Fatal("unexpected captured context after host cancellation")
	}

	borrowed.checkOpen(t)
	borrowed.dispose(t)
}

func TestGojaRejectsForeignObject(t *testing.T) {
	producer, consumer := goja.New(), goja.New()
	object := producer.NewObject()
	if err := producer.Set("local", object); err != nil {
		t.Fatalf("install object in its own runtime: %v", err)
	}

	err := consumer.Set("foreign", object)
	if err == nil || !strings.Contains(err.Error(), "Illegal runtime transition of an Object") {
		t.Fatalf("install ordinary object in another runtime: got %v, want runtime transition error", err)
	}
}
