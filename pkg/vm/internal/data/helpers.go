package data

import (
	"bytes"
	"context"
	"time"

	"github.com/MontFerret/ferret/v2/pkg/internal/jsonview"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

func Sleep(ctx context.Context, duration runtime.Duration) error {
	timer := time.NewTimer(time.Duration(duration))

	select {
	case <-ctx.Done():
		timer.Stop()
		return ctx.Err()
	case <-timer.C:
	}

	return nil
}

// Stringify converts a Value to a String. If the input is an Iterable, it concatenates
func Stringify(ctx context.Context, input runtime.Value) (string, error) {
	return stringifyWithin(ctx, nil, input)
}

// stringifyWithin is Stringify guarded by an encoding operation, if there is one.
func stringifyWithin(ctx context.Context, op jsonview.Operation, input runtime.Value) (string, error) {
	if input == nil {
		return "", nil
	}

	if op != nil {
		if err := op.Step(); err != nil {
			return "", err
		}
	}

	switch val := input.(type) {
	case runtime.Iterable:
		if op != nil {
			if err := op.Enter(val); err != nil {
				return "", err
			}

			defer op.Leave()
		}

		var b bytes.Buffer

		defer b.Reset()

		err := runtime.ForEach(ctx, val, func(ctx context.Context, value, key runtime.Value) (runtime.Boolean, error) {
			keyStr, err := stringifyWithin(ctx, op, key)

			if err != nil {
				return runtime.False, err
			}

			valStr, err := stringifyWithin(ctx, op, value)

			if err != nil {
				return runtime.False, err
			}

			b.WriteString(keyStr)
			b.Write([]byte(":"))
			b.WriteString(valStr)
			b.Write([]byte(";"))

			return runtime.True, nil
		})

		if err != nil {
			return "", err
		}

		return b.String(), nil
	default:
		return val.String(), nil
	}
}
