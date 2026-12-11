package probes

import "go.starlark.net/starlark"

// Iterable and iterator are distinct so the probe can count which object the
// VM finishes on an abrupt loop exit.
type (
	iterable struct {
		label
		finished int
	}
	iterator struct {
		source *iterable
	}
)

func (v *iterable) Iterate() starlark.Iterator {
	return &iterator{source: v}
}

func (i *iterator) Next(out *starlark.Value) bool {
	*out = starlark.True

	return true
}

func (i *iterator) Done() {
	i.source.finished++
}
