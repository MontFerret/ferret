package vm

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"

	"github.com/MontFerret/ferret/v2/pkg/compiler"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

// Cancellation completes while the provider is still inside Read. There is
// no pending receive that could legitimately compete for the next message.
func TestManagedWaitCanceledBeforeReceive(t *testing.T) {
	const single = "RETURN WAITFOR EVENT 'a' IN @a"
	for _, tc := range []struct {
		name, query string
		want        runtime.Int
	}{
		{"buffered", single, 0},
		{"unbuffered", single + " TIMEOUT 1s", 0},
		{"late error", single, 0},
		{"ANY loser", "RETURN WAITFOR EVENT ANY { 'a' IN @a 'b' IN @b }", 5},
		{"ALL timeout", "RETURN WAITFOR EVENT ALL { 'a' IN @a 'b' IN @b } TIMEOUT 5ms ON TIMEOUT RETURN 9", 9},
	} {
		t.Run(tc.name, func(t *testing.T) {
			traversalModes(t, func(t *testing.T, level compiler.OptimizationLevel, policy PanicPolicy) {
				program := mustCompileAt(t, level, tc.query)
				synctest.Test(t, func(t *testing.T) {
					m := mustNewVM(t, program, WithResourceLimit(1), WithPanicPolicy(policy))
					defer func() { requireManaged(t, m.Close()) }()

					// Exercise both possible selections if a future change
					// lets a ready message compete with the closed Done.
					for range 32 {
						checkCanceledReceive(t, m, tc.name, tc.want)
					}
				})
			})
		})
	}
}

func checkCanceledReceive(t *testing.T, m *VM, path string, want runtime.Int) {
	t.Helper()
	ctx, cancel := context.WithCancelCause(t.Context())
	defer cancel(nil)
	cause, late := errors.New("caller stopped"), errors.New("late message")
	message := runtime.NewValueMessage(runtime.Int(7))
	if path == "late error" {
		message = runtime.NewErrorMessage(late)
	}

	entered := make(chan struct{})
	events := make(chan runtime.Message, 1)
	if path == "unbuffered" {
		events = make(chan runtime.Message)
	}

	a := newOpenStrictObservable(func(read context.Context) {
		close(entered)
		if want == 0 {
			cancel(cause)
		}

		<-read.Done()
		if path == "unbuffered" {
			// The lender's sender is waiting when Read returns. This
			// covers the timed receive even with no buffered messages.
			go func() {
				events <- message
				close(events)
			}()
			synctest.Wait()

			return
		}

		events <- message
	})
	a.stream.events = events
	b := newOpenStrictObservable(nil)
	if path == "ANY loser" {
		b = newStrictObservable(runtime.NewValueMessage(want))
		b.stream.onRead = func(context.Context) { <-entered }
	}

	env := mustNewEnvironment(t, WithParam("a", &waitLoan{a}), WithParam("b", &waitLoan{b}))
	out, err := m.Run(ctx, env)

	select {
	case got := <-events:
		if got != message {
			t.Errorf("lender received %v, want original message %v", got, message)
		}
	default:
		t.Error("expected the original message to remain available to the lender")
	}

	if want == 0 {
		if out != nil || !errors.Is(err, context.Canceled) || !errors.Is(err, cause) || errors.Is(err, late) {
			t.Fatalf("canceled wait result=%v err=%v", out, err)
		}
	} else {
		if ctx.Err() != nil || err != nil || out == nil || out.Root() != want {
			t.Fatalf("group result=%v err=%v parent=%v", out, err, ctx.Err())
		}

		requireManaged(t, out.Close())
	}

	if a.stream.closeCount() != 0 || b.stream.closeCount() != 0 {
		t.Fatal("closed a borrowed stream")
	}
}
