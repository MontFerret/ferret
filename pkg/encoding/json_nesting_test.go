package encoding_test

import (
	"errors"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/encoding"
	ferretjson "github.com/MontFerret/ferret/v2/pkg/encoding/json"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

func TestRegisteredJSONCodecEnforcesMaxDepth(t *testing.T) {
	limited, err := ferretjson.New(ferretjson.WithMaxDepth(1))
	if err != nil {
		t.Fatal(err)
	}

	ctx := encoding.WithReadOnlyRegistry(t.Context(), encoding.NewRegistry(limited))

	codec, err := encoding.CodecFrom(ctx, ferretjson.ContentType)
	if err != nil {
		t.Fatal(err)
	}

	if data, err := encoding.EncodeBytes(ctx, codec, runtime.NewArray(0)); err != nil || string(data) != "[]" {
		t.Fatalf("encode at the limit = %s, %v", data, err)
	}

	if _, err := encoding.DecodeBytes(ctx, codec, []byte("[]")); err != nil {
		t.Fatalf("decode at the limit: %v", err)
	}

	if _, err := encoding.EncodeBytes(ctx, codec, runtime.NewArrayWith(runtime.NewArray(0))); !errors.Is(err, ferretjson.ErrMaxDepthExceeded) {
		t.Fatalf("encode beyond the limit returned %v", err)
	}

	if _, err := encoding.DecodeBytes(ctx, codec, []byte("[[]]")); !errors.Is(err, ferretjson.ErrMaxDepthExceeded) {
		t.Fatalf("decode beyond the limit returned %v", err)
	}
}
