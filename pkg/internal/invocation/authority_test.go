package invocation_test

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"github.com/MontFerret/ferret/v2/pkg/internal/invocation"
	"github.com/MontFerret/ferret/v2/pkg/internal/ownership"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

func TestExecutionParentAndDerivedAuthority(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		type key struct{}
		deadline := time.Now().Add(time.Hour)
		base, stop := context.WithDeadline(context.WithValue(t.Context(), key{}, 42), deadline)
		defer stop()
		parent, cancel := context.WithCancelCause(base)
		defer cancel(nil)
		hook := &hookParent{Context: parent, done: make(chan struct{})}
		issued, permit := invocation.Bind(hook, execution(t, 1), nil)
		defer permit.Seal()
		if got, ok := issued.Deadline(); !ok || got != deadline || issued.Value(key{}) != 42 || issued.Done() != hook.Done() || issued.Err() != nil {
			t.Fatal("parent lifetime or value replaced")
		}

		child, end := context.WithCancel(issued)
		defer end()
		if hook.registrations.Load() != 1 {
			t.Fatal("parent AfterFunc was not forwarded")
		}
		p, _, err := invocation.Authority(child)
		check(t, err, nil)
		if p != permit {
			t.Fatal("derivation changed authority")
		}

		_, _, err = invocation.Authority(runtime.NewDirectCallContext(child))
		check(t, err, ownership.ErrMissing)
		_, err = invocation.Invoke(child, execution(t, 1), func(ctx runtime.CallContext) (int, error) {
			nested, _, err := invocation.Authority(ctx)
			if nested == permit {
				t.Fatal("isolated callback inherited an outer owner")
			}

			return 0, err
		})
		check(t, err, nil)
		cause := errors.New("stop")
		cancel(cause)
		close(hook.done)
		synctest.Wait()
		check(t, context.Cause(child), cause)
		check(t, context.Cause(issued), cause)
		check(t, issued.Err(), context.Canceled)
		_, err = p.ReserveContext(context.WithoutCancel(child))
		check(t, err, cause)
		check(t, err, context.Canceled)
	})
}

func TestManagedIsolation(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		type key struct{}
		deadline := time.Now().Add(time.Hour)
		base, stop := context.WithDeadline(context.WithValue(t.Context(), key{}, 42), deadline)
		defer stop()
		parent, cancel := context.WithCancelCause(base)
		defer cancel(nil)
		hook := &hookParent{Context: parent, done: make(chan struct{})}
		issued, permit := invocation.Bind(hook, execution(t, 1), func(error) { t.Fatal("outer reporter") })
		defer permit.Seal()

		isolated := invocation.Isolate(issued)
		if got, ok := isolated.Deadline(); !ok || got != deadline || isolated.Value(key{}) != 42 || isolated.Done() != hook.Done() || isolated.Err() != nil {
			t.Fatal("parent signals changed")
		}

		child, end := context.WithCancel(isolated)
		defer end()

		for _, ctx := range []context.Context{isolated, child} {
			p, reporter, err := invocation.Authority(ctx)
			check(t, err, ownership.ErrMissing)
			if p != (ownership.Permit{}) || reporter != nil || !ownership.DerivesFromManaged(ctx) {
				t.Fatal("invalid isolated authority or origin")
			}
		}

		early := context.AfterFunc(isolated, func() { t.Error("stopped callback ran") })
		if !early() || early() || hook.registrations.Load() != 2 || hook.stops.Load() != 1 {
			t.Fatal("AfterFunc registration or stop lost")
		}

		cause := errors.New("outer canceled")
		cancel(cause)
		close(hook.done)
		synctest.Wait()
		check(t, context.Cause(child), cause)
		check(t, context.Cause(isolated), cause)
		check(t, isolated.Err(), context.Canceled)
	})

	_, err := invocation.Invoke(t.Context(), execution(t, 1), func(ctx runtime.CallContext) (int, error) {
		isolated := invocation.Isolate(ctx)
		if _, ok := isolated.(interface{ AfterFunc(func()) func() bool }); ok {
			t.Fatal("invented AfterFunc")
		}

		_, _, err := invocation.Authority(isolated)
		check(t, err, ownership.ErrMissing)
		_, err = invocation.Reserve(isolated)
		check(t, err, runtime.ErrOwnershipUnavailable)

		return 0, nil
	})
	check(t, err, nil)
}
