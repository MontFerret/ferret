package qual

import (
	"context"
	"errors"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/internal/lifetime"
	"github.com/MontFerret/ferret/v2/pkg/sdk"
	"github.com/MontFerret/ferret/v2/pkg/x2e/fixture"
)

func private(c context.Context, f func(context.Context) (*fixture.Handle, func() error, error)) (*fixture.Handle, error) {
	h, _, e := sdk.AcquireGrant(c, sdk.Private, f)
	return h, e
}

func declareChild(t *testing.T, parent context.Context) (context.Context, sdk.Offer) {
	t.Helper()
	var child context.Context
	ticket, e := sdk.Declare(parent, sdk.Private, func(op context.Context, o sdk.Offer) (sdk.Offer, error) { child = op; return o, nil })
	if e != nil {
		t.Fatal(e)
	}
	return child, ticket
}

func TestReviewCancelledPromotion(t *testing.T) {
	for _, path := range []string{"publish", "commit"} {
		t.Run(path, func(t *testing.T) {
			root, end := sdk.Standalone(t.Context(), 2)
			defer end()
			c, cancel := context.WithCancel(root)
			defer cancel()
			w := fixture.NewWorld()
			var g sdk.Grant
			var private context.Context
			o, err := sdk.Declare(c, sdk.Destination, func(op context.Context, o sdk.Offer) (sdk.Offer, error) {
				private = op
				_, prior, e := sdk.AcquireGrant(op, sdk.Private, w.Open("prior"))
				if e != nil {
					return o, e
				}
				if e = prior.Publish(op); e != nil {
					return o, e
				}
				_, g, e = sdk.AcquireGrant(op, sdk.Destination, w.Open("backing"))
				return o, e
			})
			if err != nil {
				t.Fatal(err)
			}
			h, e := lifetime.Receive(c, o, sdk.Destination)
			if e != nil {
				t.Fatal(e)
			}
			cancel()
			if path == "publish" {
				err = g.Publish(context.WithoutCancel(private))
			} else {
				err = h.Complete()
			}
			if !errors.Is(err, context.Canceled) || w.Active() != 2 {
				t.Fatal(err, w.Events())
			}
			if e = h.End(); e != nil || w.Active() != 1 || w.Released("backing") != 1 {
				t.Fatal(e, w.Events())
			}
			if e = end(); e != nil || w.Closes() != 2 || w.Released("prior") != 1 {
				t.Fatal(e, w.Events())
			}
		})
	}
}
