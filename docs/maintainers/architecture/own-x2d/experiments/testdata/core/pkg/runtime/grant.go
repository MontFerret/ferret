package runtime

import "github.com/MontFerret/ferret/v2/pkg/internal/lifetime"

// Grant is a copyable reference to one producer-issued release obligation.
type Grant = lifetime.Grant
