//go:build ownx2c_patched

package harness

import (
	"context"

	"github.com/MontFerret/ferret/v2/pkg/vm"
)

// Managed is one execution on the patched baseline VM. The VM itself begins,
// seals and hands off the execution context, so the embedder does nothing.
type Managed struct {
	// Raw is the VM's raw result, which now also owns the execution's duties.
	Raw *vm.Result

	// Err is the execution error.
	Err error
}

// RunManaged runs the program with the caller's context exactly as given.
func (m *Machine) RunManaged(parent context.Context) *Managed {
	raw, err := m.VM.Run(parent, m.Env)

	return &Managed{Raw: raw, Err: err}
}

// Root renders the raw root value, or the empty string.
func (r *Managed) Root() string {
	if r.Raw == nil {
		return ""
	}

	return r.Raw.Root().String()
}

// Close disposes the raw result.
func (r *Managed) Close() error {
	if r.Raw == nil {
		return nil
	}

	return r.Raw.Close()
}
