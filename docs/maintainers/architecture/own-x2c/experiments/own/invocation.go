package own

import "context"

// This file holds the candidate C controls: strict per-invocation revocation
// behind a standard context. Both forms cost something on every call by
// construction. They exist to be measured against candidates A and B.

type (
	// Invocation ends one per-call authority.
	Invocation struct {
		c *authority
	}

	// Arena hands out single-use invocation authorities from chunks (C2). A
	// record is never reused, so a stale reference cannot revive. A retained
	// record pins its whole chunk.
	Arena struct {
		up    *authority
		chunk []authority
		next  int
	}
)

// ArenaChunk is the number of invocation records allocated together.
const ArenaChunk = 64

// WithInvocation derives a fresh authority for one call (C1). Acquisitions go
// where the enclosing authority would put them; after End they are refused.
func WithInvocation(ctx context.Context) (context.Context, Invocation) {
	up := from(ctx)
	if up == nil {
		return ctx, Invocation{}
	}

	c := &authority{Context: ctx, up: up, priv: up.priv, meta: newMeta(kindInvocation, 0, false)}

	return c, Invocation{c: c}
}

// End revokes the invocation's authority.
func (i Invocation) End() {
	if i.c != nil {
		i.c.state.Store(stateSealed)
	}
}

// NewArena prepares single-use invocation records under the authority carried
// by ctx. It returns nil for an unmanaged context.
func NewArena(ctx context.Context) *Arena {
	up := from(ctx)
	if up == nil {
		return nil
	}

	return &Arena{up: up}
}

// Next returns the context and handle of the next invocation.
func (ar *Arena) Next(ctx context.Context) (context.Context, Invocation) {
	if ar.next == len(ar.chunk) {
		ar.chunk = make([]authority, ArenaChunk)
		ar.next = 0
	}

	c := &ar.chunk[ar.next]
	ar.next++
	c.Context = ctx
	c.up = ar.up
	c.priv = ar.up.priv
	c.meta = newMeta(kindInvocation, 0, false)

	return c, Invocation{c: c}
}
