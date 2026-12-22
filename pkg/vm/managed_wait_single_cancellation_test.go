package vm

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"testing/synctest"
	"time"

	"github.com/MontFerret/ferret/v2/pkg/compiler"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

func TestManagedWaitSingleCanceledAtSetup(t *testing.T) {
	traversalModes(t, func(t *testing.T, level compiler.OptimizationLevel, policy PanicPolicy) {
		prog := mustCompileAt(t, level, "RETURN WAITFOR EVENT 'a' IN @a")
		synctest.Test(t, func(t *testing.T) {
			m := mustNewVM(t, prog, WithResourceLimit(1), WithPanicPolicy(policy))
			cause := errors.New("canceled during reader setup")
			parent, cancel := context.WithCancelCause(t.Context())
			defer cancel(nil)
			ctx := &cancelAtReaderSetup{parent, make(chan struct{}), func() { cancel(cause) }}
			message := runtime.NewValueMessage(runtime.Int(7))
			obs := newStrictObservable(message)
			out, err := m.Run(ctx, mustNewEnvironment(t, WithParam("a", &waitLoan{obs})))
			if out != nil || !errors.Is(err, context.Canceled) || !errors.Is(err, cause) {
				t.Errorf("out=%v err=%v", out, err)
			}

			requireManaged(t, m.Close())
			if obs.stream.reads.Load() != 0 || obs.stream.closeCount() != 0 {
				t.Errorf("touched lender after cancellation: reads=%d closes=%d", obs.stream.reads.Load(), obs.stream.closeCount())
			}

			if got := <-obs.stream.events; got != message {
				t.Errorf("lender received %v, want original message", got)
			}
		})
	})
}

// The VM can report the right error even when local shutdown has already
// replaced the provider's cause. Observe both sides of the delayed notification.
func TestManagedWaitSingleReaderPropagation(t *testing.T) {
	const query = "RETURN WAITFOR EVENT 'a' IN @a TIMEOUT 1s ON TIMEOUT RETURN 9"
	for _, caller := range []string{"deadline", "cancel", "live"} {
		for _, path := range []string{"silent", "queued", "empty", "panic"} {
			t.Run(caller+"/"+path, func(t *testing.T) {
				traversalModes(t, func(t *testing.T, level compiler.OptimizationLevel, policy PanicPolicy) {
					prog := mustCompileAt(t, level, query)
					synctest.Test(t, func(t *testing.T) {
						m := mustNewVM(t, prog, WithResourceLimit(1), WithPanicPolicy(policy),
							WithCleanupReporter(func(err error) { t.Errorf("unexpected cleanup: %v", err) }))
						checkSingleReaderPropagation(t, m, policy, caller, path)
					})
				})
			})
		}
	}
}

func checkSingleReaderPropagation(t *testing.T, m *VM, policy PanicPolicy, caller, path string) {
	t.Helper()
	parent, cancel := context.WithCancelCause(t.Context())
	defer cancel(nil)
	wantErr, cause := context.Canceled, errors.New("caller "+caller)
	switch caller {
	case "deadline":
		wantErr = context.DeadlineExceeded
		timed, stop := context.WithTimeoutCause(parent, time.Millisecond, cause)
		defer stop()
		parent = timed
	case "live":
		cause = context.Canceled
	}

	ctx := &delayedWaitDeadline{parent, make(chan struct{}), make(chan struct{})}
	work := fmt.Errorf("interrupted read: %w", wantErr)
	entered, resumeRead := make(chan struct{}), make(chan struct{})
	var reader context.Context
	obs := newOpenStrictObservable(func(c context.Context) {
		reader = c
		close(entered)
		if path != "silent" {
			<-resumeRead
		}

		if path == "panic" {
			panic(work)
		}
	})

	checkReader := func() {
		t.Helper()
		if !readerStopped(reader) || reader.Err() != wantErr || context.Cause(reader) != cause {
			t.Errorf("reader error=%v cause=%v, want %v and %v", reader.Err(), context.Cause(reader), wantErr, cause)
		}
	}

	var opens int
	var reserved bool
	obs.onSubscribe = func() {
		opens++
		reserved = accountFull(t, m)
	}

	message := runtime.NewValueMessage(runtime.Int(7))
	var source runtime.Value = &waitLoan{obs}
	var want runtime.Value
	wantCloses := 0
	switch path {
	case "queued":
		obs.stream.events = make(chan runtime.Message, 1)
		obs.stream.events <- message
		want = runtime.Int(7)
	case "empty":
		close(obs.stream.events)
		want = runtime.None
	default:
		// Fresh subscriptions must see the final reader state at release,
		// including when Read itself panics.
		source = &traversalObservable{obs, func() error {
			checkReader()

			return nil
		}}
		wantCloses = 1
		want = runtime.Int(9)
	}

	env := mustNewEnvironment(t, WithParam("a", source))
	var out *Result
	var payload any
	var err error
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer func() { payload = recover() }()
		out, err = m.Run(ctx, env)
	}()

	<-entered
	synctest.Wait()
	if caller == "cancel" {
		cancel(cause)
	}

	if caller != "live" {
		<-parent.Done()
		close(ctx.done)
	}

	close(resumeRead)
	synctest.Wait()
	if caller != "live" {
		select {
		case <-done:
			t.Error("Run returned before reader notification")
		default:
		}

		if reader.Err() != nil || obs.stream.closeCount() != 0 {
			t.Errorf("before notification: reader=%v closes=%d", reader.Err(), obs.stream.closeCount())
		}
	}

	close(ctx.resume)
	<-done
	checkReader()

	switch {
	case path == "panic" && policy == PanicPropagate:
		if out != nil || err != nil || payload != work {
			t.Errorf("propagated panic: out=%v err=%v payload=%v", out, err, payload)
		}
	case caller != "live" || path == "panic":
		if out != nil || payload != nil || !errors.Is(err, wantErr) || !errors.Is(err, cause) ||
			(path == "panic" && !errors.Is(err, work)) {
			t.Errorf("out=%v err=%v payload=%v", out, err, payload)
		}
	default:
		if err != nil || payload != nil || out == nil || out.Root() != want {
			t.Errorf("live out=%v err=%v payload=%v, want %v", out, err, payload, want)
		}
	}

	if caller == "live" && parent.Err() != nil {
		t.Error("stopped the live caller")
	}

	queued := len(obs.stream.events)
	if caller != "live" && path == "queued" && (queued != 1 || <-obs.stream.events != message) {
		t.Error("consumed the lender's queued message")
	}

	if out != nil {
		requireManaged(t, out.Close())
	}

	requireManaged(t, m.Close())
	grants, reads, closes := obs.grants.Load(), obs.stream.reads.Load(), obs.stream.closeCount()
	child := reader.Done() != nil && reader.Done() != ctx.Done()
	route, duty := "unknown", "unknown"
	if child && reads == 1 && obs.subscriptions == 0 {
		switch {
		case grants == 1 && opens == 0 && closes == 0:
			route, duty = "managed", "borrowed"
		case grants == 0 && opens == 1 && reserved && closes == 1:
			route, duty = "managed", "private"
		}
	}

	t.Logf("OWN.X3 %s %s grant=%d opens=%d full-at-open=%t child=%t stopped=%t reads=%d err=%q cause=%t queued=%d closes=%d",
		route, duty, grants, opens, reserved, child, readerStopped(reader), reads, reader.Err(), context.Cause(reader) == cause, queued, closes)
	if route != "managed" || closes != wantCloses {
		t.Errorf("grants=%d reads=%d direct subscriptions=%d closes=%d, want one child read and %d closes", grants, reads, obs.subscriptions, closes, wantCloses)
	}
}
