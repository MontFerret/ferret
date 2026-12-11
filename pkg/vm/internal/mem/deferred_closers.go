package mem

import (
	"io"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

// DeferredClosers tracks discarded direct closers until a result or failed run
// drains them.
type DeferredClosers struct {
	set CloserSet
}

func (d *DeferredClosers) Add(val runtime.Value) {
	closer, ok := val.(io.Closer)
	if !ok {
		return
	}

	d.AddCloser(closer)
}

func (d *DeferredClosers) AddCloser(closer io.Closer) {
	d.set.Add(closer)
}

// AddResolved defers a closer under the identity its owner already resolved.
func (d *DeferredClosers) AddResolved(key ResourceKey, closer io.Closer) {
	d.set.AddResolved(key, closer)
}

// CopyTo adds every deferred closer to dst under its recorded key and leaves
// d unchanged. It reads no identity.
func (d *DeferredClosers) CopyTo(dst *CloserSet) {
	dst.Absorb(&d.set)
}

func (d *DeferredClosers) Merge(other *DeferredClosers) {
	if other == nil {
		return
	}

	d.set.Merge(&other.set)
}

func (d *DeferredClosers) CloseAll() error {
	return d.set.CloseAll()
}

// CloseEach is CloseAll with an observer called after each attempt.
func (d *DeferredClosers) CloseEach(after func(io.Closer)) error {
	return d.set.CloseEach(after)
}

func (d *DeferredClosers) ForEach(fn func(io.Closer)) {
	d.set.ForEach(fn)
}

func (d *DeferredClosers) Reset() {
	d.set.Reset()
}

func (d *DeferredClosers) Empty() bool {
	return d.set.Len() == 0
}
