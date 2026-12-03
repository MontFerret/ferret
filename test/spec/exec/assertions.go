package exec

import (
	"encoding/json"
	"fmt"

	"github.com/MontFerret/ferret/v2/test/spec/assert"
)

var (
	shouldEqualEncodedJSON = assert.NewBinaryAssertion(equalEncodedJSON)
	ShouldBeRuntimeError   = assert.NewBinaryAssertion(IsRuntimeError)
)

// RawOutput delivers the serialized document as a string. Always parse that
// side as JSON, even when it contains malformed output from a host marshaler.
func equalEncodedJSON(actual, expected any) error {
	text, ok := actual.(string)
	if !ok {
		return fmt.Errorf("expected encoded JSON text, got %T", actual)
	}
	return assert.EqualJSON(json.RawMessage(text), expected)
}
