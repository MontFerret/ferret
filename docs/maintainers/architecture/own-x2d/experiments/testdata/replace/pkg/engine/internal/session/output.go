package session

import (
	"context"
	"github.com/MontFerret/ferret/v2/pkg/encoding"
	encodingjson "github.com/MontFerret/ferret/v2/pkg/encoding/json"
	encodingmsgpack "github.com/MontFerret/ferret/v2/pkg/encoding/msgpack"
	"github.com/MontFerret/ferret/v2/pkg/internal/lifetime"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/vm"
)

func Materialize(ctx context.Context, registry *encoding.Registry, contentType string, res *vm.Result) (*encoding.Content, error) {
	codec, err := registry.Codec(contentType)
	if err != nil {
		return nil, err
	}
	var encodeErr error
	out, err := vm.MaterializeContext(ctx, res, func(ctx context.Context, value runtime.Value) (*encoding.Content, error) {
		enc := encoding.Encoder(codec)
		switch codec.(type) {
		case encodingjson.Codec, *encodingjson.Codec, encodingmsgpack.Codec, *encodingmsgpack.Codec:
		default:
			enc = codec.EncodeWith().Encoder()
		}
		data, e := encoding.EncodeBytes(ctx, enc, value)
		encodeErr = e
		if e != nil && len(data) == 0 {
			return nil, nil
		}
		meta := encoding.Metadata{ContentType: codec.ContentType()}
		if e == nil {
			meta.Length = int64(len(data))
			meta.LengthKnown = true
		}
		return &encoding.Content{Data: data, Metadata: meta}, nil
	})
	return out, lifetime.Join(err, encodeErr)
}
