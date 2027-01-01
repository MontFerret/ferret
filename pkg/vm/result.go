package vm

import (
	"io"

	"github.com/MontFerret/ferret/v2/pkg/internal/materialization"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/vm/internal/mem"
)

// Result lends a run's root until Close. WithResourceLimit detaches all
// accepted acquisitions, including ones unreachable from the root.
// Serialize access to borrowed values and close after the last use.
type Result struct {
	root         runtime.Value
	managed      materialization.Result
	set          mem.CloserSet
	closed       bool
	materialized bool
}

// Root returns the raw runtime value while the result is open. It is intended
// for low-level inspection; once the Result is closed, Root returns
// runtime.None.
func (r *Result) Root() runtime.Value {
	if r == nil || r.closed {
		return runtime.None
	}

	if r.managed.Bound() {
		return r.managed.Root()
	}

	return r.root
}

// Close invalidates Root before the first attempt. Close during managed
// conversion or transfer returns a busy error and leaves the result open.
func (r *Result) Close() error {
	if r == nil || r.closed {
		return nil
	}

	if r.managed.Bound() {
		return r.managed.Close()
	}

	r.closed = true
	r.root = runtime.None

	if r.set.Len() == 0 {
		return nil
	}

	return r.set.CloseResult()
}

func newResult(root runtime.Value) *Result {
	return &Result{
		root: normalizeValue(root),
	}
}

func (r *Result) reset(root runtime.Value) {
	r.root = normalizeValue(root)
	r.set.Reset()
	r.managed = materialization.Result{}
	r.closed = false
	r.materialized = false
}

func (r *Result) adoptOwned(owned *mem.OwnedResources) {
	if owned == nil || owned.Empty() {
		return
	}

	owned.ForEach(func(closer io.Closer) {
		r.set.Add(closer)
	})
}

func (r *Result) adoptDeferred(deferred *mem.DeferredClosers) {
	if deferred == nil || deferred.Empty() {
		return
	}

	deferred.ForEach(func(closer io.Closer) {
		r.set.Add(closer)
	})
}
