package http_test

import (
	"errors"
	"testing"

	ferretencoding "github.com/MontFerret/ferret/v2/pkg/encoding"
	encodingjson "github.com/MontFerret/ferret/v2/pkg/encoding/json"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/stdlib/io/net/http"
)

func TestRequestBodyUsesRegisteredJSONCodec(t *testing.T) {
	codec, err := encodingjson.New(encodingjson.WithMaxDepth(1))
	if err != nil {
		t.Fatal(err)
	}

	params := runtime.NewObjectWith(map[string]runtime.Value{
		"url":  runtime.NewString("http://localhost"),
		"body": runtime.NewArrayWith(runtime.NewArray(0)),
	})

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

			if _, err := http.POST(ctx, params); !errors.Is(err, tc.want) {
				t.Fatalf("request returned %v, want %v", err, tc.want)
			}
		})
	}
}
