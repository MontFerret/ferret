//go:build ownx1_i3

package workloads

import "github.com/MontFerret/ferret/v2/pkg/runtime"

// callContext is the first parameter of a host function. The contemporary
// revision changed it from a plain context to runtime.CallContext.
type callContext = runtime.CallContext
