//go:build ownx1_explicit

package matrix

import (
	"io"
	"testing"
	"time"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

type sliceCloser []int

func (sliceCloser) Close() error { return nil }

// wrapCloser is a comparable struct type whose field can hold a value that
// is not comparable.
type wrapCloser struct {
	inner io.Closer
}

func (w wrapCloser) Close() error { return w.inner.Close() }

// TestIdentityReleaseHazard guards against a defect that the adversarial
// review found in an earlier version of the P2 prototype. Releasing by
// identity compares closers with ==. For a struct closer whose interface
// field holds a non-comparable value that comparison panics, and the panic
// left the scope locked. Identity release now declines closers that are not
// pointers.
func TestIdentityReleaseHazard(t *testing.T) {
	var scope runtime.Scope

	closer := wrapCloser{inner: sliceCloser{1}}

	if _, err := scope.Own(closer); err != nil {
		t.Fatal(err)
	}

	panicked := func() (p bool) {
		defer func() { p = recover() != nil }()

		_, _ = scope.ReleaseCloser(closer)

		return false
	}()

	unlocked := make(chan struct{})

	go func() {
		_ = scope.Len()

		close(unlocked)
	}()

	stuck := false

	select {
	case <-unlocked:
	case <-time.After(200 * time.Millisecond):
		stuck = true
	}

	t.Logf("#extra identity release of a struct closer with a non-comparable field: panicked=%v scope-left-locked=%v", panicked, stuck)

	if panicked || stuck {
		t.Fatal("identity release must decline a closer that == cannot compare safely")
	}
}
