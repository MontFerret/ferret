package vm

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"github.com/MontFerret/ferret/v2/pkg/compiler"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

// A caller's Done can close before cancellation reaches its children.
// A distinct channel makes context.WithCancel use this AfterFunc hook.
type delayedWaitDeadline struct {
	context.Context
	done   chan struct{}
	resume chan struct{}
}

func (c *delayedWaitDeadline) Done() <-chan struct{} { return c.done }

func (c *delayedWaitDeadline) AfterFunc(f func()) func() bool {
	return context.AfterFunc(c.Context, func() {
		<-c.resume
		f()
	})
}

// The caller's deadline fires while both providers are in Read. They can
// wait for notification, return a queued loan, or finish with an empty queue.
func TestManagedWaitGroupDeadlinePropagation(t *testing.T) {
	for _, group := range []string{"ANY", "ALL"} {
		for _, path := range []string{"blocked", "queued", "empty"} {
			t.Run(group+"/"+path, func(t *testing.T) {
				traversalModes(t, func(t *testing.T, level compiler.OptimizationLevel, policy PanicPolicy) {
					query := "RETURN WAITFOR EVENT " + group + " { 'a' IN @a 'b' IN @b } TIMEOUT 1s"
					prog := mustCompileAt(t, level, query)
					synctest.Test(t, func(t *testing.T) {
						m := mustNewVM(t, prog, WithResourceLimit(1), WithPanicPolicy(policy))
						checkWaitGroupDeadline(t, m, path)
					})
				})
			})
		}
	}
}

func checkWaitGroupDeadline(t *testing.T, m *VM, path string) {
	t.Helper()
	cause := errors.New("caller deadline")
	parent, cancel := context.WithTimeoutCause(t.Context(), time.Millisecond, cause)
	defer cancel()
	ctx := &delayedWaitDeadline{parent, make(chan struct{}), make(chan struct{})}
	reads := make(chan context.Context, 2)
	release := make(chan struct{})
	read := func(c context.Context) {
		reads <- c
		if path == "blocked" {
			<-c.Done()
		} else {
			<-release
		}
	}

	event := runtime.NewValueMessage(runtime.Int(7))
	first, second := newStrictObservable(), newStrictObservable()
	if path == "queued" {
		first = newStrictObservable(event)
	}

	first.stream.onRead, second.stream.onRead = read, read
	env := mustNewEnvironment(t, WithParam("a", &waitLoan{first}), WithParam("b", &waitLoan{second}))
	done := make(chan error, 1)
	go func() {
		out, err := m.Run(ctx, env)
		if out != nil {
			t.Errorf("unexpected result %v", out.Root())
			if closeErr := out.Close(); closeErr != nil {
				t.Error(closeErr)
			}
		}

		done <- err
	}()

	a, b := <-reads, <-reads
	<-parent.Done()
	close(ctx.done)
	synctest.Wait()
	close(release)
	synctest.Wait()
	if len(done) != 0 {
		t.Error("run finished before child cancellation")
	}

	close(ctx.resume)
	if err := <-done; !errors.Is(err, context.DeadlineExceeded) || !errors.Is(err, cause) {
		t.Fatalf("run error = %v", err)
	}

	for _, c := range []context.Context{a, b} {
		if c.Done() == ctx.Done() || !readerStopped(c) || c.Err() != context.DeadlineExceeded || context.Cause(c) != cause {
			t.Errorf("reader error = %v, cause = %v", c.Err(), context.Cause(c))
		}
	}

	queued := len(first.stream.events)
	if path == "queued" {
		if got, ok := <-first.stream.events; !ok || got != event {
			t.Fatal("group consumed the lender's queued message after shutdown")
		}
	}

	requireManaged(t, m.Close())

	// Compare by provider. Setup and reader arrival are concurrent.
	route := "managed"
	for _, lender := range []*strictObservable{first, second} {
		if lender.grants.Load() != 1 || lender.subscriptions != 0 || lender.stream.reads.Load() != 1 || lender.stream.closeCount() != 0 {
			route = "unknown"
			t.Errorf("lender grants=%d subscriptions=%d reads=%d closes=%d", lender.grants.Load(), lender.subscriptions, lender.stream.reads.Load(), lender.stream.closeCount())
		}
	}

	t.Logf("OWN.X3 %s borrowed grants=%d/%d reads=%d/%d closes=%d/%d stopped=%t deadline=%t cause=%t queued=%d",
		route, first.grants.Load(), second.grants.Load(), first.stream.reads.Load(), second.stream.reads.Load(),
		first.stream.closeCount(), second.stream.closeCount(), readerStopped(a) && readerStopped(b),
		a.Err() == context.DeadlineExceeded && b.Err() == context.DeadlineExceeded,
		context.Cause(a) == cause && context.Cause(b) == cause, queued)
}
