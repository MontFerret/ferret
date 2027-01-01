package json_test

import (
	"context"
	stdjson "encoding/json"
	"errors"
	"io"
	"strings"
	"testing"

	ferretencoding "github.com/MontFerret/ferret/v2/pkg/encoding"
	"github.com/MontFerret/ferret/v2/pkg/encoding/json"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

func TestJSONCodecOutputScanObservesCancellation(t *testing.T) {
	for _, tc := range []struct {
		name     string
		fragment string
	}{
		{name: "scanned", fragment: strings.Repeat(" ", 8<<10) + "[[]]"},
		{name: "counted", fragment: strings.Repeat(" ", 8<<10) + "[]"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()

			enc := newLimitedCodec(t, 1).EncodeWith().PreHook(func(context.Context, runtime.Value) error {
				cancel()

				return nil
			}).Encoder()

			_, err := ferretencoding.EncodeBytes(ctx, enc, runtime.NewBox(stdjson.RawMessage(tc.fragment)))
			if !errors.Is(err, context.Canceled) || errors.Is(err, json.ErrMaxDepthExceeded) {
				t.Fatalf("canceled scan returned %v", err)
			}
		})
	}
}

func TestJSONCodecOutputScanKeepsStateAcrossChunks(t *testing.T) {
	const chunk = 4096

	// Shifting each fragment moves its quotes and escapes over the boundary.
	for _, tc := range []struct {
		fragment string
		depth    int
	}{
		{fragment: `["[[\"[[\\",[]]`, depth: 2},
		{fragment: `["\\\"[[[",{"\\":1}]`, depth: 2},
		{fragment: `["\\",[[]]]`, depth: 3},
	} {
		for shift := range len(tc.fragment) + 1 {
			raw := strings.Repeat(" ", chunk-shift) + tc.fragment
			value := runtime.NewBox(stdjson.RawMessage(raw))

			out, err := ferretencoding.EncodeBytes(t.Context(), newLimitedCodec(t, tc.depth), value)
			if err != nil || string(out) != raw {
				t.Fatalf("%s shifted by %d at its depth: %v", tc.fragment, shift, err)
			}

			_, err = ferretencoding.EncodeBytes(t.Context(), newLimitedCodec(t, tc.depth-1), value)
			if !errors.Is(err, json.ErrMaxDepthExceeded) {
				t.Fatalf("%s shifted by %d beyond the limit: %v", tc.fragment, shift, err)
			}
		}
	}
}

func TestJSONCodecKeepsReaderFailureAtDepthLimit(t *testing.T) {
	document := strings.Repeat("[", json.MaxDepthLimit)
	deep := document + "["

	var depthErr error
	if depthErr = stdjson.Unmarshal([]byte(deep), new(any)); depthErr == nil {
		t.Fatal("standard decoding accepted the document")
	}

	for _, tc := range []struct {
		failure error
		name    string
	}{
		{name: "text", failure: errors.New("upstream exceeded max depth")},
		{name: "syntax_error", failure: depthErr},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := json.Default.Decode(t.Context(), io.MultiReader(strings.NewReader(document), failingReader{tc.failure}))
			if !errors.Is(err, tc.failure) || errors.Is(err, json.ErrMaxDepthExceeded) {
				t.Fatalf("reader failure returned %v", err)
			}
		})
	}

	// The opener is read together with the failure, so both causes are real.
	failure := errors.New("connection lost")
	_, err := json.Default.Decode(t.Context(), &finalChunkReader{data: deep, failure: failure})
	if !errors.Is(err, failure) || !errors.Is(err, json.ErrMaxDepthExceeded) {
		t.Fatalf("depth failure with a reader failure returned %v", err)
	}
}

func TestJSONCodecClassifiesStandardDepthFailures(t *testing.T) {
	deep := strings.Repeat("[", json.MaxDepthLimit+1) + strings.Repeat("]", json.MaxDepthLimit+1)
	value := runtime.NewBox(map[string]any{"x": stdjson.RawMessage(deep)})

	_, err := ferretencoding.EncodeBytes(t.Context(), json.Default, value)

	var cause *stdjson.SyntaxError
	if !errors.Is(err, json.ErrMaxDepthExceeded) || !errors.As(err, &cause) {
		t.Fatalf("encode beyond the standard limit returned %T: %v", err, err)
	}

	// An ordinary syntax error is not a depth failure.
	_, err = ferretencoding.EncodeBytes(t.Context(), json.Default, runtime.NewBox(map[string]any{"x": stdjson.RawMessage(`[`)}))
	if err == nil || errors.Is(err, json.ErrMaxDepthExceeded) {
		t.Fatalf("invalid fragment returned %v", err)
	}
}

func TestJSONCodecConfigurationIsPublishedAsSnapshot(t *testing.T) {
	var mutate func()

	codec, err := json.New(json.WithMaxDepth(1), retainConfig(json.WithMaxDepth(2), json.WithMaxDepth(1), &mutate))
	if err != nil {
		t.Fatal(err)
	}

	derived := codec.EncodeWith().PreHook(func(context.Context, runtime.Value) error { return nil }).Encoder()

	mutate()

	for _, enc := range []ferretencoding.Encoder{codec, derived} {
		if _, err := ferretencoding.EncodeBytes(t.Context(), enc, nestedArray(2)); !errors.Is(err, json.ErrMaxDepthExceeded) {
			t.Fatalf("encode after a late option returned %v", err)
		}
	}

	if _, err := ferretencoding.DecodeBytes(t.Context(), codec, []byte("[[]]")); !errors.Is(err, json.ErrMaxDepthExceeded) {
		t.Fatalf("decode after a late option returned %v", err)
	}
}

// retainConfig infers the unexported configuration type, as a caller's generic
// option wrapper can, and lets it apply late after construction has returned.
func retainConfig[T any](late, now func(*T) error, mutate *func()) func(*T) error {
	return func(config *T) error {
		*mutate = func() { _ = late(config) }

		return now(config)
	}
}
