// Only F and X include these workloads. Neither the X no-scopes control nor
// the legacy baseline can give a matched physical lifetime on this route.
package measure

import (
	"context"
	"errors"
	"io"
	"testing"

	r "github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/sdk"
	"github.com/MontFerret/ferret/v2/pkg/stdlib/collections"
)

type (
	lease       struct{ live bool }
	sourceTable struct {
		eager bool
		n     int
	}
	cursor struct {
		saved  context.Context
		left   int
		opened *lease
	}
	external struct {
		*r.Array
		fail    bool
		i       int
		scratch sdk.Grant
		backing *lease
	}
)

var errInjected = errors.New("failed after second mutation")

func (p *lease) release() error {
	if !p.live {
		panic("duplicate physical release")
	}
	p.live = false
	if audit {
		observed.Releases++
		observed.Live--
	}
	return nil
}

func (s sourceTable) Iterate(ctx context.Context) (r.Iterator, error) {
	if audit {
		observed.Iterations++
	}
	it := &cursor{saved: ctx, left: s.n}
	if s.eager {
		p, _, err := private(ctx)
		if err != nil {
			return nil, err
		}
		it.opened = p
	}
	return it, nil
}

func (c *cursor) Next(request context.Context) (r.Value, r.Value, error) {
	if audit {
		observed.Nexts++
	}
	if c.left == 0 {
		return r.None, r.None, io.EOF
	}
	if c.opened == nil {
		p, err := lazy(c.saved, request)
		if err != nil {
			return nil, nil, err
		}
		c.opened = p
	}
	if !c.opened.live {
		panic("read after release")
	}
	c.left--
	if audit {
		observed.Reads++
	}
	return r.Int(c.left), r.Int(c.left), nil
}

func (s *external) New(ctx context.Context) (r.List, error) {
	if audit {
		observed.News++
	}
	_, scratch, err := private(ctx)
	if err != nil {
		return nil, err
	}
	backing, err := destination(ctx)
	if err != nil {
		return nil, err
	}
	return &external{Array: r.NewArray(2), fail: s.fail, scratch: scratch, backing: backing}, nil
}

func (s *external) At(ctx context.Context, i r.Int) (r.Value, error) {
	if audit && s.backing == nil {
		observed.Reads++
	}
	return s.Array.At(ctx, i)
}

func (s *external) Append(ctx context.Context, v r.Value) error {
	if !s.backing.live {
		panic("write after release")
	}
	if err := s.Array.Append(ctx, v); err != nil {
		return err
	}
	if audit {
		observed.Mutations++
	}
	s.i++
	if s.i < 2 {
		return nil
	}
	if s.fail {
		return errInjected
	}
	if bulkCommit {
		// F-S3 promotes everything. End scratch on the final successful
		// append so it cannot be retained accidentally with the backing.
		return releaseScratch(ctx, s.scratch)
	}
	return nil
}

func BenchmarkCursor(b *testing.B) {
	for _, item := range []struct {
		name        string
		eager, stop bool
		n           int
		want        counts
	}{
		{"eagerFirst", true, true, 8, counts{Iterations: 1, Nexts: 1, Reads: 1, Starts: 1, Opens: 1, Peak: 1, Releases: 1}},
		{"never", false, false, 0, counts{Iterations: 1, Nexts: 1}},
		{"lazyFirst", false, true, 8, counts{Iterations: 1, Nexts: 1, Reads: 1, Starts: 1, Opens: 1, Peak: 1, Releases: 1}},
		{"lazy8", false, false, 8, counts{Iterations: 1, Nexts: 9, Reads: 8, Starts: 1, Opens: 1, Peak: 1, Releases: 1}},
		{"lazy128", false, false, 128, counts{Iterations: 1, Nexts: 129, Reads: 128, Starts: 1, Opens: 1, Peak: 1, Releases: 1}},
	} {
		b.Run(item.name, func(b *testing.B) {
			ctx, end := standalone()
			defer func() { check(end()) }()
			var src r.Iterable = sourceTable{item.eager, item.n}
			yield := func(context.Context, r.Value, r.Value) (r.Boolean, error) { return r.Boolean(!item.stop), nil }
			b.ReportAllocs()
			for b.Loop() {
				if audit {
					observed = counts{}
				}
				check(r.ForEach(ctx, src, yield))
				if audit {
					verify(b, item.want)
				}
			}
		})
	}
}

func BenchmarkDestination(b *testing.B) {
	for _, name := range []string{"success", "failure"} {
		b.Run(name, func(b *testing.B) {
			src := &external{Array: r.NewArrayWith(r.Int(1), r.Int(2)), fail: name == "failure"}
			b.ReportAllocs()
			for b.Loop() {
				if audit {
					observed = counts{}
				}
				ctx, end := standalone()
				v, err := collections.Reverse(ctx, src)
				if src.fail {
					if !errors.Is(err, errInjected) {
						b.Fatalf("wrong failure %v", err)
					}
					if audit && (observed.Live != 0 || observed.Releases != 2) {
						b.Fatal("late rollback")
					}
				} else {
					check(err)
					if audit {
						if !v.(*external).backing.live || observed.Live != 1 || observed.Releases != 1 {
							b.Fatal("incorrect publication")
						}
						checkPair(b, ctx, v)
					}
				}
				check(end())
				if audit {
					verify(b, counts{News: 1, Reads: 2, Mutations: 2, Starts: 2, Opens: 2, Peak: 2, Releases: 2})
				}
			}
		})
	}
}

func open(context.Context) (*lease, func() error, error) {
	if audit {
		observed.Starts++
	}
	p := &lease{live: true}
	if audit {
		observed.Opens++
		observed.Live++
		observed.Peak = max(observed.Peak, observed.Live)
	}
	return p, p.release, nil
}
