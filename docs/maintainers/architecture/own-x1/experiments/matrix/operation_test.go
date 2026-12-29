package matrix

import (
	"context"
	"errors"
	"fmt"
	"io"
	"testing"

	ferret "github.com/MontFerret/ferret/v2"
	"github.com/MontFerret/ferret/v2/pkg/compiler"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/source"
	"github.com/MontFerret/ferret/v2/pkg/stdlib"
	"github.com/MontFerret/ferret/v2/pkg/vm"

	"github.com/MontFerret/ferret/v2/docs/maintainers/architecture/own-x1/experiments/internal/fake"
	"github.com/MontFerret/ferret/v2/docs/maintainers/architecture/own-x1/experiments/internal/harness"
)

// This file was added after the independent assessment was committed. The
// cleanup matrix follows resources that a host function returns. These probes
// follow a different owner: an operation that opens an iterator for its own
// use, such as runtime.ForEach or a FOR loop, and has to let go of it again.
// The contemporary revision changed that code, so the probes run on every
// build and write one "#extra operation" line each.

// hostIterable is a host value that can be iterated. open decides what a
// traversal receives.
type hostIterable struct {
	open func() runtime.Iterator
}

func (h hostIterable) Iterate(context.Context) (runtime.Iterator, error) { return h.open(), nil }
func (hostIterable) String() string                                      { return "<host-iterable>" }
func (hostIterable) Hash() uint64                                        { return 0x51ed270b }
func (h hostIterable) Copy() runtime.Value                               { return h }
func (hostIterable) MarshalJSON() ([]byte, error)                        { return []byte(`"<host-iterable>"`), nil }

// countdown yields left integers and closes res when it is closed.
type countdown struct {
	res  *fake.Resource
	left int
}

func (it *countdown) Next(context.Context) (runtime.Value, runtime.Value, error) {
	if it.left == 0 {
		return runtime.None, runtime.None, io.EOF
	}

	it.left--

	return runtime.NewInt(it.left), runtime.NewInt(it.left), nil
}

func (it *countdown) Close() error { return it.res.Close() }

// view lends an iterator: it forwards Next and has no Close.
type view struct{ inner runtime.Iterator }

func (v view) Next(ctx context.Context) (runtime.Value, runtime.Value, error) {
	return v.inner.Next(ctx)
}

func operation(t *testing.T, id, what, observed string) {
	t.Helper()
	t.Log("#extra " + fmt.Sprintf("operation | %-4s | %s | %s", id, what, observed))
}

func closes(ledger *fake.Ledger, name string) string {
	switch n := ledger.Snapshot().CloseCalls[name]; n {
	case 0:
		return "left open"
	case 1:
		return "closed once"
	default:
		return fmt.Sprintf("closed %d times", n)
	}
}

// forEach runs runtime.ForEach and reports how it ended.
func forEach(source runtime.Iterable, predicate runtime.Predicate) (outcome string) {
	defer func() {
		if recover() != nil {
			outcome = "panic reached the caller"
		}
	}()

	if err := runtime.ForEach(context.Background(), source, predicate); err != nil {
		return "error returned"
	}

	return "no error"
}

func TestOperationForEach(t *testing.T) {
	next := func(context.Context, runtime.Value, runtime.Value) (runtime.Boolean, error) {
		return runtime.True, nil
	}

	fresh := func(ledger *fake.Ledger, opts ...fake.Option) hostIterable {
		return hostIterable{open: func() runtime.Iterator {
			return &countdown{res: ledger.Open("cursor", opts...), left: 3}
		}}
	}

	ledger := fake.NewLedger("host:")
	outcome := forEach(fresh(ledger), next)
	operation(t, "OP1", "ForEach over a cursor it opened, to the end", outcome+"; cursor "+closes(ledger, "cursor"))

	ledger = fake.NewLedger("host:")
	outcome = forEach(fresh(ledger), func(context.Context, runtime.Value, runtime.Value) (runtime.Boolean, error) {
		return runtime.False, errProbeOperation
	})
	operation(t, "OP2", "ForEach whose callback returns an error", outcome+"; cursor "+closes(ledger, "cursor"))

	ledger = fake.NewLedger("host:")
	outcome = forEach(fresh(ledger), func(context.Context, runtime.Value, runtime.Value) (runtime.Boolean, error) {
		panic(errProbeOperation)
	})
	operation(t, "OP3", "ForEach whose callback panics", outcome+"; cursor "+closes(ledger, "cursor"))

	ledger = fake.NewLedger("host:")
	outcome = forEach(fresh(ledger, fake.WithClosePanic()), next)
	operation(t, "OP4", "ForEach over a cursor whose Close panics", outcome+"; cursor "+closes(ledger, "cursor"))

	ledger = fake.NewLedger("host:")
	_, err := runtime.ToList(context.Background(), fresh(ledger))
	outcome = "no error"

	if err != nil {
		outcome = "error returned"
	}

	operation(t, "OP9", "ToList over a cursor it opened, to the end", outcome+"; cursor "+closes(ledger, "cursor"))
}

// TestOperationAdoptTwice hands one closer to a live result twice, as an
// embedder of the low-level API may when two values share a resource.
func TestOperationAdoptTwice(t *testing.T) {
	c, err := compiler.New()
	if err != nil {
		t.Fatal(err)
	}

	program, err := c.Compile(context.Background(), source.NewAnonymous(`RETURN 1`))
	if err != nil {
		t.Fatal(err)
	}

	machine, err := vm.New(program)
	if err != nil {
		t.Fatal(err)
	}

	env, err := vm.NewEnvironment([]vm.EnvironmentOption{vm.WithNamespace(stdlib.New())})
	if err != nil {
		t.Fatal(errors.Join(err, machine.Close()))
	}

	result, err := machine.Run(context.Background(), env)
	if err != nil {
		t.Fatal(errors.Join(err, machine.Close()))
	}

	ledger := fake.NewLedger("host:")
	res := ledger.Open("shared")

	result.AdoptCloser(res)
	result.AdoptCloser(res)

	closeErr := errors.Join(result.Close(), machine.Close())
	outcome := "no error"

	if closeErr != nil {
		outcome = "error returned"
	}

	operation(t, "OP10", "one closer adopted twice by a live result, then the result closes",
		outcome+"; resource "+closes(ledger, "shared"))
}

var errProbeOperation = errors.New("probe")

// runQuery runs query on an engine that exposes one host function, SOURCE.
// SOURCE reports acquired to the runtime before it returns source, which
// registers them on a build that offers acquisition-site registration and
// does nothing on the others.
func runQuery(t *testing.T, source runtime.Value, query string, acquired ...io.Closer) error {
	t.Helper()

	eng, err := ferret.New(ferret.WithFunctionsRegistrar(func(ns runtime.Namespace) {
		ns.Function().A0().Add("SOURCE", func(ctx callContext) (runtime.Value, error) {
			for _, closer := range acquired {
				harness.Acquire(ctx, closer)
			}

			return source, nil
		})
	}))
	if err != nil {
		t.Fatal(err)
	}

	ctx := context.Background()

	plan, err := eng.Compile(ctx, ferret.NewAnonymousSource(query))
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

	return errors.Join(runErr, session.Close(), plan.Close(), eng.Close())
}

func ended(err error) string {
	if err != nil {
		return "run failed: " + err.Error()
	}

	return "run succeeded"
}

// TestOperationLoop asks what a FOR loop does to an iterator that the host
// keeps for itself and only lends to the query.
func TestOperationLoop(t *testing.T) {
	const query = `FOR x IN SOURCE() RETURN x`

	ledger := fake.NewLedger("host:")
	kept := &countdown{res: ledger.Open("host:kept"), left: 3}
	err := runQuery(t, hostIterable{open: func() runtime.Iterator { return kept }}, query)
	operation(t, "OP5", "FOR over an iterator the host keeps, handed out with its Close method",
		ended(err)+"; the host's iterator "+closes(ledger, "host:kept"))

	ledger = fake.NewLedger("host:")
	kept = &countdown{res: ledger.Open("host:kept"), left: 3}
	err = runQuery(t, hostIterable{open: func() runtime.Iterator { return view{kept} }}, query)
	operation(t, "OP6", "FOR over an iterator the host keeps, handed out as a view without Close",
		ended(err)+"; the host's iterator "+closes(ledger, "host:kept"))
}

// selfCursor is a resource that is its own iterator: Iterate returns the
// value itself, so a traversal opens nothing and has nothing of its own to
// release. Its Close reaches the resource directly.
type selfCursor struct {
	res  *fake.Resource
	left int
}

func (c *selfCursor) Iterate(context.Context) (runtime.Iterator, error) { return c, nil }

func (c *selfCursor) Next(context.Context) (runtime.Value, runtime.Value, error) {
	if c.left == 0 {
		return runtime.None, runtime.None, io.EOF
	}

	c.left--

	return runtime.NewInt(c.left), runtime.NewInt(c.left), nil
}

func (c *selfCursor) Close() error                 { return c.res.Close() }
func (c *selfCursor) String() string               { return "<self-cursor>" }
func (c *selfCursor) Hash() uint64                 { return 0x51ed270c }
func (c *selfCursor) Copy() runtime.Value          { return c }
func (c *selfCursor) MarshalJSON() ([]byte, error) { return []byte(`"<self-cursor>"`), nil }

// handleCursor is the same resource behind a handle: what is registered is
// the resource, and the handle's Close goes through that registration when
// there is one.
type handleCursor struct{ selfCursor }

func (c *handleCursor) Iterate(context.Context) (runtime.Iterator, error) { return c, nil }
func (c *handleCursor) Close() error                                      { return c.res.Release() }
func (c *handleCursor) Copy() runtime.Value                               { return c }

// TestOperationSelfIterating asks what a traversal does to a resource that is
// its own iterator. The host function that creates the resource reports the
// acquisition.
func TestOperationSelfIterating(t *testing.T) {
	probes := []struct{ id, what, query string }{
		{"OP13", "FOR over a resource that is its own iterator", `LET c = SOURCE() FOR x IN c RETURN x`},
		{"OP14", "TO_ARRAY of a resource that is its own iterator", `LET c = SOURCE() RETURN TO_ARRAY(c)`},
		{"OP15", "COUNT of a resource that is its own iterator", `LET c = SOURCE() RETURN COUNT(c)`},
	}

	for _, probe := range probes {
		ledger := fake.NewLedger("host:")
		self := &selfCursor{res: ledger.Open("self"), left: 3}
		err := runQuery(t, self, probe.query, self)
		operation(t, probe.id, probe.what, ended(err)+"; the resource "+closes(ledger, "self"))
	}

	ledger := fake.NewLedger("host:")
	handle := &handleCursor{selfCursor{res: ledger.Open("self"), left: 3}}
	err := runQuery(t, handle, probes[0].query, handle.res)
	operation(t, "OP16", "FOR over the same resource behind a handle whose Close goes through its registration",
		ended(err)+"; the resource "+closes(ledger, "self"))
}
