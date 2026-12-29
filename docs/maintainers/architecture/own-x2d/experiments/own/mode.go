package own

import (
	"context"
	"os"
)

// Mode selects the exact-scope representation that consumers use around a
// traversal or a destination construction. It is a research switch read once
// from OWNX2D_SCOPE. Every mode is exact: attribution is always by the context
// a producer received. The modes differ only in where the scope's 48 bytes
// come from and in which consumers open a scope at all.
type Mode uint8

const (
	// ModeS3 is the candidate: the VM embeds the scope in the iterator
	// wrapper it already allocates, other consumers allocate it, and no
	// consumer opens a scope around a Ferret-owned collection type, whose
	// Iterate and New are statically known not to acquire.
	ModeS3 Mode = iota

	// ModeS2 is ModeS3 without the static skip.
	ModeS2

	// ModeS1 allocates the slim scope separately everywhere.
	ModeS1

	// ModeS0 is ModeS1 with the footprint of the OWN.X2c reference scope:
	// one 112-byte allocation holding the authority and an eager set.
	ModeS0

	// ModeOff opens no consumer scope. Acquisitions made in Iterate or New
	// are then publications. It is the in-binary control.
	ModeOff
)

var mode = parseMode(os.Getenv("OWNX2D_SCOPE"))

func parseMode(s string) Mode {
	switch s {
	case "s0":
		return ModeS0
	case "s1":
		return ModeS1
	case "s2":
		return ModeS2
	case "off":
		return ModeOff
	default:
		return ModeS3
	}
}

// ScopeMode returns the process-wide research mode.
func ScopeMode() Mode { return mode }

// Embeds reports whether the VM embeds scopes in existing state.
func (m Mode) Embeds() bool { return m == ModeS3 || m == ModeS2 }

// SkipsNative reports whether consumers skip Ferret-owned collection types.
func (m Mode) SkipsNative() bool { return m == ModeS3 }

// referenceScope has the size of the OWN.X2c exact scope, whose private set
// was allocated together with the authority. Only its footprint differs.
type referenceScope struct {
	scope Scope
	_     privateSet
}

// OpenOperationScope opens an allocation-backed scope in the representation
// the research mode selects. Consumers without state of their own to embed a
// Scope in use it around one traversal or one construction. It returns ctx and
// a nil Scope in ModeOff and on an unmanaged or expired context.
func OpenOperationScope(ctx context.Context) (context.Context, *Scope) {
	switch mode {
	case ModeOff:
		return ctx, nil
	case ModeS0:
		up := from(ctx)
		if up == nil || up.expired() {
			return ctx, nil
		}

		r := new(referenceScope)
		r.scope.c.parent = ctx
		r.scope.c.up = up
		r.scope.c.meta = newMeta(kindScope, 0)
		r.scope.c.state.Store(stateIdle)

		return &r.scope.c, &r.scope
	default:
		return OpenScope(ctx)
	}
}
