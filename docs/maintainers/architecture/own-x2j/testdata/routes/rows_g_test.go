package runtime_test

import (
	"context"
	"errors"
	"testing"

	r "github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/sdk"
)

func TestJRow(t *testing.T) {
	for _, tc := range []struct {
		name    string
		limit   int
		publish bool
		want    error
	}{
		{"ordinary", 0, false, sdk.ErrMissingAuthority},
		{"unleased", 1, false, nil},
		{"published", 2, true, nil},
		{"refused", 1, true, sdk.ErrResourceLimit},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := new(jParent)
			p.open = func(c context.Context) (r.Iterator, error) {
				v, _, err := sdk.AcquireGrant(c, sdk.Private, func(context.Context) (r.Iterator, func() error, error) {
					p.start()
					return p, p.Close, nil
				})
				return v, err
			}
			if tc.publish {
				p.lease = func(c context.Context) (r.Value, error) {
					return sdk.Acquire(c, func(context.Context) (r.Value, func() error, error) {
						p.leases++
						p.refs++
						p.peak = max(p.peak, p.refs)
						return &jRow{r.Int(7), p}, func() error { return p.release("R") }, nil
					})
				}
			}
			ctx := t.Context()
			end := func() error { return nil }
			if tc.limit > 0 {
				ctx, end = sdk.Standalone(ctx, tc.limit)
			}
			row, err := p.short(t, ctx)
			read, order := row.read(), p.order
			closeErr := end()
			after := row.read()
			t.Logf("escaped read=%q after owner=%q refs=%d order=%s close=%v", read, after, p.refs, p.order, closeErr)
			if !errors.Is(err, tc.want) || closeErr != nil || after != "" || p.refs != 0 || (row == nil) != (tc.want != nil) {
				t.Fatal(err, closeErr)
			}
			switch tc.name {
			case "ordinary":
				if p.starts != 0 || order != "" {
					t.Fatal("started")
				}
			case "published":
				if read != "row" || p.leases != 1 || order != "C" || p.order != "CR" {
					t.Fatal("lease")
				}
			default:
				if read != "" || p.leases != 0 || order != "C" || p.order != "C" {
					t.Fatal("unexpected backing")
				}
			}
		})
	}
}
