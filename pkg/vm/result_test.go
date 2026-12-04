package vm

import (
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

type (
	legacyResultResource struct {
		*trackingCloser
		id uint64
	}

	managedResultAlias struct {
		runtime.ManagedResource
		closes *int
	}
)

func (r legacyResultResource) ResourceID() uint64 { return r.id }

func (r managedResultAlias) Close() error {
	*r.closes += 1

	return r.ManagedResource.Close()
}

func TestResultClosesMixedResourceIdentities(t *testing.T) {
	for _, order := range []string{"legacy-first", "managed-first"} {
		t.Run(order, func(t *testing.T) {
			var physical, firstWrapper, secondWrapper, independent int
			handle := runtime.NewAcquisition(func() error { physical++; return nil })
			copyOfHandle := *handle
			first := managedResultAlias{ManagedResource: handle, closes: &firstWrapper}
			alias := managedResultAlias{ManagedResource: &copyOfHandle, closes: &secondWrapper}
			legacy := legacyResultResource{trackingCloser: newTrackingCloser("legacy"), id: handle.ResourceID()}
			legacyAlias := legacyResultResource{trackingCloser: newTrackingCloser("legacy alias"), id: legacy.id}
			other := runtime.NewAcquisition(func() error { independent++; return nil })

			var result Result
			if order == "legacy-first" {
				result.AdoptCloser(legacy)
				result.AdoptCloser(first)
			} else {
				result.AdoptCloser(first)
				result.AdoptCloser(legacy)
			}

			result.AdoptCloser(alias)
			result.AdoptCloser(legacyAlias)
			result.AdoptCloser(other)

			if err := result.Close(); err != nil {
				t.Fatal(err)
			}

			if physical != 1 || firstWrapper != 1 || secondWrapper != 0 || independent != 1 ||
				legacy.closed != 1 || legacyAlias.closed != 0 {
				t.Fatalf("close counts: managed=%d wrappers=(%d,%d) independent=%d legacy=(%d,%d)",
					physical, firstWrapper, secondWrapper, independent, legacy.closed, legacyAlias.closed)
			}
		})
	}
}
