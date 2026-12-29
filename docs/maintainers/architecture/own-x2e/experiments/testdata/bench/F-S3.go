package measure

import (
	"context"
	r "github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/sdk"
)

type scratch = sdk.Grant

// This fixture knows the final append. Without this explicit decision
// F-S3 would promote scratch as well as backing.
func finishScratch(g scratch) error                                   { return g.Release() }
func openCursor(c context.Context, m *meter) (*handle, error)         { return sdk.Acquire(c, m.open) }
func lazy(_, op context.Context, m *meter) (*handle, error)           { return openCursor(op, m) }
func (s *cursorSource) Iterate(c context.Context) (r.Iterator, error) { return s.makeCursor(c) }
func delegate(_ context.Context, it r.Iterator) (r.Iterator, error) {
	return struct{ r.Iterator }{it}, nil
}
func (s *store) New(c context.Context) (r.List, error) {
	_, g, e := sdk.AcquireGrant(c, s.m.open)
	if e != nil {
		return nil, e
	}
	if _, e = sdk.Acquire(c, s.m.open); e != nil {
		return nil, e
	}
	return &destination{r.NewArray(0), s, g}, nil
}
