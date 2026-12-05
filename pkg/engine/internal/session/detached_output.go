package session

import (
	"context"

	"github.com/MontFerret/ferret/v2/pkg/encoding"
	encodingjson "github.com/MontFerret/ferret/v2/pkg/encoding/json"
	encodingmsgpack "github.com/MontFerret/ferret/v2/pkg/encoding/msgpack"
	"github.com/MontFerret/ferret/v2/pkg/internal/encodingownership"
	"github.com/MontFerret/ferret/v2/pkg/internal/materialization"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

// MaterializeDetached stages encoding for the explicit result handoff. Only
// isolated owners can enter this path until execution and cursor activation.
func MaterializeDetached(ctx context.Context, registry *encoding.Registry, contentType string, result *materialization.Result) (*encoding.Content, error) {
	// A nested conversion can inherit a legacy encoder's context. Its discovery
	// visitor belongs to that outer result. Hide it before issuing the capability.
	ctx = encodingownership.WithExplicitTraversal(ctx)
	var encodeErr error
	content, err := materialization.Materialize(ctx, result, func(call runtime.CallContext, value runtime.Value) (*encoding.Content, error) {
		codec, err := registry.Codec(contentType)
		if err != nil {
			return nil, err
		}
		enc := encoding.Encoder(codec)
		switch codec.(type) {
		case encodingjson.Codec, *encodingjson.Codec, encodingmsgpack.Codec, *encodingmsgpack.Codec:
		default:
			enc = codec.EncodeWith().Encoder()
		}
		output, err := encodeContent(call, codec, enc, value)
		encodeErr = err
		return output, nil
	})
	if err != nil {
		return content, err
	}
	return content, encodeErr
}
