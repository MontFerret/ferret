package encoding

import (
	"context"
	"errors"
	"strings"

	ferretencoding "github.com/MontFerret/ferret/v2/pkg/encoding"
	encodingjson "github.com/MontFerret/ferret/v2/pkg/encoding/json"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

// json_parse returns a value described by the JSON-encoded input string.
// @param str {String} The string to parse as JSON.
// @return {Any} Parsed value.
func JSONParse(ctx runtime.CallContext, arg runtime.Value) (runtime.Value, error) {
	text, err := runtime.CastArg[runtime.String](arg, 0)
	if err != nil {
		return runtime.None, err
	}

	codec, err := jsonCodecFrom(ctx)
	if err != nil {
		return runtime.None, err
	}

	out, err := codec.Decode(ctx, strings.NewReader(string(text)))
	if err != nil {
		return runtime.EmptyString, err
	}

	return out, nil
}

// json_stringify returns a JSON string representation of the input value.
// @param str {Any} The input value to serialize.
// @return {String} JSON string.
func JSONStringify(ctx runtime.CallContext, arg runtime.Value) (runtime.Value, error) {
	codec, err := jsonCodecFrom(ctx)
	if err != nil {
		return runtime.EmptyString, err
	}

	out, err := ferretencoding.EncodeBytes(ctx, codec, arg)
	if err != nil {
		return runtime.EmptyString, err
	}

	return runtime.NewString(string(out)), nil
}

// jsonCodecFrom honors the host's JSON codec and its limits. Only a context
// without a registry, as in direct Go calls, selects the default codec.
func jsonCodecFrom(ctx context.Context) (ferretencoding.Codec, error) {
	codec, err := ferretencoding.CodecFrom(ctx, encodingjson.ContentType)
	if errors.Is(err, ferretencoding.ErrRegistryNotFound) {
		return encodingjson.Default, nil
	}

	return codec, err
}
