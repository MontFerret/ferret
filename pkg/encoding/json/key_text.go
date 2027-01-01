package json

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/MontFerret/ferret/v2/pkg/internal/jsonview"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

var _ jsonview.Operation = (*encodeState)(nil)

// Step samples cancellation between values.
func (state *encodeState) Step() error {
	return state.writer.Op.Step()
}

// Enter opens a container. Each successful call must be paired with Leave.
func (state *encodeState) Enter(container any) error {
	return state.nesting.enter(container)
}

// Leave closes the container opened last.
func (state *encodeState) Leave() {
	state.nesting.leave()
}

// KeyText returns the text that the key's String method would return. Native
// containers and VM values can lead back to themselves, so those are formatted
// within the operation. Other values format themselves.
func (state *encodeState) KeyText(ctx context.Context, key runtime.Value) (string, error) {
	switch v := key.(type) {
	case runtime.String:
		return string(v), nil
	case *runtime.Array, *runtime.Object, jsonview.Viewer:
		defer state.nesting.endKey(state.nesting.beginKey())

		var text strings.Builder
		if err := state.writeKeyText(ctx, &text, key); err != nil {
			return "", err
		}

		return text.String(), nil
	default:
		return key.String(), nil
	}
}

// Stopped reports whether err ends the operation, unlike a failure of one value.
func (state *encodeState) Stopped(err error) bool {
	return errors.Is(err, ErrCyclicValue) || errors.Is(err, ErrMaxDepthExceeded) || state.writer.Op.Check() != nil
}

func (state *encodeState) writeKeyText(ctx context.Context, text *strings.Builder, value runtime.Value) error {
	if err := state.Step(); err != nil {
		return err
	}

	switch v := value.(type) {
	case *runtime.Array:
		return state.writeArrayText(ctx, text, v)
	case *runtime.Object:
		return state.writeObjectText(ctx, text, v)
	case jsonview.Viewer:
		return state.writeViewText(ctx, text, v)
	default:
		state.writeElementText(text, value)

		return nil
	}
}

func (state *encodeState) writeArrayText(ctx context.Context, text *strings.Builder, value *runtime.Array) error {
	if err := state.nesting.enter(value); err != nil {
		return err
	}

	defer state.nesting.leave()

	text.WriteByte('[')

	err := value.ForEach(ctx, func(ctx context.Context, item runtime.Value, idx runtime.Int) (runtime.Boolean, error) {
		if idx > 0 {
			text.WriteByte(',')
		}

		return true, state.writeKeyText(ctx, text, item)
	})
	if err != nil {
		return err
	}

	text.WriteByte(']')

	return nil
}

func (state *encodeState) writeObjectText(ctx context.Context, text *strings.Builder, value *runtime.Object) error {
	if err := state.nesting.enter(value); err != nil {
		return err
	}

	defer state.nesting.leave()

	var names []string

	err := value.ForEach(ctx, func(_ context.Context, _, key runtime.Value) (runtime.Boolean, error) {
		names = append(names, key.String())

		return true, nil
	})
	if err != nil {
		return err
	}

	slices.Sort(names)
	text.WriteByte('{')

	for i, name := range names {
		if i > 0 {
			text.WriteByte(',')
		}

		state.writeElementText(text, runtime.String(name))
		text.WriteByte(':')

		item, err := value.Get(ctx, runtime.String(name))
		if err != nil {
			return err
		}

		if err := state.writeKeyText(ctx, text, item); err != nil {
			return err
		}
	}

	text.WriteByte('}')

	return nil
}

// writeViewText keeps the text that a VM value falls back to when it cannot be
// encoded, unless the failure ends the whole operation.
func (state *encodeState) writeViewText(ctx context.Context, text *strings.Builder, viewer jsonview.Viewer) error {
	var failure error

	standIn := viewer.JSONStandIn(func() ([]byte, error) {
		var out []byte
		out, failure = state.encodeApart(ctx, viewer)

		return out, failure
	})

	content := standIn.String()
	if failure != nil && state.Stopped(failure) {
		return failure
	}

	text.WriteString(content)

	return nil
}

// writeElementText writes a leaf as it appears in the text of a native array,
// which quotes strings and formats some types differently from their String.
func (*encodeState) writeElementText(text *strings.Builder, value runtime.Value) {
	element := runtime.NewArrayWith(value).String()
	text.WriteString(element[1 : len(element)-1])
}
