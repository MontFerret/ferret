package json

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/encoding/internal/codecutil"
)

func TestCheckOutputSamplesBothPasses(t *testing.T) {
	const chunks = 4

	padding := strings.Repeat(" ", (chunks-1)*codecutil.ChunkSize)

	for _, tc := range []struct {
		name     string
		fragment string
		failAt   int
	}{
		// The opener count alone settles the first fragment.
		{name: "count", fragment: padding + "[]", failAt: chunks},
		{name: "scan", fragment: padding + "[[]]", failAt: 2 * chunks},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			state := nesting{limit: 1}

			err := state.checkOutput([]byte(tc.fragment), func() error {
				calls++
				if calls == tc.failAt {
					return context.Canceled
				}

				return nil
			})
			if !errors.Is(err, context.Canceled) {
				t.Fatalf("scan returned %v after %d checks", err, calls)
			}
		})
	}
}
