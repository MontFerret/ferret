//go:build !ownx1_i3

package workloads

import "context"

// callContext is the first parameter of a host function. On the baseline and
// on the prototypes it is a plain context.
type callContext = context.Context
