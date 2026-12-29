package lifetime

import (
	"context"
	"errors"
	"math"
	"testing"
)

// Complement the parked Stop tests with simultaneous first transfer and
// direct Detach. Neither side gets to observe the other's result first.
func TestTransferDuringDetach(t *testing.T) {
	var accepted, refused int
	for range 2000 {
		r := Begin(context.Background(), Policy{Limit: math.MaxInt})
		var count physical
		count.open()
		grant := NewGrant(count.release)
		start := make(chan struct{})
		offered := make(chan error, 1)
		out := make(chan Policy, 1)
		go func() { <-start; offered <- Transfer(r, grant) }()
		go func() { <-start; out <- terminal(t, r, "detach") }()
		close(start)
		err, p := <-offered, <-out
		count.check(t, 0, 1, 1, 1, 0)

		switch {
		case err == nil:
			accepted++
			if p.Count() != 1 {
				t.Fatal("accepted grant missing from policy")
			}
			if err := grant.Release(r); !errors.Is(err, ErrExpired) {
				t.Fatal(err)
			}
			count.check(t, 0, 1, 1, 1, 0)
		case errors.Is(err, ErrExpired):
			refused++
			if p.Count() != 0 {
				t.Fatal("refused grant in policy")
			}
			if err := grant.Release(r); err != nil {
				t.Fatal(err)
			}
		default:
			t.Fatal(err)
		}

		if err := p.Close(); err != nil {
			t.Fatal(err)
		}
		count.check(t, 0, 1, 0, 1, 1)
	}
	t.Logf("accepted %d refused %d", accepted, refused)
}
