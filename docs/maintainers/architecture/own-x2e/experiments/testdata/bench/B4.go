package measure

import (
	"context"
	r "github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/sdk"
)

type scratch struct{}

func finishScratch(scratch) error { return nil }
func openCursor(c context.Context, m *meter) (*handle, error) {
	h, _, e := sdk.AcquireGrant(c, sdk.Private, m.open)
	return h, e
}
func lazy(c, _ context.Context, m *meter) (*handle, error)            { return openCursor(c, m) }
func (s *cursorSource) Iterate(c context.Context) (r.Iterator, error) { return s.makeCursor(c) }
func delegate(_ context.Context, it r.Iterator) (r.Iterator, error) {
	return struct{ r.Iterator }{it}, nil
}
func (s *store) New(c context.Context) (r.List, error) {
	if _, _, e := sdk.AcquireGrant(c, sdk.Private, s.m.open); e != nil {
		return nil, e
	}
	if _, _, e := sdk.AcquireGrant(c, sdk.Destination, s.m.open); e != nil {
		return nil, e
	}
	return &destination{r.NewArray(0), s, scratch{}}, nil
}
