package assert_test

import (
	"errors"
	"fmt"
	"testing"

	"github.com/MontFerret/ferret/v2/test/spec/assert"
)

func TestErrorMatchers(t *testing.T) {
	target := errors.New("fault")
	wrapped := fmt.Errorf("host: %w", target)
	for _, tc := range []struct {
		actual   any
		expected any
		check    assert.Binary
		name     string
		match    bool
	}{
		{name: "identity", check: assert.ErrorIs, actual: target, expected: target, match: true},
		{name: "wrapped identity", check: assert.ErrorIs, actual: wrapped, expected: target, match: true},
		{name: "same wording", check: assert.ErrorIs, actual: wrapped, expected: errors.New("fault"), match: false},
		{name: "nil target", check: assert.ErrorIs, actual: wrapped, expected: nil, match: false},
		{name: "exact", check: assert.ErrorMessage, actual: wrapped, expected: "host: fault", match: true},
		{name: "substring", check: assert.ErrorMessage, actual: wrapped, expected: "fault", match: false},
		{name: "empty exact", check: assert.ErrorMessage, actual: errors.New(""), expected: "", match: true},
		{name: "empty mismatch", check: assert.ErrorMessage, actual: target, expected: "", match: false},
		{name: "no error", check: assert.ErrorMessage, actual: nil, expected: "", match: false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := tc.check(tc.actual, tc.expected); (err == nil) != tc.match {
				t.Fatalf("matcher returned %v; want match %t", err, tc.match)
			}
		})
	}
}
