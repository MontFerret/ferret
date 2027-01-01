package vm_test

import (
	"context"
	"sync"

	r "github.com/MontFerret/ferret/v2/pkg/runtime"
)

type (
	jWait struct {
		r.Value
		mu                                            sync.Mutex
		mode                                          string
		a, b                                          chan struct{}
		cancel                                        context.CancelFunc
		fault                                         error
		loan                                          *jArm
		grants, subscribes, starts, live, peak, reads int
		events                                        []string
		order                                         []string
	}
	jArm struct {
		owner  *jWait
		name   string
		closed bool
	}
)

func (w *jWait) Subscribe(ctx context.Context, sub r.Subscription) (r.Stream, error) {
	name := string(sub.EventName)
	var wait <-chan struct{}
	switch name {
	case "b":
		wait = w.a
	case "c":
		wait = w.b
	}
	if wait != nil {
		select {
		case <-wait:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	w.subscribes++
	if w.mode == "loan" {
		w.events = append(w.events, "lend")
		return w.loan, nil
	}
	w.starts++
	if name == "c" {
		w.events = append(w.events, "fail-c")
		return nil, w.fault
	}
	w.events = append(w.events, "open-"+name)
	w.live++
	w.peak = max(w.peak, w.live)
	if name == "a" {
		close(w.a)
	} else if name == "b" {
		close(w.b)
	}
	return &jArm{owner: w, name: name}, nil
}

func (a *jArm) Read(ctx context.Context) <-chan r.Message {
	w := a.owner
	w.mu.Lock()
	defer w.mu.Unlock()
	ch := make(chan r.Message, 1)
	if a.closed || ctx.Err() != nil {
		close(ch)
		return ch
	}
	w.reads++
	w.events = append(w.events, "read-"+a.name)
	if w.mode == "cancel" {
		w.cancel()
		// The consumer selects on its context. No provider goroutine is retained.
		return ch
	}
	ch <- r.NewValueMessage(r.Int(7))
	close(ch)
	return ch
}

func (a *jArm) Close() error {
	w := a.owner
	w.mu.Lock()
	defer w.mu.Unlock()
	w.events = append(w.events, "close-"+a.name)
	w.order = append(w.order, a.name)
	if !a.closed {
		a.closed = true
		if a != w.loan {
			w.live--
		}
	}
	return nil
}
