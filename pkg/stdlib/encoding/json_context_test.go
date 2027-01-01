package encoding

import (
	"context"
	"errors"
	"testing"

	ferretencoding "github.com/MontFerret/ferret/v2/pkg/encoding"
	encodingjson "github.com/MontFerret/ferret/v2/pkg/encoding/json"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

func TestJSONFunctionsPreserveCancellationAndStrictDocuments(t *testing.T) {
	parentCtx, cancel := context.WithCancel(t.Context())
	ctx := runtime.NewDirectCallContext(parentCtx)
	cancel()

	for _, call := range []func(runtime.CallContext, runtime.Value) (runtime.Value, error){JSONParse, JSONStringify} {
		if _, err := call(ctx, runtime.NewString("1")); !errors.Is(err, context.Canceled) {
			t.Fatalf("lost cancellation: %v", err)
		}
	}

	for _, text := range []string{"[1,]", "[1 2]", "[1", "1 {}"} {
		if _, err := JSONParse(runtime.NewDirectCallContext(t.Context()), runtime.NewString(text)); err == nil {
			t.Errorf("accepted %q", text)
		}
	}
}

func TestJSONFunctionsUseRegisteredCodec(t *testing.T) {
	codec, err := encodingjson.New(encodingjson.WithMaxDepth(1))
	if err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		registry *ferretencoding.Registry
		want     error
		name     string
	}{
		{name: "limited", registry: ferretencoding.NewRegistry(codec), want: encodingjson.ErrMaxDepthExceeded},
		{name: "missing", registry: ferretencoding.NewEmptyRegistry(), want: ferretencoding.ErrCodecNotFound},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := runtime.NewDirectCallContext(ferretencoding.WithRegistry(t.Context(), tc.registry))

			if _, err := JSONParse(ctx, runtime.NewString("[[1]]")); !errors.Is(err, tc.want) {
				t.Errorf("parse returned %v, want %v", err, tc.want)
			}

			if _, err := JSONStringify(ctx, runtime.NewArrayWith(runtime.NewArray(0))); !errors.Is(err, tc.want) {
				t.Errorf("stringify returned %v, want %v", err, tc.want)
			}
		})
	}
}
