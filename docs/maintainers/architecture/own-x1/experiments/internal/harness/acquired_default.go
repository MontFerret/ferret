//go:build !ownx1_explicit

package harness

import (
	"context"
	"io"
)

// Explicit reports whether acquisition sites register with the execution scope.
const Explicit = false

// acquired is a no-op: the unmodified runtime offers no acquisition-site
// registration, so resource discovery is left to whatever the VM infers.
func acquired(context.Context, io.Closer) {}

// lateAcquired is a no-op: without acquisition-site registration a goroutine
// that acquires after its call returned cannot learn that the run is over.
func lateAcquired(context.Context, io.Closer) {}
