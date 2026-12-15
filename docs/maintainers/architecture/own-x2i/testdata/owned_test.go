package measure

import (
	"context"

	r "github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/sdk"
)

type (
	table struct {
		*stream
		mode string
	}
	pageCursor struct {
		scanCursor
		saved context.Context
		page  *page
		mode  string
	}
	page struct {
		live, fail bool
	}
)

func newTable(s *stream, mode string) r.Value {
	return &table{s, mode}
}

func (t *table) Iterate(ctx context.Context) (r.Iterator, error) {
	if audit {
		physical.Iterations++
	}

	return &pageCursor{scanCursor: scanCursor{data: t.data}, saved: ctx, mode: t.mode}, nil
}

func (c *pageCursor) Next(ctx context.Context) (r.Value, r.Value, error) {
	if c.page == nil {
		n := 1
		if c.mode == "refusal" {
			// Attempt one more simultaneously live private grant than allowed.
			n = 257
		}

		for range n {
			if audit {
				physical.Requests++
			}

			p, err := sdk.AcquirePrivate(c.saved, ctx, c.open)
			if err != nil {
				if audit {
					physical.Nexts++
				}

				return nil, nil, err
			}

			c.page = p
		}
	}

	if !c.page.live {
		panic("read after release")
	}

	return c.scanCursor.Next(ctx)
}

func (c *pageCursor) open(context.Context) (*page, func() error, error) {
	if audit {
		physical.Starts++
	}

	p := &page{live: true, fail: c.mode == "cleanup"}
	if audit {
		physical.Opens++
		physical.Live++
		physical.Peak = max(physical.Live, physical.Peak)
	}

	return p, p.release, nil
}

func (p *page) release() error {
	if !p.live {
		panic("double release")
	}

	p.live = false
	if audit {
		physical.Releases++
		physical.Live--
	}

	if p.fail {
		if audit {
			physical.Failures++
		}

		return closeFault
	}

	return nil
}
