package native

import (
	"bytes"
	"fmt"
	"maps"
	"math"
	"reflect"
	"slices"
	"time"

	"github.com/MontFerret/ferret/v2/test/spec/assert"
)

// Match compares the observation with an independently specified Go literal.
// Use nil for None, int64 for Int, float64 for Float, time.Time for DateTime,
// time.Duration for Duration, []any for Array, List for a buffered List and
// map[string]any for Object.
func (o Observation) Match(want any) error {
	if !o.valid {
		return fmt.Errorf("$: invalid native observation")
	}

	return compare(o.value, want, "$")
}

// Compare checks two detached observations using native type identity.
func (o Observation) Compare(want Observation) error {
	if !want.valid {
		return fmt.Errorf("$: invalid expected native observation")
	}

	return o.Match(want.value)
}

func compare(got, want any, path string) error {
	if value, ok := want.(time.Time); ok {
		want = describeTime(value)
	}

	if reflect.TypeOf(got) != reflect.TypeOf(want) {
		return fmt.Errorf("%s: expected %s, got %s", path, describe(want), describe(got))
	}

	var equal bool
	switch got := got.(type) {
	case []any:
		return compareIndexed(got, want.([]any), path, "Array")
	case List:
		return compareIndexed(got, want.(List), path, "List")
	case map[string]any:
		return compareObject(got, want.(map[string]any), path)
	case []byte:
		equal = bytes.Equal(got, want.([]byte))
	case float64:
		equal = math.Float64bits(got) == math.Float64bits(want.(float64))
	case int64:
		equal = assert.Equal(got, want) == nil
	default:
		// The remaining observed types are comparable, resource-free Go values.
		equal = got == want
	}

	if !equal {
		return fmt.Errorf("%s: expected %s, got %s", path, describe(want), describe(got))
	}

	return nil
}

func compareIndexed(got, want []any, path, kind string) error {
	if len(got) != len(want) {
		return fmt.Errorf("%s: expected %s length %d, got %d", path, kind, len(want), len(got))
	}

	for i, value := range got {
		if err := compare(value, want[i], indexPath(path, i)); err != nil {
			return err
		}
	}

	return nil
}

func compareObject(got, want map[string]any, path string) error {
	if len(want) >= maxNodes {
		return fmt.Errorf("%s: expected Object exceeds value limit %d", path, maxNodes)
	}

	for _, key := range slices.Sorted(maps.Keys(want)) {
		value, present := got[key]
		if !present {
			return fmt.Errorf("%s: missing Object property", propertyPath(path, key))
		}

		if err := compare(value, want[key], propertyPath(path, key)); err != nil {
			return err
		}
	}

	for _, key := range slices.Sorted(maps.Keys(got)) {
		if _, present := want[key]; !present {
			return fmt.Errorf("%s: unexpected Object property", propertyPath(path, key))
		}
	}

	return nil
}

func describeTime(value time.Time) dateTime {
	zone, offset := value.Zone()

	return dateTime{instant: value.UTC(), location: value.Location().String(), zone: zone, offset: offset}
}

func describe(value any) string {
	switch v := value.(type) {
	case nil:
		return "None"
	case bool:
		return fmt.Sprintf("Boolean(%t)", v)
	case int64:
		return fmt.Sprintf("Int(%d)", v)
	case float64:
		return fmt.Sprintf("Float(%g, bits %#016x)", v, math.Float64bits(v))
	case string:
		return "String(" + quotePreview(v) + ")"
	case []byte:
		return fmt.Sprintf("Binary(%s, %d bytes)", quotePreview(string(v[:min(len(v), 80)])), len(v))
	case []any:
		return fmt.Sprintf("Array(%d elements)", len(v))
	case List:
		return fmt.Sprintf("List(%d elements)", len(v))
	case map[string]any:
		return fmt.Sprintf("Object(%d properties)", len(v))
	case time.Duration:
		return fmt.Sprintf("Duration(%v)", v)
	case dateTime:
		return fmt.Sprintf("DateTime(%s, location %s, zone %s, offset %d)",
			v.instant.Format(time.RFC3339Nano), quotePreview(v.location), quotePreview(v.zone), v.offset)
	default:
		return fmt.Sprintf("unsupported literal %T", value)
	}
}

func indexPath(path string, index int) string {
	return fmt.Sprintf("%s[%d]", path, index)
}

func propertyPath(path, key string) string {
	return path + "[" + quotePreview(key) + "]"
}

func quotePreview(value string) string {
	const limit = 80
	if len(value) > limit {
		return fmt.Sprintf("%q…", value[:limit])
	}

	return fmt.Sprintf("%q", value)
}
