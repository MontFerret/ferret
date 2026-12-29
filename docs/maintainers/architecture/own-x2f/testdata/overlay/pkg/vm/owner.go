package vm

import (
	"github.com/MontFerret/ferret/v2/pkg/internal/lifetime"
)

// WithResourceLimit selects a laboratory cap per VM, copied to each result.
func WithResourceLimit(n int) Option {
	return func(c *config) error {
		if n < 1 {
			return lifetime.ErrLimit
		}
		c.limit = n
		return nil
	}
}
