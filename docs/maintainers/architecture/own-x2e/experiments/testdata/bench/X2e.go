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
func lazy(c, op context.Context, m *meter) (*handle, error) {
	return openCursor(sdk.ReadContext(op, c), m)
}
func (s *cursorSource) Iterate(c context.Context) (r.Iterator, error) {
	return sdk.Declare(c, sdk.Private, func(op context.Context, o sdk.Offer) (r.Iterator, error) {
		it, e := s.makeCursor(op)
		if e != nil {
			return nil, e
		}
		return struct {
			*cursor
			sdk.Offer
		}{it, o}, nil
	})
}
func delegate(c context.Context, it r.Iterator) (r.Iterator, error) {
	return sdk.Forward(c, sdk.Private, it, func(_ context.Context, o sdk.Offer) (r.Iterator, error) {
		return struct {
			r.Iterator
			sdk.Offer
		}{it, o}, nil
	})
}
func (s *store) New(c context.Context) (r.List, error) {
	return sdk.Declare(c, sdk.Destination, func(op context.Context, o sdk.Offer) (r.List, error) {
		if _, _, e := sdk.AcquireGrant(op, sdk.Private, s.m.open); e != nil {
			return nil, e
		}
		if _, _, e := sdk.AcquireGrant(op, sdk.Destination, s.m.open); e != nil {
			return nil, e
		}
		return struct {
			*destination
			sdk.Offer
		}{&destination{r.NewArray(0), s, scratch{}}, o}, nil
	})
}
