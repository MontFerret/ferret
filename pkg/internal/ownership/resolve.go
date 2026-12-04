package ownership

import "reflect"

// Resolve host accessors outside locks. Callers check the credential again
// at commit because an accessor can reenter or race with revocation.
func resolve(resource ManagedResource) (*acquisitionState, error) {
	if resource == nil {
		return nil, ErrInvalid
	}

	value := reflect.ValueOf(resource)
	switch value.Kind() {
	case reflect.Chan, reflect.Func, reflect.Map, reflect.Pointer, reflect.Slice:
		if value.IsNil() {
			return nil, ErrInvalid
		}
	}

	handle := resource.Acquisition()
	id := handle.ResourceID()
	if id == 0 {
		return nil, ErrInvalid
	}

	// A malformed second accessor can overwrite the public handle itself.
	// Commit only the private state whose ID we actually validated.
	key := handle.state
	if resource.ResourceID() != id || handle.state != key {
		return nil, ErrInvalid
	}

	return key, nil
}
