package author_test

import (
	"context"
	"errors"
	"reflect"
	"testing"

	api "github.com/MontFerret/ferret/v2/docs/maintainers/architecture/own-r3a/testdata/api"
	r3b "github.com/MontFerret/ferret/v2/docs/maintainers/architecture/own-r3b/testdata/author"
	"github.com/MontFerret/ferret/v2/docs/maintainers/architecture/own-r3b/testdata/returnabi/author"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/sdk"
)

type registry[T any] struct {
	one  map[string]api.One[T]
	many map[string]api.Many[T]
}

func (r *registry[T]) Add1(name string, fn api.One[T]) {
	r.one[name] = fn
}

func (r *registry[T]) AddVariadic(name string, fn api.Many[T]) {
	r.many[name] = fn
}

func TestAuthorRegistrations(t *testing.T) {
	never := func(context.Context) (r3b.Product, error) {
		t.Fatal("direct Go call started a factory")
		return r3b.Product{}, nil
	}
	extensions := author.Producers{
		Open: never,
		Begin: func(runtime.Value) r3b.Factory {
			t.Fatal("constructed dependent factory before resolution")
			return never
		},
		Cursor: never,
	}
	t.Run("value", func(t *testing.T) {
		verify(t, extensions.RegisterValue, author.RequestOperation)
	})
	t.Run("outcome", func(t *testing.T) {
		verify(t, extensions.RegisterOutcome, func(out r3b.Outcome) (r3b.Operation, bool) {
			return out.Run, out.Run != nil
		})
	})
}

// Exercise the current SDK before the experimental resolver sees the return.
func TestCurrentSDKRequestNormalization(t *testing.T) {
	ctx := runtime.NewDirectCallContext(t.Context())
	request := author.Request(func(context.Context, r3b.Scope) (runtime.Value, error) {
		t.Fatal("binding ran the request")

		return nil, nil
	})
	typedNil := reflect.Zero(reflect.TypeOf(request)).Interface().(runtime.Value)
	if op, ok := author.RequestOperation(typedNil); !ok || op != nil {
		t.Fatal("expected a malformed request before binding")
	}

	for _, tc := range []struct{ input, want runtime.Value }{
		{request, request},
		{typedNil, runtime.None},
	} {
		bound := sdk.Bind0(func(runtime.CallContext) (runtime.Value, error) {
			return tc.input, nil
		})

		got, err := bound(ctx)
		if err != nil || got != tc.want {
			t.Fatalf("binding %T returned %T, %v, want %T", tc.input, got, err, tc.want)
		}
	}
}

func verify[T any](t *testing.T, register func(api.Registry[T]), classify func(T) (r3b.Operation, bool)) {
	t.Helper()
	reg := &registry[T]{make(map[string]api.One[T]), make(map[string]api.Many[T])}
	register(reg)
	ctx := t.Context()
	loan := runtime.NewArrayWith(runtime.Int(42))
	direct := func(name string, want runtime.Value) {
		t.Helper()
		out, err := reg.one[name](ctx, loan)
		checkOrdinary(t, classify, out, err, want)
	}
	direct("SEVEN", runtime.Int(7))
	direct("IDENTITY", loan)

	maybe := reg.many["MAYBE"]
	out, err := maybe(ctx, loan, runtime.False)
	checkOrdinary(t, classify, out, err, loan)
	out, err = maybe(ctx, loan, runtime.True)
	checkRequest(t, classify, out, err)
	if _, err = maybe(ctx, loan); !errors.Is(err, runtime.ErrInvalidArgument) {
		t.Fatal(err)
	}

	for _, name := range []string{"PAIR", "COUNT_CURSOR"} {
		out, err := reg.one[name](ctx, loan)
		checkRequest(t, classify, out, err)
	}
}

func checkOrdinary[T any](t *testing.T, classify func(T) (r3b.Operation, bool), out T, err error, want runtime.Value) {
	t.Helper()
	if _, ok := classify(out); err != nil || ok {
		t.Fatal(out, err)
	}

	value := any(out)
	if v, ok := value.(r3b.Outcome); ok {
		value = v.Value
	}

	if value != want {
		t.Fatal(value, want)
	}
}

func checkRequest[T any](t *testing.T, classify func(T) (r3b.Operation, bool), out T, err error) {
	t.Helper()
	if op, isRequest := classify(out); err != nil || !isRequest || op == nil {
		t.Fatal(out, err)
	}
}
