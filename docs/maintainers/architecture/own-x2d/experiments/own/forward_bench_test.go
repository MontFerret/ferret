package own

import (
	"context"
	"sync/atomic"
	"testing"
)

// promoted has the layout of the authority with the Go parent embedded, so
// that Deadline, Done and Err are promoted interface methods. It is the form
// the prototype used first, kept here as the reference for the cost that the
// written-out forwarding methods remove.
type promoted struct {
	context.Context
	up    *promoted
	acct  atomic.Pointer[account]
	set   atomic.Pointer[privateSet]
	state atomic.Uint32
	meta  uint32
}

type forwardKey struct{}

var errSink error

// BenchmarkContextForwarding measures one Err call through each kind of
// context a native function may receive. A native that bounds its work calls
// Err on every operation, so this cost recurs per call.
func BenchmarkContextForwarding(b *testing.B) {
	parent := context.Background()
	managed, exec := Begin(parent)

	defer exec.Abort()

	scoped, scope := OpenScope(managed)

	defer scope.End()

	for _, c := range []struct {
		name string
		ctx  context.Context
	}{
		{"parent", parent},
		{"authority", managed},
		{"scope-in-authority", scoped},
		{"promoted-reference", &promoted{Context: parent}},
		{"stdlib-WithValue", context.WithValue(parent, forwardKey{}, 1)},
	} {
		b.Run(c.name, func(b *testing.B) {
			ctx := c.ctx

			for i := 0; i < b.N; i++ {
				errSink = ctx.Err()
			}
		})
	}
}
