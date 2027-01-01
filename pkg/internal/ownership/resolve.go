package ownership

import (
	"reflect"
)

// ResolveAcquisition returns the validated canonical state by value. Invalid
// resources yield a zero handle and confer no rollback authority.
func ResolveAcquisition(resource ManagedResource) Acquisition {
	return Acquisition{state: resolve(resource)}
}

// IsNil recognizes both a nil interface and a typed-nil view.
func IsNil(input any) bool {
	value := reflect.ValueOf(input)
	switch value.Kind() {
	case reflect.Invalid:
		return true
	case reflect.Chan, reflect.Func, reflect.Map, reflect.Pointer, reflect.Slice, reflect.UnsafePointer:
		return value.IsNil()
	default:
		return false
	}
}

// Resolve host accessors outside locks. Callers check the credential again
// at commit because an accessor can reenter or race with revocation.
func resolve(resource ManagedResource) *acquisitionState {
	if IsNil(resource) {
		return nil
	}

	handle := resource.Acquisition()
	id := handle.ResourceID()
	if id == 0 {
		return nil
	}

	// A malformed second accessor can overwrite the public handle itself.
	// Commit only the private state whose ID we actually validated.
	key := handle.state
	if resource.ResourceID() != id || handle.state != key {
		return nil
	}

	return key
}
