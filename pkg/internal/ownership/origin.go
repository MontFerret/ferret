package ownership

import "context"

// AdmissionKey identifies the host binding and its optional cursor request
// projection. Direct and isolated calls mask both across context derivation.
type AdmissionKey uint8

const (
	HostAdmission AdmissionKey = iota
	CursorIsolation
)

// StandaloneBoundary marks a context type whose Value masks every AdmissionKey
// and the managed-origin marker. Embedding it lets a hot traversal classify the
// exact context type without a Value walk. It grants and removes nothing: a
// context derived from a marked one still answers through Value.
type StandaloneBoundary struct{}

func (StandaloneBoundary) standaloneBoundary() {}

type standaloneBoundary interface {
	standaloneBoundary()
}

// managedOrigin is the context key under which a Ferret-issued call context
// reports that it, and every Go context derived from it, descends from managed
// authority. The answer is a bare marker and never a permit: it lets an
// operation that lost its capability be refused instead of treated as a
// standalone Go call, and it cannot admit anything.
type managedOrigin struct{}

// IsManagedOriginKey reports whether a context Value lookup asks for the
// managed-origin marker. An issued call context answers it with true. A
// context that declares a standalone boundary answers it with nil.
func IsManagedOriginKey(key any) bool {
	_, ok := key.(managedOrigin)

	return ok
}

// DerivesFromManaged reports whether ctx descends from an issued call context
// with no standalone boundary in between. It grants no authority. A nil
// context has no origin.
func DerivesFromManaged(ctx context.Context) bool {
	return ctx != nil && ctx.Value(managedOrigin{}) == true
}
