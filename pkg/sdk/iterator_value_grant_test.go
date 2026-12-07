package sdk_test

import (
	"context"
	"errors"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/sdk"
)

var visitAll = func(context.Context, runtime.Value, runtime.Value) (runtime.Boolean, error) { return true, nil }

// The SDK wrappers declare their cursor grants: an IteratorValue lends the
// host's iterator, and an IterableValue forwards its target's declaration. A
// wrapper around an undeclared target stays undeclared, so every traversal
// treats the target exactly as it would without the wrapper.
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

	t.Run("IterableValue forwards a borrowed grant", func(t *testing.T) {
		target := &conversionIteratorValue{values: values}
		value := sdk.NewIterableValue[runtime.Iterable](declaredConversionIteratorValue{target})
		if _, declared := runtime.CursorProviderOf(value); !declared {
			t.Fatal("wrapper of a declared target is undeclared")
		}

		if err := runtime.ForEach(t.Context(), value, visitAll); err != nil || target.closed || target.position != 2 {
			t.Fatalf("err=%v closed=%t position=%d", err, target.closed, target.position)
		}
	})

	t.Run("IterableValue keeps an undeclared target undeclared", func(t *testing.T) {
		target := &undeclaredConversionSource{values: values}
		value := sdk.NewIterableValue[runtime.Iterable](target)
		if _, ok := runtime.Iterable(value).(runtime.CursorForwarder); !ok {
			t.Fatal("IterableValue is not a CursorForwarder")
		}

		if _, declared := runtime.CursorProviderOf(value); declared {
			t.Fatal("wrapper of an undeclared target is declared")
		}

		if _, err := value.CursorGrant(t.Context()); !errors.Is(err, runtime.ErrInvalidOperation) || target.opens != 0 {
			t.Fatalf("CursorGrant err=%v opens=%d; resolving must not open the target", err, target.opens)
		}

		// ForEach keeps the alpha rule for the target's distinct cursor until 2.7e.
		if err := runtime.ForEach(t.Context(), value, visitAll); err != nil || target.opens != 1 || !target.cursor.closed {
			t.Fatalf("ForEach err=%v opens=%d closed=%t, want one release", err, target.opens, target.cursor.closed)
		}

		// The conversions still treat an undeclared result as a loan.
		list, err := runtime.ToList(t.Context(), value)
		if err != nil || target.opens != 2 || target.cursor.closed {
			t.Fatalf("ToList err=%v opens=%d closed=%t, want a loan", err, target.opens, target.cursor.closed)
		}

		if length, err := list.Length(t.Context()); err != nil || length != 2 {
			t.Fatalf("ToList length=%d err=%v", length, err)
		}
	})

	t.Run("IterableValue does not change a self-returning target", func(t *testing.T) {
		closed := map[bool]bool{}
		for _, wrapped := range []bool{false, true} {
			target := &conversionIteratorValue{values: values}
			var source runtime.Iterable = target
			if wrapped {
				source = sdk.NewIterableValue[runtime.Iterable](target)
			}

			if err := runtime.ForEach(t.Context(), source, visitAll); err != nil {
				t.Fatal(err)
			}

			closed[wrapped] = target.closed
		}

		if closed[true] != closed[false] {
			t.Fatalf("wrapped closed=%t, unwrapped closed=%t; wrapping changed the traversal", closed[true], closed[false])
		}
	})
}
