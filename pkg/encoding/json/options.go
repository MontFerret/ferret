package json

import "github.com/MontFerret/ferret/v2/pkg/runtime"

const (
	// MaxDepthLimit is the highest nesting depth a codec can be configured with.
	// It is the nesting that encoding/json accepts, so the nesting of output within
	// any limit passes its validation. The rest of the output is not validated: raw
	// fragments and custom marshalers can supply invalid JSON.
	MaxDepthLimit = 10_000

	// DefaultMaxDepth is the nesting depth used by Default and the zero Codec.
	DefaultMaxDepth = MaxDepthLimit
)

// Option configures a codec during construction.
type Option func(*codecConfig) error

// WithMaxDepth limits how many arrays and objects can be open at once, for both
// encoding and decoding. Scalars have depth zero and an empty container has
// depth one. The limit must be between 1 and MaxDepthLimit.
func WithMaxDepth(depth int) Option {
	return func(config *codecConfig) error {
		if depth < 1 || depth > MaxDepthLimit {
			return runtime.Errorf(runtime.ErrInvalidArgument, "json max depth must be between 1 and %d, got %d", MaxDepthLimit, depth)
		}

		config.maxDepth = depth

		return nil
	}
}
