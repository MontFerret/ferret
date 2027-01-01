package json

import (
	"context"
	"encoding"
	"encoding/json"
	"reflect"
	"slices"

	"github.com/MontFerret/ferret/v2/pkg/internal/jsonview"
)

var (
	jsonMarshalerType = reflect.TypeFor[json.Marshaler]()
	textMarshalerType = reflect.TypeFor[encoding.TextMarshaler]()
)

type (
	// hostBinder keeps VM values in Go maps, slices and arrays on the active
	// traversal while the standard encoder writes everything around them. It
	// replaces each one with a stand-in of the same type, copying only the
	// containers that lead to it, so ordering and escaping stay those of
	// encoding/json.
	//
	// Structs and other pointers are left alone: whether the standard encoder visits
	// a field can depend on methods that would read a stand-in.
	hostBinder struct {
		ctx     context.Context
		state   *encodeState
		failure error
		base    int
	}

	// hostPath links the Go containers around a value, so that every stand-in can
	// keep its own path without copying it.
	hostPath struct {
		outer     *hostPath
		container hostContainer
	}
)

func (b *hostBinder) marshal(value any) ([]byte, error) {
	b.base = len(b.state.nesting.open)

	bound, changed, err := b.bind(reflect.ValueOf(value), nil)
	if err != nil {
		return nil, err
	}

	if changed {
		value = bound.Interface()
	}

	out, err := json.Marshal(value)
	if err != nil && b.failure != nil {
		// The standard encoder would wrap the failure again at every level.
		return nil, b.failure
	}

	_, limit := b.state.nesting.usage()

	return out, classifyDepthError(err, limit)
}

// bind returns a replacement for value if it is or contains a VM value.
func (b *hostBinder) bind(value reflect.Value, path *hostPath) (reflect.Value, bool, error) {
	if value.Kind() == reflect.Interface {
		value = value.Elem()
	}

	switch value.Kind() {
	case reflect.Pointer:
		standIn, ok := b.standIn(value, path)

		return standIn, ok, nil
	case reflect.Map, reflect.Slice, reflect.Array:
		if value.Len() == 0 || !b.reachable(value.Type().Elem().Kind()) || b.opaque(value) {
			return value, false, nil
		}
	default:
		return value, false, nil
	}

	container := hostContainer{size: value.Len()}
	if value.Kind() != reflect.Array {
		container.pointer = value.Pointer()
	}

	if err := b.state.nesting.enter(container); err != nil {
		return value, false, err
	}

	defer b.state.nesting.leave()

	path = &hostPath{outer: path, container: container}

	if value.Kind() == reflect.Map {
		return b.bindMap(value, path)
	}

	return b.bindList(value, path)
}

func (b *hostBinder) standIn(value reflect.Value, path *hostPath) (reflect.Value, bool) {
	viewer, ok := value.Interface().(jsonview.Viewer)
	if !ok || value.IsNil() {
		return value, false
	}

	// The standard encoder calls back after the containers around the value have
	// been left, so reopen them for its own traversal.
	standIn := reflect.ValueOf(viewer.JSONStandIn(func() ([]byte, error) {
		nesting := &b.state.nesting
		defer nesting.truncate(b.base)

		for outer := path; outer != nil; outer = outer.outer {
			nesting.open = append(nesting.open, outer.container)
		}

		slices.Reverse(nesting.open[b.base:])

		out, err := b.state.encodeApart(b.ctx, viewer)
		if err != nil && b.failure == nil {
			b.failure = err
		}

		return out, err
	}))

	// A type that merely embeds a VM value cannot be replaced by it.
	return standIn, standIn.Type() == value.Type()
}

// reachable reports whether elements of this kind can lead to a VM value.
func (*hostBinder) reachable(kind reflect.Kind) bool {
	switch kind {
	case reflect.Interface, reflect.Pointer, reflect.Map, reflect.Slice, reflect.Array:
		return true
	default:
		return false
	}
}

// opaque reports whether the standard encoder hands the value to its own method,
// which it also finds on the pointer to an addressable value.
func (*hostBinder) opaque(value reflect.Value) bool {
	typ := value.Type()
	if value.CanAddr() {
		typ = reflect.PointerTo(typ)
	}

	return typ.Implements(jsonMarshalerType) || typ.Implements(textMarshalerType)
}

func (b *hostBinder) bindMap(value reflect.Value, path *hostPath) (reflect.Value, bool, error) {
	clone, changed := value, false

	for entries := value.MapRange(); entries.Next(); {
		item, replaced, err := b.bind(entries.Value(), path)
		if err != nil {
			return value, false, err
		}

		if !replaced {
			continue
		}

		if !changed {
			changed = true
			clone = reflect.MakeMapWithSize(value.Type(), value.Len())

			for original := value.MapRange(); original.Next(); {
				clone.SetMapIndex(original.Key(), original.Value())
			}
		}

		clone.SetMapIndex(entries.Key(), item)
	}

	return clone, changed, nil
}

func (b *hostBinder) bindList(value reflect.Value, path *hostPath) (reflect.Value, bool, error) {
	clone, changed := value, false

	for i := range value.Len() {
		item, replaced, err := b.bind(value.Index(i), path)
		if err != nil {
			return value, false, err
		}

		if !replaced {
			continue
		}

		if !changed {
			changed = true
			clone = reflect.New(value.Type()).Elem()
			clone.Set(value)

			if value.Kind() == reflect.Slice {
				clone.Set(reflect.MakeSlice(value.Type(), value.Len(), value.Len()))
				reflect.Copy(clone, value)
			}
		}

		clone.Index(i).Set(item)
	}

	return clone, changed, nil
}
