package mem

import (
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

type managedKeyValue struct {
	runtime.Value
	runtime.ManagedResource
}

func TestOwnedResourcesExtractManagedAlias(t *testing.T) {
	handle := runtime.NewAcquisition(func() error { return nil })
	copied := *handle
	managed := managedKeyValue{Value: sliceValueCloser{1}, ManagedResource: handle}
	alias := managedKeyValue{Value: sliceValueCloser{2}, ManagedResource: &copied}
	legacy := newUdResource(handle.ResourceID(), "legacy")

	var owned OwnedResources
	owned.Track(legacy)
	owned.Track(managed)
	if !owned.Extract(alias) || owned.Owns(managed) || !owned.Owns(legacy) {
		t.Fatal("extracting the managed alias must retire only its own acquisition")
	}
}

func BenchmarkResourceKeyOf(b *testing.B) {
	handle := runtime.NewAcquisition(func() error { return nil })
	for _, fixture := range []struct {
		value runtime.Value
		name  string
	}{
		{value: &managedKeyValue{Value: runtime.Int(1), ManagedResource: handle}, name: "managed"},
		{value: newUdResource(handle.ResourceID(), "legacy"), name: "legacy"},
		{value: newTestCloser("plain"), name: "plain"},
	} {
		b.Run(fixture.name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				if _, _, ok := ResourceKeyOf(fixture.value); !ok {
					b.Fatal("missing key")
				}
			}
		})
	}
}
