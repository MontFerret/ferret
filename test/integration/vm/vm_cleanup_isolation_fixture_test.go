package vm_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log"
	"sync/atomic"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/compiler"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/vm"
	"github.com/MontFerret/ferret/v2/test/spec"
)

type (
	// cleanupFault configures how one private traversal fails: what its read
	// does and what its single release attempt does.
	cleanupFault struct {
		readPanic    any
		readErr      error
		cancel       func()
		releaseErr   error
		releasePanic any
		opens        int
		closes       int
	}

	// faultList is a list whose cursor is fresh, so every traversal of it is
	// a private operation that owes one release.
	faultList struct {
		*runtime.Array
		fault *cleanupFault
		// yield makes a clean cursor produce one item before it ends.
		yield bool
	}

	faultCursor struct {
		fault *cleanupFault
		items int
	}

	// surfaceProbe runs one private traversal of its source inside whichever
	// host callback the VM invokes on it.
	surfaceProbe struct {
		source runtime.Iterable
		inner  runtime.Iterable
	}

	emptyIterator struct{}

	// exhaustedObservable hands out a stream that is already exhausted, so a
	// wait on it completes and the VM closes the stream itself.
	exhaustedObservable struct {
		closeErr   error
		closePanic any
		closes     atomic.Int32
	}

	exhaustedStream struct {
		runtime.Stream
		closeErr error
	}

	// ownedResource is a closable value a run can return, which makes the
	// run's result its owner.
	ownedResource struct {
		closeErr error
		// identityFault, once set, makes the identity accessor panic, as a
		// host value can after its backend is gone.
		identityFault *atomic.Bool
		id            uint64
		closes        atomic.Int32
	}

	// lateFaultStream blocks its read until it is closed and panics then, so
	// its worker's fault exists only once teardown has closed the stream.
	lateFaultStream struct {
		reading chan struct{}
		closed  chan struct{}
		closes  atomic.Int32
	}

	lateFaultObservable struct {
		stream *lateFaultStream
	}

	// cleanupRunner runs one surface once over a list failing as fault says.
	cleanupRunner func(ctx context.Context, fault *cleanupFault) cleanupRun

	cleanupRun struct {
		recovered any
		err       error
		log       string
		reported  []error
	}
)

func newFaultList(fault *cleanupFault) *faultList {
	return &faultList{Array: runtime.NewArrayWith(runtime.NewInt(1)), fault: fault}
}

func (l *faultList) CursorGrant(context.Context) (runtime.CursorGrant, error) {
	return runtime.FreshCursor(func(context.Context) (runtime.Iterator, error) {
		l.fault.opens++

		cursor := &faultCursor{fault: l.fault}
		if l.yield {
			cursor.items = 1
		}

		return cursor, nil
	}), nil
}

func (c *faultCursor) Next(ctx context.Context) (runtime.Value, runtime.Value, error) {
	switch {
	case c.fault.readPanic != nil:
		panic(c.fault.readPanic)
	// A failure is joined with exhaustion so that it ends the traversal for
	// every consumer, including the list conversion that skips an isolated
	// item failure and reads on.
	case c.fault.readErr != nil:
		return runtime.None, runtime.None, errors.Join(c.fault.readErr, io.EOF)
	case c.fault.cancel != nil:
		c.fault.cancel()

		return runtime.None, runtime.None, errors.Join(ctx.Err(), io.EOF)
	case c.items > 0:
		c.items--

		return runtime.NewInt(1), runtime.NewInt(0), nil
	default:
		return runtime.None, runtime.None, io.EOF
	}
}

func (c *faultCursor) Close() error {
	c.fault.closes++

	if c.fault.releasePanic != nil {
		panic(c.fault.releasePanic)
	}

	return c.fault.releaseErr
}

func (p *surfaceProbe) traverse(ctx context.Context) error {
	return runtime.ForEach(ctx, p.source, func(ctx context.Context, _, _ runtime.Value) (runtime.Boolean, error) {
		if p.inner == nil {
			return runtime.True, nil
		}

		return runtime.True, runtime.ForEach(ctx, p.inner, func(context.Context, runtime.Value, runtime.Value) (runtime.Boolean, error) {
			return runtime.True, nil
		})
	})
}

func (p *surfaceProbe) Query(ctx context.Context, _ runtime.Query) (runtime.List, error) {
	if err := p.traverse(ctx); err != nil {
		return nil, err
	}

	return runtime.NewArray(0), nil
}

func (p *surfaceProbe) QueryOne(ctx context.Context, query runtime.Query) (runtime.Value, error) {
	return runtime.DefaultQueryOne(ctx, query, p.Query)
}

func (p *surfaceProbe) QueryCount(ctx context.Context, query runtime.Query) (runtime.Int, error) {
	return runtime.DefaultQueryCount(ctx, query, p.Query)
}

func (p *surfaceProbe) QueryExists(ctx context.Context, query runtime.Query) (runtime.Boolean, error) {
	return runtime.DefaultQueryExists(ctx, query, p.Query)
}

func (p *surfaceProbe) Dispatch(ctx context.Context, _ runtime.DispatchEvent) error {
	return p.traverse(ctx)
}

func (p *surfaceProbe) Subscribe(ctx context.Context, _ runtime.Subscription) (runtime.Stream, error) {
	if err := p.traverse(ctx); err != nil {
		return nil, err
	}

	messages := make(chan runtime.Message)
	close(messages)

	return &panicPolicyStream{messages: messages, closeCount: new(atomic.Int32)}, nil
}

func (p *surfaceProbe) Iterate(ctx context.Context) (runtime.Iterator, error) {
	if err := p.traverse(ctx); err != nil {
		return nil, err
	}

	return emptyIterator{}, nil
}

func (p *surfaceProbe) String() string      { return "surface-probe" }
func (p *surfaceProbe) Hash() uint64        { return runtime.NewString("surface-probe").Hash() }
func (p *surfaceProbe) Copy() runtime.Value { return p }

func (o *exhaustedObservable) Subscribe(context.Context, runtime.Subscription) (runtime.Stream, error) {
	messages := make(chan runtime.Message)
	close(messages)

	stream := &panicPolicyStream{messages: messages, closePanic: o.closePanic, closeCount: &o.closes}
	return exhaustedStream{Stream: stream, closeErr: o.closeErr}, nil
}

func (s exhaustedStream) Close() error {
	if err := s.Stream.Close(); err != nil {
		return err
	}
	return s.closeErr
}

func (o *exhaustedObservable) String() string      { return "exhausted-observable" }
func (o *exhaustedObservable) Hash() uint64        { return runtime.NewString("exhausted-observable").Hash() }
func (o *exhaustedObservable) Copy() runtime.Value { return o }

func newLateFaultObservable() *lateFaultObservable {
	return &lateFaultObservable{stream: &lateFaultStream{reading: make(chan struct{}), closed: make(chan struct{})}}
}

func (s *lateFaultStream) Read(context.Context) <-chan runtime.Message {
	close(s.reading)
	<-s.closed

	panic("late read panic")
}

func (s *lateFaultStream) Close() error {
	if s.closes.Add(1) == 1 {
		close(s.closed)
	}

	return nil
}

func (o *lateFaultObservable) Subscribe(context.Context, runtime.Subscription) (runtime.Stream, error) {
	return o.stream, nil
}

func (o *lateFaultObservable) String() string      { return "late-fault-observable" }
func (o *lateFaultObservable) Hash() uint64        { return runtime.NewString("late-fault-observable").Hash() }
func (o *lateFaultObservable) Copy() runtime.Value { return o }

func (r *ownedResource) String() string      { return "owned-resource" }
func (r *ownedResource) Hash() uint64        { return r.id }
func (r *ownedResource) Copy() runtime.Value { return r }

func (r *ownedResource) ResourceID() uint64 {
	if r.identityFault != nil && r.identityFault.Load() {
		panic("identity lookup panicked")
	}

	return r.id
}

func (r *ownedResource) Close() error {
	r.closes.Add(1)

	return r.closeErr
}

func (emptyIterator) Next(context.Context) (runtime.Value, runtime.Value, error) {
	return runtime.None, runtime.None, io.EOF
}

// cleanupSurface is one way a raw VM reaches host code with its context.
type cleanupSurface struct {
	// subject builds the parameter the query reads from the traversed list.
	subject func(source *faultList) runtime.Value
	name    string
	query   string
}

func probeOf(source *faultList) runtime.Value { return &surfaceProbe{source: source} }

func cleanupSurfaces() []cleanupSurface {
	return []cleanupSurface{
		{name: "function", query: `RETURN PROBE(@src)`, subject: probeOf},
		{name: "query", query: `RETURN QUERY "x" IN @src USING css`, subject: probeOf},
		{name: "dispatch", query: `RETURN DISPATCH "click" IN @src`, subject: probeOf},
		{name: "subscribe", query: "LET obs = @src\nRETURN WAITFOR EVENT \"test\" IN obs", subject: probeOf},
		{name: "grouped subscribe", query: "LET obs = @src\nRETURN WAITFOR EVENT ANY { \"a\" IN obs }", subject: probeOf},
		{name: "iterator", query: `FOR x IN @src RETURN x`, subject: probeOf},
		{name: "conversion", query: `RETURN @src..3`, subject: func(source *faultList) runtime.Value { return source }},
	}
}

func cleanupLevels() map[string]compiler.OptimizationLevel {
	return map[string]compiler.OptimizationLevel{
		"none":  compiler.None,
		"basic": compiler.Basic,
		"full":  compiler.Full,
	}
}

func compilerFull() compiler.OptimizationLevel { return compiler.Full }

func cleanupPolicies() map[string]vm.PanicPolicy {
	return map[string]vm.PanicPolicy{
		"recover":   vm.PanicRecover,
		"propagate": vm.PanicPropagate,
	}
}

// probeFunction is the host function of the function surface.
func probeFunction(ctx runtime.CallContext, args ...runtime.Value) (runtime.Value, error) {
	probe, ok := args[0].(*surfaceProbe)
	if !ok {
		return runtime.None, errors.New("PROBE expects a probe")
	}

	return runtime.None, probe.traverse(ctx)
}

// captureStandardLog redirects the standard Go logger, the fallback of the
// cleanup reporter. This package cannot reach the internal fallback seam.
func captureStandardLog(t *testing.T) *bytes.Buffer {
	t.Helper()

	var buffer bytes.Buffer

	previous, flags := log.Writer(), log.Flags()

	log.SetOutput(&buffer)
	log.SetFlags(0)
	t.Cleanup(func() {
		log.SetOutput(previous)
		log.SetFlags(flags)
	})

	return &buffer
}

func newCleanupVM(t *testing.T, query string, level compiler.OptimizationLevel, opts ...vm.Option) *vm.VM {
	t.Helper()

	program, err := spec.Compile(query, level)
	if err != nil {
		t.Fatalf("compile %q: %v", query, err)
	}

	instance, err := vm.NewWith(program, opts...)
	if err != nil {
		t.Fatalf("create VM: %v", err)
	}

	t.Cleanup(func() { _ = instance.Close() })

	return instance
}

func cleanupEnv(t *testing.T, subject runtime.Value) *vm.Environment {
	t.Helper()

	env, err := vm.NewEnvironment([]vm.EnvironmentOption{
		vm.WithNamespace(spec.Stdlib()),
		vm.WithFunction("PROBE", probeFunction),
		vm.WithParams(map[string]runtime.Value{"src": subject}),
	})
	if err != nil {
		t.Fatalf("create environment: %v", err)
	}

	return env
}

// runGuarded runs instance once and recovers a propagated panic.
func runGuarded(ctx context.Context, instance *vm.VM, env *vm.Environment) (recovered any, runErr error) {
	defer func() { recovered = recover() }()

	result, runErr := instance.Run(ctx, env)
	if result != nil {
		runErr = errors.Join(runErr, result.Close())
	}

	return nil, runErr
}

// runCleanupSurface runs one surface once with a recording reporter and the
// standard logger captured.
func runCleanupSurface(
	t *testing.T,
	ctx context.Context,
	surface cleanupSurface,
	level compiler.OptimizationLevel,
	policy vm.PanicPolicy,
	subject runtime.Value,
) cleanupRun {
	t.Helper()

	var run cleanupRun

	output := captureStandardLog(t)
	instance := newCleanupVM(t, surface.query, level,
		vm.WithPanicPolicy(policy),
		vm.WithCleanupErrorReporter(func(err error) { run.reported = append(run.reported, err) }),
	)

	run.recovered, run.err = runGuarded(ctx, instance, cleanupEnv(t, subject))
	run.log = output.String()

	return run
}

// errorLeaves flattens err into its leaf errors in order.
func errorLeaves(err error) []error {
	switch cause := err.(type) {
	case nil:
		return nil
	case interface{ Unwrap() []error }:
		var leaves []error
		for _, child := range cause.Unwrap() {
			leaves = append(leaves, errorLeaves(child)...)
		}

		return leaves
	case interface{ Unwrap() error }:
		if inner := cause.Unwrap(); inner != nil {
			return errorLeaves(inner)
		}
	}

	return []error{err}
}

// leafIndex returns the position of the first leaf of err that is target.
func leafIndex(err, target error) int {
	for i, leaf := range errorLeaves(err) {
		if leaf == target {
			return i
		}
	}

	return -1
}
