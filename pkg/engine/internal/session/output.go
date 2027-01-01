package session

import (
	"context"
	"errors"

	"github.com/MontFerret/ferret/v2/pkg/encoding"
	encodingjson "github.com/MontFerret/ferret/v2/pkg/encoding/json"
	encodingmsgpack "github.com/MontFerret/ferret/v2/pkg/encoding/msgpack"
	"github.com/MontFerret/ferret/v2/pkg/internal/encodingownership"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/vm"
)

// Materialize encodes a VM result and adopts resources discovered by the encoder.
// The caller remains responsible for closing the result, including on failure.
func Materialize(ctx context.Context, registry *encoding.Registry, contentType string, res *vm.Result) (*encoding.Content, error) {
	codec, err := registry.Codec(contentType)
	if err != nil {
		return nil, err
	}

	var encodeErr error
	content, materializeErr := vm.Materialize[*encoding.Content](res, func(value runtime.Value) (vm.Materialized[*encoding.Content], error) {
		adopter := outputValueAdopter{result: res}
		encodeCtx := encodingownership.WithValueAdopter(ctx, adopter.Adopt)
		enc := encoding.Encoder(codec)

		switch codec.(type) {
		case encodingjson.Codec, *encodingjson.Codec, encodingmsgpack.Codec, *encodingmsgpack.Codec:
			// Built-ins discover acquisitions before hooks and error checkpoints.
		default:
			// Preserve ownership-hook compatibility for custom codecs and decorators.
			enc = codec.EncodeWith().PreHook(func(_ context.Context, value runtime.Value) error {
				vm.TrackLegacy(res, value)

				return nil
			}).Encoder()
		}

		content, err := encodeContent(encodeCtx, codec, enc, value)
		encodeErr = err
		return vm.Materialized[*encoding.Content]{Value: content}, nil
	})

	if materializeErr != nil {
		return content, errors.Join(materializeErr, encodeErr)
	}

	return content, encodeErr
}

// encodeContent preserves a written prefix even when conversion fails. Terminal
// conversion discards its typed value on error, so callers carry the encoding
// error separately until they publish detached content.
func encodeContent(ctx context.Context, codec encoding.Codec, enc encoding.Encoder, value runtime.Value) (*encoding.Content, error) {
	data, err := encoding.EncodeBytes(ctx, enc, value)
	if err != nil && len(data) == 0 {
		return nil, err
	}
	metadata := encoding.Metadata{ContentType: codec.ContentType()}
	if err == nil {
		metadata.Length = int64(len(data))
		metadata.LengthKnown = true
	}
	return &encoding.Content{Metadata: metadata, Data: data}, err
}
