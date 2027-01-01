package json_test

import (
	"context"
	stdjson "encoding/json"
	"errors"
	"io"
	"strings"
	"sync"
	"testing"

	ferretencoding "github.com/MontFerret/ferret/v2/pkg/encoding"
	"github.com/MontFerret/ferret/v2/pkg/encoding/json"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

type (
	hostList struct{ *runtime.Array }

	hostMap struct{ *runtime.Object }
)

func newLimitedCodec(t *testing.T, depth int) json.Codec {
	t.Helper()

	codec, err := json.New(json.WithMaxDepth(depth))
	if err != nil {
		t.Fatal(err)
	}

	return codec
}

func TestJSONCodecDefaultMaxDepth(t *testing.T) {
	accepted := strings.Repeat("[", json.DefaultMaxDepth) + strings.Repeat("]", json.DefaultMaxDepth)

	for _, codec := range []json.Codec{json.Default, {}} {
		value, err := ferretencoding.DecodeBytes(t.Context(), codec, []byte(accepted))
		if err != nil {
			t.Fatalf("decode at the limit: %v", err)
		}

		out, err := ferretencoding.EncodeBytes(t.Context(), codec, value)
		if err != nil || string(out) != accepted || !stdjson.Valid(out) {
			t.Fatalf("round trip at the limit changed the document: %v", err)
		}

		if _, err := ferretencoding.EncodeBytes(t.Context(), codec, runtime.NewArrayWith(value)); !errors.Is(err, json.ErrMaxDepthExceeded) {
			t.Fatalf("encode beyond the limit returned %v", err)
		}

		_, err = ferretencoding.DecodeBytes(t.Context(), codec, []byte("["+accepted+"]"))
		if !errors.Is(err, json.ErrMaxDepthExceeded) {
			t.Fatalf("decode beyond the limit returned %v", err)
		}

		// The tokenizer may reject this depth first. The message shows which
		// of the decoder's two checks this toolchain exercised.
		t.Log(err)
	}
}

func TestJSONCodecDistinguishesSharedValuesFromCycles(t *testing.T) {
	shared := runtime.NewArrayWith(runtime.Int(1))
	value := runtime.NewArrayWith(shared, shared, runtime.NewArrayWith(shared))

	out, err := ferretencoding.EncodeBytes(t.Context(), newLimitedCodec(t, 3), value)
	if err != nil || string(out) != "[[1],[1],[[1]]]" {
		t.Fatalf("shared value = %s, %v", out, err)
	}

	_, err = ferretencoding.EncodeBytes(t.Context(), newLimitedCodec(t, 2), value)
	if !errors.Is(err, json.ErrMaxDepthExceeded) || errors.Is(err, json.ErrCyclicValue) {
		t.Fatalf("shared value beyond the limit returned %v", err)
	}

	cyclic := runtime.NewArray(1)
	if err := cyclic.Append(t.Context(), runtime.NewObjectWith(map[string]runtime.Value{"x": cyclic})); err != nil {
		t.Fatal(err)
	}

	_, err = ferretencoding.EncodeBytes(t.Context(), newLimitedCodec(t, 2), cyclic)
	if !errors.Is(err, json.ErrCyclicValue) || errors.Is(err, json.ErrMaxDepthExceeded) {
		t.Fatalf("cyclic value returned %v", err)
	}
}

func TestJSONCodecMeasuresDocumentNesting(t *testing.T) {
	const limit = 3

	codec := newLimitedCodec(t, limit)

	for _, tc := range []struct {
		document string
		depth    int
	}{
		{document: `1`, depth: 0},
		{document: `[]`, depth: 1},
		{document: `{}`, depth: 1},
		{document: `["[[[[{{{{"]`, depth: 1},
		{document: `{"a":[1]}`, depth: 2},
		{document: `[[[]],[[]],[[]]]`, depth: 3},
		{document: `{"a":[{}]}`, depth: 3},
		{document: `[[[[]]]]`, depth: 4},
		{document: `{"a":[{"b":{}}]}`, depth: 4},
	} {
		t.Run(tc.document, func(t *testing.T) {
			value, err := ferretencoding.DecodeBytes(t.Context(), json.Default, []byte(tc.document))
			if err != nil {
				t.Fatal(err)
			}

			_, decodeErr := ferretencoding.DecodeBytes(t.Context(), codec, []byte(tc.document))
			out, encodeErr := ferretencoding.EncodeBytes(t.Context(), codec, value)

			if tc.depth > limit {
				if !errors.Is(decodeErr, json.ErrMaxDepthExceeded) || !errors.Is(encodeErr, json.ErrMaxDepthExceeded) {
					t.Fatalf("depth %d: decode %v, encode %v", tc.depth, decodeErr, encodeErr)
				}

				return
			}

			if decodeErr != nil || encodeErr != nil || string(out) != tc.document {
				t.Fatalf("depth %d: decode %v, encode %s, %v", tc.depth, decodeErr, out, encodeErr)
			}
		})
	}
}

func TestJSONCodecMeasuresCustomValueNesting(t *testing.T) {
	empty := runtime.NewArray(0)

	for _, tc := range []struct {
		value runtime.Value
		name  string
		depth int
	}{
		{name: "range", value: runtime.NewRange(1, 2), depth: 1},
		{name: "iterable", value: &iterOnly{items: []runtime.Value{&iterOnly{}}}, depth: 2},
		{name: "list", value: &hostList{Array: runtime.NewArrayWith(empty)}, depth: 2},
		{name: "map", value: &hostMap{Object: runtime.NewObjectWith(map[string]runtime.Value{"a": empty})}, depth: 2},
		{name: "marshaler", value: &marshalerValue{}, depth: 1},
		{name: "raw", value: &unwrapValue{value: stdjson.RawMessage(`{"\"[{":["\\",{}],"b":[[]]}`)}, depth: 3},
		{name: "fallback", value: &unwrapValue{value: map[string]any{"a": []int{1}}}, depth: 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// The enclosing array checks that outer levels count as well.
			value := runtime.NewArrayWith(tc.value)

			out, err := ferretencoding.EncodeBytes(t.Context(), newLimitedCodec(t, tc.depth+1), value)
			if err != nil || !stdjson.Valid(out) {
				t.Fatalf("encode at the limit = %s, %v", out, err)
			}

			if _, err := ferretencoding.EncodeBytes(t.Context(), newLimitedCodec(t, tc.depth), value); !errors.Is(err, json.ErrMaxDepthExceeded) {
				t.Fatalf("encode beyond the limit returned %v", err)
			}
		})
	}
}

func TestJSONCodecValidatesMaxDepth(t *testing.T) {
	for _, depth := range []int{-1, 0, json.MaxDepthLimit + 1} {
		if _, err := json.New(json.WithMaxDepth(depth)); !errors.Is(err, runtime.ErrInvalidArgument) {
			t.Errorf("max depth %d returned %v", depth, err)
		}
	}

	for _, depth := range []int{1, json.MaxDepthLimit} {
		if _, err := json.New(nil, json.WithMaxDepth(depth)); err != nil {
			t.Errorf("max depth %d returned %v", depth, err)
		}
	}
}

func TestJSONCodecDerivedCodecsKeepMaxDepth(t *testing.T) {
	base := newLimitedCodec(t, 1)
	// A second configuration must not affect the first.
	wider := newLimitedCodec(t, 2)
	withEncoderHook := base.EncodeWith().PreHook(func(context.Context, runtime.Value) error { return nil }).Encoder().(json.Codec)
	withHooks := withEncoderHook.DecodeWith().PreHook(func(context.Context) error { return nil }).Decoder().(json.Codec)

	for _, tc := range []struct {
		want  error
		codec json.Codec
		name  string
	}{
		{name: "base", codec: base, want: json.ErrMaxDepthExceeded},
		{name: "encoder_hook", codec: withEncoderHook, want: json.ErrMaxDepthExceeded},
		{name: "both_hooks", codec: withHooks, want: json.ErrMaxDepthExceeded},
		{name: "wider", codec: wider},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := ferretencoding.EncodeBytes(t.Context(), tc.codec, nestedArray(2)); !errors.Is(err, tc.want) {
				t.Fatalf("encode returned %v, want %v", err, tc.want)
			}

			if _, err := ferretencoding.DecodeBytes(t.Context(), tc.codec, []byte("[[1]]")); !errors.Is(err, tc.want) {
				t.Fatalf("decode returned %v, want %v", err, tc.want)
			}
		})
	}
}

func TestJSONCodecMaxDepthFailureSettlesIterator(t *testing.T) {
	codec := newLimitedCodec(t, 1)
	iter := &closingIterator{iterOnlyIter: iterOnlyIter{items: []runtime.Value{runtime.NewArray(0), runtime.Int(1)}}}

	err := codec.Encode(t.Context(), io.Discard, &closingIterable{iter: iter})
	if !errors.Is(err, json.ErrMaxDepthExceeded) || iter.closes != 1 || iter.idx != 1 {
		t.Fatalf("iterator settlement: next=%d closes=%d err=%v", iter.idx, iter.closes, err)
	}
}

func TestJSONCodecSharesMaxDepthAcrossConcurrentCalls(t *testing.T) {
	codec := newLimitedCodec(t, 8)
	accepted, rejected := nestedArray(8), nestedArray(9)

	var group sync.WaitGroup
	for range 8 {
		group.Go(func() {
			for range 50 {
				out, err := ferretencoding.EncodeBytes(t.Context(), codec, accepted)
				if err != nil {
					t.Errorf("encode at the limit: %v", err)

					return
				}

				if _, err := ferretencoding.DecodeBytes(t.Context(), codec, out); err != nil {
					t.Errorf("decode at the limit: %v", err)
				}

				if _, err := ferretencoding.EncodeBytes(t.Context(), codec, rejected); !errors.Is(err, json.ErrMaxDepthExceeded) {
					t.Errorf("encode beyond the limit: %v", err)
				}

				if _, err := ferretencoding.DecodeBytes(t.Context(), codec, []byte("["+string(out)+"]")); !errors.Is(err, json.ErrMaxDepthExceeded) {
					t.Errorf("decode beyond the limit: %v", err)
				}
			}
		})
	}

	group.Wait()
}
