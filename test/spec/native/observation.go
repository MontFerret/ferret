// Package native records detached values for Ferret's semantic specifications.
package native

import (
	"context"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

const (
	maxDepth = 32
	maxNodes = 4096
	maxBytes = 1 << 20
)

type (
	// Observation is a detached native result. Its zero value is invalid.
	Observation struct {
		value any
		valid bool
	}

	// List is the literal form of a native buffered List, such as a FOR result.
	// Use []any for an Array literal.
	List []any

	dateTime struct {
		instant  time.Time
		location string
		zone     string
		offset   int
	}

	capture struct {
		ctx    context.Context
		active map[runtime.Value]bool
		nodes  int
		bytes  int
	}

	nativeObject interface {
		runtime.Value
		Length(context.Context) (runtime.Int, error)
		ForEach(context.Context, runtime.KeyReadablePredicate) error
		DebugFieldsPageable() bool
	}

	bufferedList interface {
		BufferedLength() int
		BufferedAt(context.Context, runtime.Int) (runtime.Value, bool, error)
	}
)

// Capture reads value while it is valid and copies its observable data.
// Capture uses concrete native types and does not take ownership of value.
func Capture(ctx context.Context, value runtime.Value) (Observation, error) {
	c := capture{ctx: ctx, active: make(map[runtime.Value]bool), nodes: maxNodes, bytes: maxBytes}
	data, err := c.visit(value, "$", 0)
	if err != nil {
		return Observation{}, err
	}

	return Observation{value: data, valid: true}, nil
}

func (c *capture) visit(value runtime.Value, path string, depth int) (any, error) {
	if depth > maxDepth {
		return nil, fmt.Errorf("%s: exceeds depth limit %d", path, maxDepth)
	}

	if c.nodes == 0 {
		return nil, fmt.Errorf("%s: exceeds value limit %d", path, maxNodes)
	}

	c.nodes--

	if value == runtime.None {
		return nil, nil
	}

	switch value := value.(type) {
	case runtime.Boolean:
		return bool(value), nil
	case runtime.Int:
		return int64(value), nil
	case runtime.Float:
		return float64(value), nil
	case runtime.String:
		if err := c.charge(len(value), path); err != nil {
			return nil, err
		}

		return strings.Clone(string(value)), nil
	case runtime.Binary:
		if err := c.charge(len(value), path); err != nil {
			return nil, err
		}

		return slices.Clone([]byte(value)), nil
	case runtime.Duration:
		return time.Duration(value), nil
	case runtime.DateTime:
		observed := describeTime(value.Time)
		if err := c.charge(len(observed.location), path); err != nil {
			return nil, err
		}

		if err := c.charge(len(observed.zone), path); err != nil {
			return nil, err
		}

		observed.location = strings.Clone(observed.location)
		observed.zone = strings.Clone(observed.zone)

		return observed, nil
	case *runtime.Array:
		if value != nil {
			// Length comes from the native slice length and always fits int.
			size, _ := value.Length(c.ctx)

			return c.indexed(value, int(size), value.LookupAt, path, depth)
		}
	case *runtime.Object:
		if value != nil {
			return c.object(value, path, depth)
		}
	default:
		switch vmCollection(value) {
		case "FastObject":
			return c.object(value.(nativeObject), path, depth)
		case "DataSet":
			list := value.(bufferedList)
			items, err := c.indexed(value, list.BufferedLength(), list.BufferedAt, path, depth)

			return List(items), err
		}
	}

	return nil, fmt.Errorf("%s: unsupported native value %T", path, value)
}

func (c *capture) charge(size int, path string) error {
	if size > c.bytes {
		return fmt.Errorf("%s: exceeds data limit %d bytes", path, maxBytes)
	}

	c.bytes -= size

	return nil
}

func (c *capture) indexed(value runtime.Value, size int, at func(context.Context, runtime.Int) (runtime.Value, bool, error), path string, depth int) ([]any, error) {
	if c.active[value] {
		return nil, fmt.Errorf("%s: cyclic native indexed collection", path)
	}

	if size < 0 {
		return nil, fmt.Errorf("%s: native List has no Array buffer", path)
	}

	if size > c.nodes {
		return nil, fmt.Errorf("%s: exceeds value limit %d", path, maxNodes)
	}

	c.active[value] = true
	defer delete(c.active, value)
	items := make([]any, size)
	for i := range items {
		memberPath := indexPath(path, i)
		item, present, err := at(c.ctx, runtime.Int(i))
		if err != nil {
			return nil, fmt.Errorf("%s: read member: %w", memberPath, err)
		}

		if !present {
			return nil, fmt.Errorf("%s: missing native collection member", memberPath)
		}

		observed, err := c.visit(item, memberPath, depth+1)
		if err != nil {
			return nil, err
		}

		items[i] = observed
	}

	return items, nil
}

func (c *capture) object(value nativeObject, path string, depth int) (map[string]any, error) {
	if c.active[value] {
		return nil, fmt.Errorf("%s: cyclic native Object", path)
	}

	c.active[value] = true
	defer delete(c.active, value)
	size, err := value.Length(c.ctx)
	if err != nil {
		return nil, fmt.Errorf("%s: read Object length: %w", path, err)
	}

	if size > runtime.Int(c.nodes) {
		return nil, fmt.Errorf("%s: exceeds value limit %d", path, maxNodes)
	}

	if size == 0 {
		return map[string]any{}, nil
	}

	// A small live count can hide a sparse shape or a large backing map.
	if !value.DebugFieldsPageable() {
		return nil, fmt.Errorf("%s: Object backing exceeds native inspection bounds", path)
	}

	fields := make(map[string]runtime.Value, int(size))
	err = value.ForEach(c.ctx, func(_ context.Context, item, key runtime.Value) (runtime.Boolean, error) {
		name := string(key.(runtime.String))
		if err := c.charge(len(name), path); err != nil {
			return false, err
		}

		fields[strings.Clone(name)] = item

		return true, nil
	})
	if err != nil {
		return nil, err
	}

	properties := make(map[string]any, len(fields))
	for _, name := range slices.Sorted(maps.Keys(fields)) {
		observed, err := c.visit(fields[name], propertyPath(path, name), depth+1)
		if err != nil {
			return nil, err
		}

		properties[name] = observed
	}

	return properties, nil
}

// FQL object literals and loop results can use VM-internal storage. Check its
// concrete Go identity before using the native traversal methods. Host objects
// can implement the same interfaces or embed a collection.
func vmCollection(value runtime.Value) string {
	typ := reflect.TypeOf(value)
	if typ == nil || typ.Kind() != reflect.Pointer {
		return ""
	}

	elem := typ.Elem()
	if elem.PkgPath() != "github.com/MontFerret/ferret/v2/pkg/vm/internal/data" || reflect.ValueOf(value).IsNil() {
		return ""
	}

	return elem.Name()
}
