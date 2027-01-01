package data_test

import (
	"errors"
	"testing"

	ferretencoding "github.com/MontFerret/ferret/v2/pkg/encoding"
	"github.com/MontFerret/ferret/v2/pkg/encoding/json"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/vm/internal/data"
)

func TestFastObjectJSONHonorsConfiguredDepth(t *testing.T) {
	codec, err := json.New(json.WithMaxDepth(3))
	if err != nil {
		t.Fatal(err)
	}

	// The enclosing array checks that outer levels count as well.
	if _, err := ferretencoding.EncodeBytes(t.Context(), codec, runtime.NewArrayWith(nestedFastObject(2))); err != nil {
		t.Fatalf("encode at the limit: %v", err)
	}

	if _, err := ferretencoding.EncodeBytes(t.Context(), codec, runtime.NewArrayWith(nestedFastObject(3))); !errors.Is(err, json.ErrMaxDepthExceeded) {
		t.Fatalf("encode beyond the limit returned %v", err)
	}
}

func TestFastObjectJSONStopsNativeCycles(t *testing.T) {
	for _, tc := range []struct {
		name      string
		threshold int
	}{
		{name: "shape", threshold: 0},
		{name: "dictionary", threshold: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			direct := data.NewShapeCache(8, tc.threshold).NewFastObject()
			direct.SetStringCached("a", runtime.True)
			direct.SetStringCached("self", direct)

			mixed := data.NewShapeCache(8, tc.threshold).NewFastObject()
			mixed.SetStringCached("a", runtime.True)
			mixed.SetStringCached("items", runtime.NewArrayWith(mixed))

			for _, object := range []*data.FastObject{direct, mixed} {
				if (object.Shape() == nil) != (tc.threshold == 1) {
					t.Fatal("fixture uses the wrong storage mode")
				}

				if _, err := ferretencoding.EncodeBytes(t.Context(), json.Default, object); !errors.Is(err, json.ErrCyclicValue) {
					t.Fatalf("cyclic encode returned %v", err)
				}

				if text := object.String(); text != "{}" {
					t.Fatalf("cyclic object text has %d bytes", len(text))
				}
			}
		})
	}
}
