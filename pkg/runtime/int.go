package runtime

import (
	"context"
	"encoding/binary"
	"errors"
	"hash/fnv"
	"io"
	"strconv"

	"github.com/MontFerret/ferret/v2/pkg/internal/cleanup"
)

// Int is a signed 64-bit integer on every host architecture.
type Int int64

const (
	ZeroInt = Int(0)
)

// NewInt lifts a native integer, such as an index or length, into an Int.
func NewInt(input int) Int {
	return Int(int64(input))
}

// NewInt64 preserves a signed 64-bit value on every host architecture.
func NewInt64(input int64) Int {
	return Int(input)
}

func ParseInt(input any) (Int, error) {
	if IsNil(input) {
		return ZeroInt, nil
	}

	switch val := input.(type) {
	case int:
		return Int(val), nil
	case int64:
		return Int(val), nil
	case int32:
		return Int(val), nil
	case int16:
		return Int(val), nil
	case int8:
		return Int(val), nil
	case string:
		i, err := strconv.ParseInt(val, 10, 64)

		if err == nil {
			if i == 0 {
				return ZeroInt, nil
			}

			return Int(i), nil
		}

		return ZeroInt, err
	default:
		return ZeroInt, Error(ErrInvalidType, "expected 'int'")
	}
}

func ToInt(ctx context.Context, input Value) (_ Int, err error) {
	switch val := input.(type) {
	case Int:
		return val, nil
	case Float:
		return Int(val), nil
	case String:
		i, err := strconv.ParseInt(string(val), 10, 64)

		if err != nil {
			return ZeroInt, newConversionError(TypeInt, err)
		}

		return Int(i), nil
	case Boolean:
		if val {
			return Int(1), nil
		}

		return Int(0), nil
	case DateTime:
		dt := input.(DateTime)

		if dt.IsZero() {
			return ZeroInt, nil
		}

		return NewInt64(dt.Unix()), nil
	case List:
		cursor, openErr := OpenCursor(ctx, val)
		if openErr != nil {
			return ZeroInt, openErr
		}

		returned := false
		defer func() { cleanup.Settle(ctx, returned, &err, cursor.Close()) }()

		res, err := sumInts(ctx, cursor.Iterator())
		returned = true

		return res, err
	default:
		return ZeroInt, newConversionError(TypeInt, TypeErrorOf(input, TypeInt))
	}
}

// sumInts is the list branch of ToInt over an opened cursor.
func sumInts(ctx context.Context, iterator Iterator) (Int, error) {
	res := ZeroInt

	for {
		item, _, err := iterator.Next(ctx)
		if IsIteratorEOF(err) {
			break
		}

		// Exhaustion joined with a fault is terminal. Only a bare timeout
		// and isolated item failures keep the existing skip behavior.
		if errors.Is(err, io.EOF) {
			return ZeroInt, err
		}

		if errors.Is(err, ErrTimeout) {
			break
		}

		if err != nil {
			continue
		}

		i, err := ToInt(ctx, item)

		if err != nil {
			continue
		}

		res += i
	}

	return res, nil
}

func ToIntSafe(ctx context.Context, input Value) Int {
	result, err := ToInt(ctx, input)

	if err != nil {
		return ZeroInt
	}

	if result > 0 {
		return result
	}

	return ZeroInt
}

// ToIntDefault attempts to convert an arbitrary Value into an Int.
// If the conversion fails or if the resulting Int is not greater than zero, it returns the provided defaultValue.
// This function is useful for safely converting values to Int while providing a fallback option in case of errors or non-positive results.
func ToIntDefault(ctx context.Context, input Value, defaultValue Int) (Int, error) {
	result, err := ToInt(ctx, input)

	if err != nil {
		return defaultValue, err
	}

	if result > 0 {
		return result, nil
	}

	return defaultValue, nil
}

func (i Int) Type() Type {
	return TypeInt
}

func (i Int) String() string {
	return strconv.FormatInt(int64(i), 10)
}

func (i Int) Hash() uint64 {
	h := fnv.New64a()

	h.Write([]byte(TypeInt.Name()))

	bytes := make([]byte, 8)
	binary.LittleEndian.PutUint64(bytes, uint64(i))
	h.Write(bytes)

	return h.Sum64()
}

func (i Int) Copy() Value {
	return i
}

// Unwrap returns the integer as a Go int64 without narrowing the value.
func (i Int) Unwrap() any {
	return int64(i)
}
