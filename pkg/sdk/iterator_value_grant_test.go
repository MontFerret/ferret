package sdk_test

import (
	"context"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/sdk"
)

var visitAll = func(context.Context, runtime.Value, runtime.Value) (runtime.Boolean, error) { return true, nil }

// The SDK wrappers declare their cursor grants: an IteratorValue lends the
// host's iterator, and an IterableValue forwards its target's declaration or
// lends an undeclared target's iterator. Neither wrapper closes a host iterator.
func TestSDKWrappersDeclareCursorGrants(t *testing.T) {
	values := []runtime.Value{runtime.NewString("a"), runtime.NewString("b")}

	t.Run("IteratorValue lends its target", func(t *testing.T) {
		cursor := &conversionIteratorValue{values: values}
		value := sdk.NewIteratorValue[runtime.Iterator](cursor)
		if _, ok := runtime.Iterable(value).(runtime.CursorProvider); !ok {
			t.Fatal("IteratorValue does not declare its grant")
		}

		if err := runtime.ForEach(t.Context(), value, visitAll); err != nil || cursor.closed || cursor.position != 2 {
			t.Fatalf("err=%v closed=%t position=%d", err, cursor.closed, cursor.position)
		}
	})

	t.Run("IterableValue forwards a fresh grant", func(t *testing.T) {
		fresh := &freshConversionSource{values: values}
		value := sdk.NewIterableValue[runtime.Iterable](fresh)
		if err := runtime.ForEach(t.Context(), value, visitAll); err != nil || fresh.opens != 1 || !fresh.cursor.closed {
			t.Fatalf("err=%v opens=%d closed=%t", err, fresh.opens, fresh.cursor != nil && fresh.cursor.closed)
		}
	})

	t.Run("IterableValue lends an undeclared target's iterator", func(t *testing.T) {
		target := &conversionIteratorValue{values: values}
		value := sdk.NewIterableValue[runtime.Iterable](target)
		if err := runtime.ForEach(t.Context(), value, visitAll); err != nil || target.closed {
			t.Fatalf("err=%v closed=%t", err, target.closed)
		}
	})
}
