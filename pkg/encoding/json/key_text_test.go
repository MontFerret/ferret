package json_test

import (
	"context"
	stdjson "encoding/json"
	"errors"
	"math"
	"testing"
	"time"

	ferretencoding "github.com/MontFerret/ferret/v2/pkg/encoding"
	"github.com/MontFerret/ferret/v2/pkg/encoding/json"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

func TestJSONCodecStopsCyclicMapKeys(t *testing.T) {
	for _, shape := range []string{"array", "object"} {
		for _, limit := range []int{1, 3, json.DefaultMaxDepth} {
			t.Run(shape, func(t *testing.T) {
				leaf := &countedLeaf{Value: runtime.None, budget: 64}

				key := runtime.NewArrayWith(leaf)
				if shape == "array" {
					_ = key.Append(t.Context(), key)
				} else {
					_ = key.Append(t.Context(), runtime.NewObjectWith(map[string]runtime.Value{"x": key}))
				}

				err := encodeKey(t, t.Context(), newLimitedCodec(t, limit), key)
				if !errors.Is(err, json.ErrCyclicValue) || leaf.calls > leaf.budget {
					t.Fatalf("limit %d: cyclic key returned %v after %d calls", limit, err, leaf.calls)
				}
			})
		}
	}
}

func TestJSONCodecMapKeyFormattingObservesCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	leaf := &countedLeaf{Value: runtime.None, budget: 2048, onCall: func(int) { cancel() }}

	leaves := make([]runtime.Value, 1024)
	for i := range leaves {
		leaves[i] = leaf
	}

	err := encodeKey(t, ctx, json.Default, runtime.NewArrayOf(leaves))
	if !errors.Is(err, context.Canceled) || leaf.calls > 256 {
		t.Fatalf("canceled key returned %v after %d calls", err, leaf.calls)
	}
}

func TestJSONCodecKeepsMapKeyText(t *testing.T) {
	shared := runtime.NewArrayWith(runtime.Int(1))
	leaves := runtime.NewArrayWith(
		nil, runtime.None, runtime.True, runtime.False, runtime.Int(-1), runtime.Float(1e30), runtime.Float(math.Inf(1)),
		runtime.Duration(time.Microsecond), runtime.String("a\"\\\n\x01<é\xff"), runtime.Binary("bin"),
		runtime.NewDateTime(time.Unix(0, 1).UTC()), runtime.NewRange(1, 3), runtime.NewBox(1),
		&marshalerValue{}, &hostList{Array: shared}, &hostMap{Object: runtime.NewObject()}, shared, shared,
	)

	for _, key := range []runtime.Value{
		runtime.String("a\"b"), runtime.Int(1), runtime.None, runtime.NewRange(1, 3), &marshalerValue{},
		runtime.NewArray(0), runtime.NewObject(), leaves, nestedArray(8),
		runtime.NewObjectWith(map[string]runtime.Value{"b\"": leaves, "a": runtime.None, "": runtime.NewObject()}),
	} {
		// Key text is not document structure, so it may nest beyond the limit.
		out, err := ferretencoding.EncodeBytes(t.Context(), newLimitedCodec(t, 1), &keyedMap{Object: runtime.NewObject(), key: key})
		if err != nil {
			t.Fatalf("key %s: %v", key, err)
		}

		want, err := ferretencoding.EncodeBytes(t.Context(), json.Default, runtime.String(key.String()))
		if err != nil {
			t.Fatal(err)
		}

		if string(out) != "{"+string(want)+":1}" || !stdjson.Valid(out) {
			t.Fatalf("key text = %s, want %s", out, want)
		}
	}
}

// encodeKey reports an exhausted leaf budget as a failure of the calling test.
func encodeKey(t *testing.T, ctx context.Context, codec json.Codec, key runtime.Value) (err error) {
	t.Helper()

	defer func() {
		if cause := recover(); cause != nil {
			t.Fatalf("key formatting was not bounded: %v", cause)
		}
	}()

	_, err = ferretencoding.EncodeBytes(ctx, codec, &keyedMap{Object: runtime.NewObject(), key: key})

	return err
}
