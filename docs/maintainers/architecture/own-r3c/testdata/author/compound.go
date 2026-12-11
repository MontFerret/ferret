package author

import (
	"context"

	host "github.com/MontFerret/ferret/v2/docs/maintainers/architecture/own-r3b/testdata/author"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

// Pair holds both new members privately until construction succeeds.
// An opaque sink may keep the published members even on error.
func Pair(first, second host.Factory, store func(runtime.Value) error) host.Outcome {
	return host.Outcome{Run: func(ctx context.Context, s host.Scope) (runtime.Value, error) {
		a, err := s.Open(first)
		if err != nil {
			return nil, err
		}

		b, err := s.Open(second)
		if err != nil {
			return nil, err
		}

		result := runtime.NewArrayWith(a.Value, b.Value)
		if err = s.Publish(a.Grant); err != nil {
			return nil, err
		}

		if err = s.Publish(b.Grant); err != nil {
			return nil, err
		}

		return result, store(result)
	}}
}
