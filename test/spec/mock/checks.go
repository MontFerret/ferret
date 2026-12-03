package mock

import (
	"fmt"

	"github.com/MontFerret/ferret/v2/test/spec/assert"
)

func ObservableReturnOneAndReads(obs *Observable, expectedReads int32) assert.Unary {
	return func(actual any) error {
		if err := assert.Equal(actual, 1); err != nil {
			return fmt.Errorf("return value: %w", err)
		}

		if reads := obs.ReadCount(); reads != expectedReads {
			return fmt.Errorf("expected %d reads, got %d", expectedReads, reads)
		}

		return nil
	}
}
