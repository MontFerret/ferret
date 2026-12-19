package lifetime

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"testing/synctest"
)

// Block between the untrusted context lookup and the first reservation.
type parked struct {
	context.Context
	start, allow chan struct{}
}

func (p parked) Done() <-chan struct{} { close(p.start); <-p.allow; return nil }
func TestIdleEndWins(t *testing.T) {
	r := Begin(context.Background(), Policy{Limit: 1})
	c, s := Open(r, false)
	p := parked{c, make(chan struct{}), make(chan struct{})}
	done := make(chan error, 1)
	go func() {
		_, _, e := Acquire(p, Private, func(context.Context) (int, func() error, error) { t.Error("factory started"); return 0, nil, ErrClaim })
		done <- e
	}()
	<-p.start
	if err := s.End(); err != nil {
		t.Fatal(err)
	}
	close(p.allow)
	if e := <-done; !errors.Is(e, ErrExpired) {
		t.Fatal(e)
	}
	if e := r.End(); e != nil {
		t.Fatal(e)
	}
}
func TestAdmittedWins(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := Begin(context.Background(), Policy{Limit: 1})
		c, s := Open(r, false)
		started, resume, rollback, finish := make(chan struct{}), make(chan struct{}), make(chan struct{}), make(chan struct{})
		done, ended := make(chan error, 1), make(chan error, 1)
		var attempts atomic.Int32
		go func() {
			_, _, e := Acquire(c, Private, func(context.Context) (int, func() error, error) {
				close(started)
				<-resume
				return 1, func() error { attempts.Add(1); close(rollback); <-finish; return nil }, nil
			})
			done <- e
		}()
		<-started
		go func() { ended <- s.End() }()
		check := func() {
			synctest.Wait()
			if s.live() {
				t.Fatal("not sealed")
			}
			select {
			case <-ended:
				t.Fatal("early end")
			default:
			}
			if used, _, busy := r.Stats(); used != 1 || busy != 1 {
				t.Fatal(used, busy)
			}
		}
		check()
		close(resume)
		<-rollback
		check()
		close(finish)
		if e := <-done; e != ErrExpired {
			t.Fatal(e)
		}
		if e := <-ended; e != nil {
			t.Fatal(e)
		}
		if e := r.End(); e != nil || attempts.Load() != 1 {
			t.Fatal(e, attempts.Load())
		}
	})
}
func TestFirstUseRacesEnd(t *testing.T) {
	var starts, releases atomic.Int32
	r := Begin(context.Background(), Policy{Limit: 1})
	for range 2000 {
		c, s := Open(r, false)
		done := make(chan error, 1)
		go func() {
			_, _, e := Acquire(c, Private, func(context.Context) (int, func() error, error) {
				starts.Add(1)
				return 1, func() error { releases.Add(1); return nil }, nil
			})
			done <- e
		}()
		if e := s.End(); e != nil {
			t.Fatal(e)
		}
		if e := <-done; e != nil && e != ErrExpired {
			t.Fatal(e)
		}
		if starts.Load() != releases.Load() || r.n != nil && r.n.first != nil {
			t.Fatal("surviving private work")
		}
	}
	if e := r.End(); e != nil {
		t.Fatal(e)
	}
	t.Logf("starts=%d releases=%d", starts.Load(), releases.Load())
}
