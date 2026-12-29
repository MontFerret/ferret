package qual

import (
	"context"
	"errors"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/internal/lifetime"
	"github.com/MontFerret/ferret/v2/pkg/sdk"
	"github.com/MontFerret/ferret/v2/pkg/x2e/fixture"
)

func TestReadAncestors(t *testing.T) {
	for _, mode := range []string{"nested", "canceled", "expired", "foreign", "during", "nestedProjection", "derived"} {
		t.Run(mode, func(t *testing.T) {
			root, end := sdk.Standalone(t.Context(), 2)
			defer end()
			op, _ := declareChild(t, root)
			c, cancel := context.WithCancel(root)
			defer cancel()
			other, stop := sdk.Standalone(t.Context(), 1)
			defer stop()
			borrower, o := declareChild(t, c)
			req := context.WithoutCancel(borrower)
			var want error
			switch mode {
			case "canceled", "nestedProjection":
				cancel()
				want = context.Canceled
			case "expired":
				h, e := lifetime.Receive(c, o, sdk.Private)
				if e != nil || h.End() != nil {
					t.Fatal(e)
				}
				want = sdk.ErrExpiredAuthority
			case "foreign":
				req = other
				want = sdk.ErrInvalidGrant
			case "during", "derived":
				want = context.Canceled
			}
			projected := sdk.ReadContext(op, req)
			if mode == "nestedProjection" {
				projected = sdk.ReadContext(op, projected)
			}
			if mode == "derived" {
				projected, _ = declareChild(t, projected)
				cancel()
			}
			w := fixture.NewWorld()
			_, e := private(context.WithoutCancel(projected), func(c context.Context) (*fixture.Handle, func() error, error) {
				if mode == "during" {
					cancel()
				}
				return w.Open("lazy")(c)
			})
			starts := 0
			if mode == "nested" || mode == "during" {
				starts = 1
			}
			if !errors.Is(e, want) || w.Starts() != starts || mode == "during" && w.Active() != 0 {
				t.Fatal("admission", e, w.Starts(), w.Events())
			}
			if e = end(); e != nil || w.Active() != 0 {
				t.Fatal(e, w.Events())
			}
		})
	}
}

func TestForwardCancellation(t *testing.T) {
	for _, when := range []string{"before", "commit", "during-masked"} {
		t.Run(when, func(t *testing.T) {
			limit := 1
			if when == "during-masked" {
				limit = 2
			}
			root, end := sdk.Standalone(t.Context(), limit)
			defer end()
			w := fixture.NewWorld()
			src := &fixture.Table{W: w, Rows: 1}
			it, e := src.Iterate(root)
			if e != nil {
				t.Fatal(e)
			}
			c, cancel := context.WithCancel(root)
			defer cancel()
			if when == "before" {
				cancel()
			}
			entered := false
			_, e = sdk.Forward(c, sdk.Private, it, func(op context.Context, o sdk.Offer) (sdk.Offer, error) {
				entered = true
				cancel()
				if when == "during-masked" {
					_, err := sdk.Acquire(context.WithoutCancel(op), w.Open("wrong"))
					if !errors.Is(err, context.Canceled) || w.Starts() != 1 {
						t.Errorf("masked forwarding admission: %v %v", err, w.Events())
					}
				}
				return o, nil
			})
			if !errors.Is(e, context.Canceled) || entered != (when != "before") || w.Active() != 0 {
				t.Fatal(e, entered, w.Events())
			}
			if _, e = sdk.Acquire(root, w.Open("next")); e != nil {
				t.Fatal(e)
			}
		})
	}
}
