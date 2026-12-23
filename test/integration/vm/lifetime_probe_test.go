package vm_test

import (
	"context"
	"os"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

// Keep only identities in the observer. Only the retained case saves views.
type (
	lifetimeProbe struct {
		live     map[int]bool
		releases []int
		starts   int
		peak     int
	}

	lifetimeFile struct {
		id     int
		closes int
	}
)

func (f *lifetimeFile) Close() error {
	f.closes++
	if f.closes != 1 {
		return os.ErrClosed
	}

	return nil
}

func (f *lifetimeFile) read() (runtime.Int, error) {
	if f.closes != 0 {
		return 0, os.ErrClosed
	}

	return 'A', nil
}

func (p *lifetimeProbe) open(context.Context) (*lifetimeFile, func() error, error) {
	p.starts++
	f := &lifetimeFile{id: p.starts}
	p.live[f.id] = true
	p.peak = max(p.peak, len(p.live))

	return f, func() error {
		delete(p.live, f.id)
		p.releases = append(p.releases, f.id)

		return f.Close()
	}, nil
}

func (p *lifetimeProbe) check(t *testing.T, opened, peak, live int, reverse bool) {
	t.Helper()

	if p.starts != opened || p.peak != peak || len(p.live) != live || len(p.releases) != opened-live {
		t.Fatalf("starts=%d peak=%d live=%v releases=%v, want opens=%d peak=%d live=%d",
			p.starts, p.peak, p.live, p.releases, opened, peak, live)
	}

	for id := 1; id <= live; id++ {
		if !p.live[id] {
			t.Fatalf("missing live backing %d", id)
		}
	}

	for i, id := range p.releases {
		want := i + 1
		if reverse {
			want = opened - i
		}

		if id != want {
			t.Fatalf("release %d = %d, want %d", i, id, want)
		}
	}
}
