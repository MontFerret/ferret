package mem

import (
	"io"

	"github.com/MontFerret/ferret/v2/pkg/internal/ownership"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

type (
	// ResourceKey identifies a closer across the VM's ownership-tracking maps.
	ResourceKey = ownership.Identity

	// Untracked is implemented by internal VM scaffolding values that never
	// participate in resource ownership tracking even if they are produced by the
	// VM and shuffled through registers.
	Untracked interface {
		VMUntracked()
	}
)

// CanTrackValue cheaply rejects values that are known to never participate in
// direct VM ownership tracking. It is intentionally conservative: returning
// true only means the caller should fall back to the full interface checks in
// ResourceKeyOf.
func CanTrackValue(val runtime.Value) bool {
	if val == nil || val == runtime.None {
		return false
	}

	switch val.(type) {
	case runtime.Boolean, runtime.Int, runtime.Float, runtime.Duration, runtime.String, *runtime.Array, *runtime.Object:
		return false
	default:
		_, ok := val.(Untracked)

		return !ok
	}
}

// ResourceKeyOf derives the ownership key and associated closer from val.
// It preserves the original closer for cleanup. Untrackable values return
// (zero, nil, false).
func ResourceKeyOf(val runtime.Value) (ResourceKey, io.Closer, bool) {
	if !CanTrackValue(val) {
		return ResourceKey{}, nil, false
	}

	closer, ok := val.(io.Closer)
	if !ok || closer == nil {
		return ResourceKey{}, nil, false
	}

	key, ok := ownership.IdentityOf(closer)
	if !ok {
		return ResourceKey{}, nil, false
	}

	return key, closer, true
}
