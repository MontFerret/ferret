//go:build ownx1_i3

package matrix

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"

	ferret "github.com/MontFerret/ferret/v2"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/sdk"
	"github.com/MontFerret/ferret/v2/pkg/sdk/sdktest"

	"github.com/MontFerret/ferret/v2/docs/maintainers/architecture/own-x1/experiments/internal/fake"
)

// This file was added after the independent assessment was committed. It
// probes the acquisition API of the contemporary revision, which the cleanup
// matrix cannot reach: the matrix drives the engine, and at this revision the
// engine gives host functions a context that admits nothing.
//
// Each probe writes one "#extra i3-probe" line. Nothing is asserted beyond
// what is needed to keep a probe meaningful: the lines say what happened.

// managed is a resource with a canonical acquisition, the form the
// contemporary revision asks of a resource that several values may refer to.
type managed struct {
	*fake.Resource
	handle *runtime.Acquisition
}

func newManaged(ledger *fake.Ledger, name string) *managed {
	res := ledger.Open(name)

	return &managed{Resource: res, handle: runtime.NewAcquisition(res.Close)}
}

func (m *managed) Acquisition() *runtime.Acquisition { return m.handle }
func (m *managed) ResourceID() uint64                { return m.handle.ResourceID() }
func (m *managed) Close() error                      { return m.handle.Close() }
func (m *managed) Copy() runtime.Value               { return m }

// freshCursor declares that every traversal opens a cursor of its own.
type freshCursor struct{ *fake.Cursor }

func (c freshCursor) CursorGrant(context.Context) (runtime.CursorGrant, error) {
	return runtime.FreshCursor(c.Cursor.Iterate), nil
}

func (c freshCursor) Copy() runtime.Value { return c }

func probe(t *testing.T, id, what, observed string) {
	t.Helper()
	t.Log("#extra " + fmt.Sprintf("i3-probe | %-4s | %s | %s", id, what, observed))
}

// errName names the contemporary revision's sentinel errors found in err.
func errName(err error) string {
	if err == nil {
		return "no error"
	}

	var names []string

	for _, known := range []struct {
		err  error
		name string
	}{
		{runtime.ErrOwnershipUnavailable, "ErrOwnershipUnavailable"},
		{runtime.ErrAcquisitionLimit, "ErrAcquisitionLimit"},
		{runtime.ErrAcquisitionOwned, "ErrAcquisitionOwned"},
		{runtime.ErrAcquisitionSettled, "ErrAcquisitionSettled"},
		{runtime.ErrInvalidAcquisition, "ErrInvalidAcquisition"},
		{errProbe, "the injected error"},
	} {
		if errors.Is(err, known.err) {
			names = append(names, known.name)
		}
	}

	var cleanupPanic *runtime.CleanupPanic
	if errors.As(err, &cleanupPanic) {
		names = append(names, "CleanupPanic")
	}

	if len(names) == 0 {
		return "error: " + err.Error()
	}

	return strings.Join(names, " + ")
}

var errProbe = errors.New("probe")

func state(ledger *fake.Ledger) string {
	final := ledger.Snapshot()

	return fmt.Sprintf("closed in order [%s]; open %d; closed twice %d",
		strings.Join(final.CloseOrder, ","), final.Open, len(final.DoubleClosed()))
}

func open(call runtime.CallContext, ledger *fake.Ledger, name string, opts ...fake.Option) (*sdk.HostResource[*fake.Resource], bool, error) {
	ran := false
	res, err := sdk.AcquireHost(call, func() (*fake.Resource, error) {
		ran = true

		return ledger.Open(name, opts...), nil
	})

	return res, ran, err
}

// TestContemporaryProduction asks what a host function gets from the
// acquisition API when it runs under the engine, as modules do.
func TestContemporaryProduction(t *testing.T) {
	ledger := fake.NewLedger("host:")

	var (
		acquireErr, adoptErr error
		factoryRan           bool
	)

	eng, err := ferret.New(ferret.WithFunctionsRegistrar(func(ns runtime.Namespace) {
		ns.Function().A1().
			Add("ACQUIRE", func(ctx runtime.CallContext, name runtime.Value) (runtime.Value, error) {
				_, factoryRan, acquireErr = open(ctx, ledger, name.String())

				return runtime.None, nil
			}).
			Add("ADOPT", func(ctx runtime.CallContext, name runtime.Value) (runtime.Value, error) {
				res := newManaged(ledger, name.String())
				adoptErr = ctx.Adopt(res)

				return res, nil
			})
	}))
	if err != nil {
		t.Fatal(err)
	}

	ctx := context.Background()

	plan, err := eng.Compile(ctx, ferret.NewAnonymousSource(`LET a = ACQUIRE("a") LET b = ADOPT("b") RETURN 1`))
	if err != nil {
		t.Fatal(errors.Join(err, eng.Close()))
	}

	session, err := plan.NewSession(ctx)
	if err != nil {
		t.Fatal(errors.Join(err, plan.Close(), eng.Close()))
	}

	output, runErr := session.Run(ctx)
	if runErr == nil {
		_, runErr = output.Collect(ctx)
		runErr = errors.Join(runErr, output.Close())
	}

	if err := errors.Join(runErr, session.Close(), plan.Close(), eng.Close()); err != nil {
		t.Fatal(err)
	}

	probe(t, "M1", "engine run: a host function calls sdk.AcquireHost",
		fmt.Sprintf("%s; factory ran: %v", errName(acquireErr), factoryRan))
	probe(t, "M2", "engine run: a host function calls ctx.Adopt on a managed resource",
		errName(adoptErr))
	probe(t, "M3", "engine run: the managed resource is then returned into a variable",
		state(ledger))
}

// lentIterable declares that a traversal borrows the iterator it receives.
type lentIterable struct{ hostIterable }

func (l lentIterable) CursorGrant(context.Context) (runtime.CursorGrant, error) {
	return runtime.BorrowedCursor(l.open()), nil
}

func (l lentIterable) Copy() runtime.Value { return l }

// TestContemporaryLoan repeats OP5 of the operation probes with the
// declaration that only the contemporary revision offers.
func TestContemporaryLoan(t *testing.T) {
	ledger := fake.NewLedger("host:")
	kept := &countdown{res: ledger.Open("host:kept"), left: 3}
	source := lentIterable{hostIterable{open: func() runtime.Iterator { return kept }}}

	err := runQuery(t, source, `FOR x IN SOURCE() RETURN x`)
	operation(t, "OP7", "FOR over an iterator the host keeps, with its Close method, declared as borrowed",
		ended(err)+"; the host's iterator "+closes(ledger, "host:kept"))

	ledger = fake.NewLedger("host:")
	kept = &countdown{res: ledger.Open("host:kept"), left: 3}
	source = lentIterable{hostIterable{open: func() runtime.Iterator { return kept }}}

	outcome := forEach(source, func(context.Context, runtime.Value, runtime.Value) (runtime.Boolean, error) {
		return runtime.True, nil
	})
	operation(t, "OP8", "ForEach over an iterator the host keeps, with its Close method, declared as borrowed",
		outcome+"; the host's iterator "+closes(ledger, "host:kept"))
}

// TestContemporaryFresh repeats OP9 with a producer that declares its cursor
// as fresh. Without the declaration the conversions of the contemporary
// revision treat what Iterate returns as a loan.
func TestContemporaryFresh(t *testing.T) {
	ledger := fake.NewLedger("host:")
	_, err := runtime.ToList(context.Background(), freshCursor{ledger.NewCursor("cursor", 3, 0)})
	outcome := "no error"

	if err != nil {
		outcome = "error returned"
	}

	operation(t, "OP11", "ToList over a cursor it opened, declared as fresh, to the end",
		outcome+"; cursor "+closes(ledger, "cursor#1"))

	ledger = fake.NewLedger("host:")
	outcome = forEach(freshCursor{ledger.NewCursor("cursor", 3, 0)}, func(context.Context, runtime.Value, runtime.Value) (runtime.Boolean, error) {
		panic(errProbe)
	})
	operation(t, "OP12", "ForEach over a cursor declared as fresh, whose callback panics",
		outcome+"; cursor "+closes(ledger, "cursor#1"))
}

// TestContemporaryManagedScope exercises the same API under the managed
// invocation scope that the contemporary revision provides for module tests.
func TestContemporaryManagedScope(t *testing.T) {
	ctx := context.Background()
	none := func(err error) (runtime.Value, error) { return runtime.None, err }

	t.Run("order", func(t *testing.T) {
		ledger := fake.NewLedger("host:")
		scope := sdktest.NewManagedScope(t, 8)

		_, err := scope.Invoke(ctx, func(call runtime.CallContext) (runtime.Value, error) {
			for _, name := range []string{"a", "b", "c"} {
				if _, _, err := open(call, ledger, name); err != nil {
					return none(err)
				}
			}

			return none(nil)
		})

		probe(t, "MS1", "three acquisitions, then the scope closes",
			fmt.Sprintf("%s; %s; %s", errName(err), errName(scope.Close()), state(ledger)))
	})

	t.Run("closer-fails", func(t *testing.T) {
		ledger := fake.NewLedger("host:")
		scope := sdktest.NewManagedScope(t, 8)

		_, err := scope.Invoke(ctx, func(call runtime.CallContext) (runtime.Value, error) {
			_, _, errA := open(call, ledger, "a")
			_, _, errB := open(call, ledger, "b", fake.WithCloseError(errProbe))
			_, _, errC := open(call, ledger, "c")

			return none(errors.Join(errA, errB, errC))
		})

		probe(t, "MS2", "the second of three closers returns an error",
			fmt.Sprintf("%s; close: %s; %s", errName(err), errName(scope.Close()), state(ledger)))
	})

	t.Run("closer-panics", func(t *testing.T) {
		ledger := fake.NewLedger("host:")
		scope := sdktest.NewManagedScope(t, 8)

		_, err := scope.Invoke(ctx, func(call runtime.CallContext) (runtime.Value, error) {
			_, _, errA := open(call, ledger, "a")
			_, _, errB := open(call, ledger, "b", fake.WithClosePanic())
			_, _, errC := open(call, ledger, "c")

			return none(errors.Join(errA, errB, errC))
		})

		probe(t, "MS3", "the second of three closers panics",
			fmt.Sprintf("%s; close: %s; %s", errName(err), errName(scope.Close()), state(ledger)))
	})

	t.Run("limit", func(t *testing.T) {
		ledger := fake.NewLedger("host:")
		scope := sdktest.NewManagedScope(t, 2)

		var (
			third error
			ran   bool
		)

		_, err := scope.Invoke(ctx, func(call runtime.CallContext) (runtime.Value, error) {
			_, _, errA := open(call, ledger, "a")
			_, _, errB := open(call, ledger, "b")
			_, ran, third = open(call, ledger, "c")

			return none(errors.Join(errA, errB))
		})

		probe(t, "MS4", "a third acquisition under a budget of two",
			fmt.Sprintf("%s; third: %s; factory ran: %v; close: %s; %s",
				errName(err), errName(third), ran, errName(scope.Close()), state(ledger)))
	})

	t.Run("after-the-call", func(t *testing.T) {
		ledger := fake.NewLedger("host:")
		scope := sdktest.NewManagedScope(t, 8)

		var kept runtime.CallContext

		_, err := scope.Invoke(ctx, func(call runtime.CallContext) (runtime.Value, error) {
			kept = call

			return none(nil)
		})

		_, ran, late := open(kept, ledger, "late")

		probe(t, "MS5", "an acquisition through a call context after its call returned, scope still open",
			fmt.Sprintf("%s; late: %s; factory ran: %v; close: %s; %s",
				errName(err), errName(late), ran, errName(scope.Close()), state(ledger)))
	})

	t.Run("after-close", func(t *testing.T) {
		ledger := fake.NewLedger("host:")
		scope := sdktest.NewManagedScope(t, 8)
		closeErr := scope.Close()

		var (
			late error
			ran  bool
		)

		_, err := scope.Invoke(ctx, func(call runtime.CallContext) (runtime.Value, error) {
			_, ran, late = open(call, ledger, "late")

			return none(nil)
		})

		probe(t, "MS6", "an acquisition in a new call after the scope closed",
			fmt.Sprintf("%s; close: %s; late: %s; factory ran: %v; %s",
				errName(err), errName(closeErr), errName(late), ran, state(ledger)))
	})

	t.Run("adopt-twice", func(t *testing.T) {
		ledger := fake.NewLedger("host:")
		scope := sdktest.NewManagedScope(t, 8)

		var first, second error

		_, err := scope.Invoke(ctx, func(call runtime.CallContext) (runtime.Value, error) {
			res := newManaged(ledger, "a")
			first = call.Adopt(res)
			second = call.Adopt(res)

			return none(nil)
		})

		probe(t, "MS7", "one managed resource adopted twice by the same scope",
			fmt.Sprintf("%s; first: %s; second: %s; close: %s; %s",
				errName(err), errName(first), errName(second), errName(scope.Close()), state(ledger)))
	})

	t.Run("early-release", func(t *testing.T) {
		ledger := fake.NewLedger("host:")
		scope := sdktest.NewManagedScope(t, 8)

		var (
			early error
			open1 int
		)

		_, err := scope.Invoke(ctx, func(call runtime.CallContext) (runtime.Value, error) {
			res, _, err := open(call, ledger, "a")
			if err != nil {
				return none(err)
			}

			early = res.Close()
			open1 = ledger.OpenCount()

			return none(nil)
		})

		probe(t, "MS8", "the module closes an acquired resource through its handle before the scope closes",
			fmt.Sprintf("%s; early close: %s; open afterwards: %d; close: %s; %s",
				errName(err), errName(early), open1, errName(scope.Close()), state(ledger)))
	})

	t.Run("factory-fails", func(t *testing.T) {
		ledger := fake.NewLedger("host:")
		scope := sdktest.NewManagedScope(t, 1)

		var failed, next error

		_, err := scope.Invoke(ctx, func(call runtime.CallContext) (runtime.Value, error) {
			_, failed = sdk.AcquireHost(call, func() (*fake.Resource, error) { return nil, errProbe })
			_, _, next = open(call, ledger, "a")

			return none(nil)
		})

		probe(t, "MS9", "a factory fails under a budget of one, then another acquisition",
			fmt.Sprintf("%s; failed: %s; next: %s; close: %s; %s",
				errName(err), errName(failed), errName(next), errName(scope.Close()), state(ledger)))
	})

	t.Run("factory-panics", func(t *testing.T) {
		ledger := fake.NewLedger("host:")
		scope := sdktest.NewManagedScope(t, 1)

		var (
			recovered any
			next      error
		)

		_, err := scope.Invoke(ctx, func(call runtime.CallContext) (runtime.Value, error) {
			func() {
				defer func() { recovered = recover() }()

				_, _ = sdk.AcquireHost(call, func() (*fake.Resource, error) { panic(errProbe) })
			}()

			_, _, next = open(call, ledger, "a")

			return none(nil)
		})

		probe(t, "MS10", "a factory panics under a budget of one, then another acquisition",
			fmt.Sprintf("%s; panic reached the caller: %v; next: %s; close: %s; %s",
				errName(err), recovered != nil, errName(next), errName(scope.Close()), state(ledger)))
	})

	t.Run("derived-context", func(t *testing.T) {
		ledger := fake.NewLedger("host:")
		scope := sdktest.NewManagedScope(t, 8)

		type key struct{}

		var derivedErr, directErr, publishErr error

		_, err := scope.Invoke(ctx, func(call runtime.CallContext) (runtime.Value, error) {
			source := freshCursor{ledger.NewCursor("cursor", 3, 0)}

			_, derivedErr = runtime.OpenCursor(context.WithValue(call, key{}, 1), source)

			cursor, err := runtime.OpenCursor(call, source)
			directErr = err

			if err == nil {
				publishErr = cursor.Publish()
			}

			return none(nil)
		})

		probe(t, "MS11", "a fresh cursor opened through a context derived from the call context, then through the call context and published",
			fmt.Sprintf("%s; derived: %s; direct: %s; publish: %s; open before close: %d; close: %s; %s",
				errName(err), errName(derivedErr), errName(directErr), errName(publishErr),
				ledger.OpenCount(), errName(scope.Close()), state(ledger)))
	})

	t.Run("workers", func(t *testing.T) {
		ledger := fake.NewLedger("host:")
		scope := sdktest.NewManagedScope(t, 8)

		_, err := scope.Invoke(ctx, func(call runtime.CallContext) (runtime.Value, error) {
			var (
				wg   sync.WaitGroup
				mu   sync.Mutex
				errs []error
			)

			for i := 0; i < 8; i++ {
				wg.Add(1)

				go func() {
					defer wg.Done()

					_, _, err := open(call, ledger, fmt.Sprintf("w%d", i))

					mu.Lock()
					errs = append(errs, err)
					mu.Unlock()
				}()
			}

			wg.Wait()

			return none(errors.Join(errs...))
		})

		closeErr := scope.Close()
		final := ledger.Snapshot()

		probe(t, "MS12", "eight workers acquire concurrently and are joined before the call returns",
			fmt.Sprintf("%s; close: %s; closed %d; open %d; closed twice %d",
				errName(err), errName(closeErr), len(final.CloseOrder), final.Open, len(final.DoubleClosed())))
	})

	t.Run("two-scopes", func(t *testing.T) {
		ledger := fake.NewLedger("host:")
		first := sdktest.NewManagedScope(t, 8)
		second := sdktest.NewManagedScope(t, 8)
		res := newManaged(ledger, "a")

		var errFirst, errSecond error

		_, _ = first.Invoke(ctx, func(call runtime.CallContext) (runtime.Value, error) {
			errFirst = call.Adopt(res)

			return none(nil)
		})

		_, _ = second.Invoke(ctx, func(call runtime.CallContext) (runtime.Value, error) {
			errSecond = call.Adopt(res)

			return none(nil)
		})

		closeSecond := second.Close()
		openBetween := ledger.OpenCount()

		probe(t, "MS13", "one managed resource adopted by two scopes; the second scope closes first",
			fmt.Sprintf("first: %s; second: %s; open after the second closed: %d; closes: %s, %s; %s",
				errName(errFirst), errName(errSecond), openBetween, errName(closeSecond), errName(first.Close()), state(ledger)))
	})
}
