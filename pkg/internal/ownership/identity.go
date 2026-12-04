package ownership

import (
	"io"
	"reflect"
)

// Identity is a comparable key for the legacy VM and codec borrow checks.
// A reference is either a canonical acquisition state or a comparable plain
// closer. ID-only resources occupy the separate numeric field.
type Identity struct {
	reference any
	legacyID  uint64
}

// IdentityOf observes identity without acquiring or transferring a resource.
func IdentityOf(closer io.Closer) (Identity, bool) {
	switch resource := closer.(type) {
	case nil:
		return Identity{}, false
	case ManagedResource:
		state, err := resolve(resource)
		if err != nil {
			return Identity{}, false
		}

		return Identity{reference: state}, true
	case interface{ ResourceID() uint64 }:
		return Identity{legacyID: resource.ResourceID()}, true
	}

	value := reflect.ValueOf(closer)
	if value.Kind() != reflect.Pointer && !value.Comparable() {
		return Identity{}, false
	}

	return Identity{reference: closer}, true
}
