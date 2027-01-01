package xqualification

import (
	"context"
	"errors"
	"sync"
	"testing"
	"testing/synctest"

	"github.com/MontFerret/ferret/v2/pkg/sdk"
)

// Only read mutable fields across a channel edge or a synctest barrier.
func TestJPending(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		root, end := sdk.Standalone(context.Background(), 1)
		stats := root.(interface{ Stats() (int, int, int) })
		check := func(where string, charged, pending int) {
			t.Helper()
			used, peak, busy := stats.Stats()
			t.Logf("%s used=%d peak=%d busy=%d", where, used, peak, busy)
			if used != charged || busy != pending || peak != 1 {
				t.Fatal("unexpected charge")
			}
		}
		start, allow := make(chan struct{}), make(chan struct{})
		rollback, finish := make(chan struct{}), make(chan struct{})
		settling, released := make(chan struct{}), make(chan struct{})
		resume := sync.OnceFunc(func() { close(allow) })
		settle := sync.OnceFunc(func() { close(finish) })
		release := sync.OnceFunc(func() { close(released) })
		defer resume()
		defer settle()
		defer release()
		ctx, cancel := context.WithCancel(root)
		defer cancel()
		done := make(chan error, 1)
		fault := errors.New("rollback")
		var data, source []byte
		starts, undone, closes := 0, 0, 0
		go func() {
			_, err := sdk.Acquire(ctx, func(context.Context) (int, func() error, error) {
				starts++
				data = []byte("open")
				close(start)
				<-allow
				return 1, func() error {
					undone++
					close(rollback)
					<-finish
					data = nil
					return fault
				}, nil
			})
			done <- err
		}()
		synctest.Wait()
		select {
		case <-start:
		default:
			t.Fatal("factory not reached")
		}
		check("factory", 1, 1)
		refused(t, root, sdk.ErrResourceLimit)
		source = []byte("source")
		offer := sdk.NewGrant(func() error {
			closes++
			close(settling)
			<-released
			source = nil
			return nil
		})
		want(t, sdk.Transfer(root, offer), sdk.ErrResourceLimit)
		if string(source) != "source" || string(data) != "open" || closes != 0 {
			t.Fatal("lost source")
		}
		cancel()
		resume()
		synctest.Wait()
		select {
		case <-rollback:
		default:
			t.Fatal("rollback not reached")
		}
		check("rollback", 1, 1)
		refused(t, root, sdk.ErrResourceLimit)
		if string(data) != "open" || undone != 1 {
			t.Fatal("rollback window")
		}
		settle()
		err := <-done
		want(t, err, context.Canceled)
		want(t, err, fault)
		check("rollback returned", 0, 0)
		if starts != 1 || undone != 1 || data != nil {
			t.Fatal("failed rollback accounting")
		}
		ok(t, sdk.Transfer(root, offer))
		check("source transferred", 1, 0)
		go func() { done <- offer.Release(root) }()
		synctest.Wait()
		select {
		case <-settling:
		default:
			t.Fatal("release not reached")
		}
		check("release", 1, 1)
		refused(t, root, sdk.ErrResourceLimit)
		if string(source) != "source" || closes != 1 {
			t.Fatal("release window")
		}
		release()
		ok(t, <-done)
		check("release returned", 0, 0)
		var reuse jStock
		ok(t, reuse.take(root, nil))
		check("reused", 1, 0)
		ok(t, end())
		refused(t, root, sdk.ErrExpiredAuthority)
		if source != nil || closes != 1 {
			t.Fatal("transfer")
		}
		t.Logf("preopened source offers=2 accepted=1 closes=%d factory starts=%d rollback attempts=%d canceled=%t rollback fault=%t rejected fresh starts=0 at factory/rollback/release/expired", closes, starts, undone, errors.Is(err, context.Canceled), errors.Is(err, fault))
		reuse.record(t, 1)
	})
}
