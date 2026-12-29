package harness

import (
	"context"
	"errors"
	"fmt"
	"time"

	ferret "github.com/MontFerret/ferret/v2"
	"github.com/MontFerret/ferret/v2/pkg/compiler"
	"github.com/MontFerret/ferret/v2/pkg/debugger"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/source"
	"github.com/MontFerret/ferret/v2/pkg/stdlib"
	"github.com/MontFerret/ferret/v2/pkg/vm"

	"github.com/MontFerret/ferret/v2/docs/maintainers/architecture/own-x1/experiments/internal/fake"
)

type (
	// Request describes one execution.
	Request struct {
		// Params are passed as runtime parameters (@name).
		Params map[string]runtime.Value

		// Inspect, for RunVM only, receives the live root value after Run
		// returned and before the result is closed. It models an embedder that
		// uses live values.
		Inspect func(root runtime.Value)

		Query string

		// EngineOptions, for RunEngine only, are added to the engine.
		EngineOptions []ferret.Option

		// Timeout, when positive, cancels the execution context after it elapses.
		Timeout time.Duration

		// Steps, for RunDebug with Abandon, is the number of steps taken
		// after the first stop before the session is closed.
		Steps int

		// Abandon, for RunDebug only, closes the debugging session after
		// Steps steps instead of running the query to its end.
		Abandon bool
	}

	// Outcome is what one execution did, as observed from outside the runtime.
	Outcome struct {
		// Err is the admission, execution or encoding error.
		Err error

		// CleanupErr is what closing the output (engine) or result (VM) reported.
		CleanupErr error

		// Output is the encoded JSON (engine) or the root's display form (VM).
		Output string

		// Panic is the recovered panic value, when the runtime let one escape.
		Panic string

		// Final is the ledger after everything was closed.
		Final fake.Snapshot

		// OpenAtReturn is the number of open resources when Run returned.
		OpenAtReturn int

		// OpenAtSettled is the number open after the output was collected and
		// closed (engine) or the result was closed (VM).
		OpenAtSettled int

		// OpenAtEnd is the number open after the session, plan and engine (or
		// the VM) were closed.
		OpenAtEnd int
	}
)

// Milestones recorded in the ledger's event log.
const (
	EventRunReturned = "run-returned"
	EventSettled     = "settled"
	EventEnd         = "end"
)

// NewEngine creates an engine that exposes the world's host functions.
func (w *World) NewEngine(opts ...ferret.Option) (*ferret.Engine, error) {
	opts = append(opts, ferret.WithFunctionsRegistrar(func(ns runtime.Namespace) {
		w.Register(ns.Function())
	}))

	return ferret.New(opts...)
}

// Finish waits for background work and records the final ledger state. It is
// for experiments that drive the engine themselves.
func (w *World) Finish(out Outcome) Outcome {
	return w.finish(out)
}

// RunEngine executes req through the public embedding API: engine, plan,
// session, output. Live values never leave this path; only encoded bytes do.
func (w *World) RunEngine(req Request) Outcome {
	return w.finish(w.runEngine(req))
}

func (w *World) runEngine(req Request) (out Outcome) {
	ctx, cancel := requestContext(req)
	defer cancel()

	defer recoverInto(&out)

	eng, err := w.NewEngine(req.EngineOptions...)
	if err != nil {
		out.Err = fmt.Errorf("engine: %w", err)

		return out
	}

	plan, err := eng.Compile(context.Background(), ferret.NewAnonymousSource(req.Query))
	if err != nil {
		out.Err = fmt.Errorf("compile: %w", errors.Join(err, eng.Close()))

		return out
	}

	opts := make([]ferret.SessionOption, 0, len(req.Params))
	for name, value := range req.Params {
		opts = append(opts, ferret.WithSessionRuntimeParam(name, value))
	}

	session, err := plan.NewSession(context.Background(), opts...)
	if err != nil {
		out.Err = fmt.Errorf("session: %w", errors.Join(err, plan.Close(), eng.Close()))

		return out
	}

	defer func() {
		out.CleanupErr = errors.Join(out.CleanupErr, session.Close(), plan.Close(), eng.Close())
	}()

	output, err := session.Run(ctx)

	w.Ledger.Mark(EventRunReturned)
	out.OpenAtReturn = w.Ledger.OpenCount()

	if err != nil {
		out.Err = err
	} else {
		content, collectErr := output.Collect(ctx)
		if content != nil {
			out.Output = string(content.Data)
		}

		out.Err = collectErr
		out.CleanupErr = output.Close()
	}

	w.Ledger.Mark(EventSettled)
	out.OpenAtSettled = w.Ledger.OpenCount()

	return out
}

// RunDebug executes req in a source-level debugging session: started,
// continued to its end and closed, or, with Request.Abandon, closed after
// Request.Steps steps. The debugger drives the VM in its retained-state mode, which is a
// different entry into the VM from an ordinary run.
func (w *World) RunDebug(req Request) Outcome {
	return w.finish(w.runDebug(req))
}

func (w *World) runDebug(req Request) (out Outcome) {
	ctx, cancel := requestContext(req)
	defer cancel()

	defer recoverInto(&out)

	eng, err := w.NewEngine(req.EngineOptions...)
	if err != nil {
		out.Err = fmt.Errorf("engine: %w", err)

		return out
	}

	plan, err := eng.CompileDebug(context.Background(), ferret.NewAnonymousSource(req.Query))
	if err != nil {
		out.Err = fmt.Errorf("compile: %w", errors.Join(err, eng.Close()))

		return out
	}

	opts := make([]ferret.SessionOption, 0, len(req.Params))
	for name, value := range req.Params {
		opts = append(opts, ferret.WithSessionRuntimeParam(name, value))
	}

	session, err := plan.NewDebugSession(context.Background(), opts...)
	if err != nil {
		out.Err = fmt.Errorf("session: %w", errors.Join(err, plan.Close(), eng.Close()))

		return out
	}

	defer func() {
		out.CleanupErr = errors.Join(out.CleanupErr, plan.Close(), eng.Close())
	}()

	event, err := session.Start(ctx)

	for steps := 0; err == nil && event != nil && !debugEnded(event.Reason); steps++ {
		if req.Abandon {
			if steps == req.Steps {
				break
			}

			event, err = session.StepOver(ctx)

			continue
		}

		event, err = session.Continue(ctx)
	}

	w.Ledger.Mark(EventRunReturned)
	out.OpenAtReturn = w.Ledger.OpenCount()

	switch {
	case err != nil:
		out.Err = err
	case event == nil:
		out.Err = errors.New("debugging session returned no event")
	case event.Error != nil:
		out.Err = event.Error
	case event.Output != nil:
		out.Output = string(event.Output.Data)
	}

	out.CleanupErr = session.Close()

	w.Ledger.Mark(EventSettled)
	out.OpenAtSettled = w.Ledger.OpenCount()

	return out
}

func debugEnded(reason debugger.Reason) bool {
	return reason == debugger.ReasonCompleted || reason == debugger.ReasonTerminated || reason == debugger.ReasonRuntimeError
}

// RunVM executes req through the low-level compiler and VM API, where the
// caller receives a live result and must close it.
func (w *World) RunVM(req Request) Outcome {
	return w.finish(w.runVM(req))
}

func (w *World) runVM(req Request) (out Outcome) {
	ctx, cancel := requestContext(req)
	defer cancel()

	defer recoverInto(&out)

	c, err := compiler.New()
	if err != nil {
		out.Err = fmt.Errorf("compiler: %w", err)

		return out
	}

	program, err := c.Compile(context.Background(), source.NewAnonymous(req.Query))
	if err != nil {
		out.Err = fmt.Errorf("compile: %w", err)

		return out
	}

	machine, err := vm.New(program)
	if err != nil {
		out.Err = fmt.Errorf("vm: %w", err)

		return out
	}

	defer func() {
		out.CleanupErr = errors.Join(out.CleanupErr, machine.Close())
	}()

	envOpts := []vm.EnvironmentOption{
		vm.WithNamespace(stdlib.New()),
		vm.WithFunctionsRegistrar(w.Register),
	}
	for name, value := range req.Params {
		envOpts = append(envOpts, vm.WithParam(name, value))
	}

	env, err := vm.NewEnvironment(envOpts)
	if err != nil {
		out.Err = fmt.Errorf("environment: %w", err)

		return out
	}

	result, err := machine.Run(ctx, env)

	w.Ledger.Mark(EventRunReturned)
	out.OpenAtReturn = w.Ledger.OpenCount()

	if err != nil {
		out.Err = err
	} else {
		root := result.Root()
		out.Output = root.String()

		if req.Inspect != nil {
			req.Inspect(root)
		}

		out.CleanupErr = result.Close()
	}

	w.Ledger.Mark(EventSettled)
	out.OpenAtSettled = w.Ledger.OpenCount()

	return out
}

// recoverInto records a panic that escaped the runtime instead of letting it
// abort the experiment.
func recoverInto(out *Outcome) {
	if r := recover(); r != nil {
		out.Panic = fmt.Sprint(r)
	}
}

func (w *World) finish(out Outcome) Outcome {
	w.Wait()
	w.Ledger.Mark(EventEnd)
	out.OpenAtEnd = w.Ledger.OpenCount()
	out.Final = w.Ledger.Snapshot()

	return out
}

func requestContext(req Request) (context.Context, context.CancelFunc) {
	if req.Timeout > 0 {
		return context.WithTimeout(context.Background(), req.Timeout)
	}

	return context.WithCancel(context.Background())
}
