package xqualification

import r "github.com/MontFerret/ferret/v2/pkg/runtime"

// The backing disappears on physical release. Reads cannot be inferred from an owner count.
type legacyFile struct {
	r.Value
	data     []byte
	attempts int
	fault    error
}

func (v *legacyFile) Close() error {
	v.attempts++
	v.data = nil
	return v.fault
}

func (v *legacyFile) read() string { return string(v.data) }
