package vm

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"

	"github.com/MontFerret/ferret/v2/pkg/bytecode"
	"github.com/MontFerret/ferret/v2/pkg/internal/cleanup"
	"github.com/MontFerret/ferret/v2/pkg/internal/debugpoint"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/vm/internal/mem"
)

type (
	// DebugStopReason identifies why an incremental VM execution stopped.
	DebugStopReason uint8
	// DebugResumeMode selects the stepping behavior for a resumed execution.
	DebugResumeMode uint8
	// DebugExecutionStatus reports the incremental execution lifecycle state.
	DebugExecutionStatus uint8

	// DebugBreakpointPredicate reports whether execution should stop at pc.
	// The VM invokes it synchronously at source points. It must be inexpensive
	// and must not inspect or re-enter execution. Returning true commits a
	// breakpoint stop. A nil predicate disables breakpoint checks.
	DebugBreakpointPredicate func(pc int) bool

	// DebugExecutionEvent reports one incremental VM stop or terminal event.
	DebugExecutionEvent struct {
		Point  *bytecode.DebugPoint
		Result *Result
		Error  error
		Reason DebugStopReason
		Depth  int
	}

	// DebugLocal exposes one VM binding visible at the current source location.
	DebugLocal struct {
		Value   runtime.Value
		Name    string
		Mutable bool
	}

	// DebugFrame describes one retained VM frame.
	DebugFrame struct {
		Name       string
		FunctionID bytecode.FunctionID
		PC         int
	}

	// DebugExecution controls one retained-state execution of a debug-enabled
	// program. Resume calls must be serialized. RequestPause and Close are safe to
	// call concurrently with execution.
	DebugExecution interface {
		Start(context.Context) (*DebugExecutionEvent, error)
		// Resume calls admitted, when non-nil, exactly once after accepting the
		// paused stop and before executing or terminating it. A rejected resume
		// leaves the stop intact. The callback must not re-enter execution.
		Resume(ctx context.Context, mode DebugResumeMode, breakpoints DebugBreakpointPredicate, admitted func()) (*DebugExecutionEvent, error)
		RequestPause()
		Status() DebugExecutionStatus
		Locals() ([]DebugLocal, error)
		Params() runtime.Params
		Frames() ([]DebugFrame, error)
		Close() error
	}

	// DebugFrameInspector optionally exposes bindings for retained caller frames.
	// Frame indexes follow DebugExecution.Frames: zero is the current frame and
	// larger indexes walk callers from nearest to farthest.
	DebugFrameInspector interface {
		FrameLocals(frame int) ([]DebugLocal, error)
	}

	debugExecution struct {
		terminalErr    error
		closeErr       error
		vm             *VM
		env            *Environment
		current        *bytecode.DebugPoint
		points         debugpoint.Index
		control        debugControl
		mu             sync.Mutex
		pauseRequested atomic.Bool
		status         DebugExecutionStatus
	}
)

const (
	DebugStopEntry DebugStopReason = iota
	DebugStopBreakpoint
	DebugStopStep
	DebugStopPause
	DebugStopRuntimeError
	DebugStopCompleted
	DebugStopTerminated
)

const (
	DebugResumeContinue DebugResumeMode = iota
	DebugResumeStepIn
	DebugResumeStepOver
	DebugResumeStepOut
)

const (
	DebugExecutionNew DebugExecutionStatus = iota
	DebugExecutionPaused
	DebugExecutionRunning
	DebugExecutionCompleted
	DebugExecutionTerminated
	DebugExecutionClosed
)

// NewDebugExecution creates an incremental execution for a program compiled
// with debugger metadata.
func NewDebugExecution(instance *VM, env *Environment) (DebugExecution, error) {
	if instance == nil || instance.closed {
		return nil, runtime.Error(runtime.ErrInvalidOperation, "vm is closed")
	}

	if len(instance.program.Metadata.DebugPoints) == 0 {
		return nil, runtime.Error(runtime.ErrInvalidOperation, "program has no debugger metadata")
	}

	if err := bytecode.ValidateProgram(instance.program); err != nil {
		return nil, err
	}

	if instance.sourcePointObserver != nil {
		return nil, runtime.Error(runtime.ErrInvalidOperation, "vm is already configured for debugging")
	}

	if env == nil {
		env = noopEnv
	}

	points, err := debugpoint.New(instance.program.Metadata.DebugPoints)
	if err != nil {
		return nil, runtime.Errorf(runtime.ErrInvalidOperation, "invalid debug points: %s", err)
	}

	exec := &debugExecution{
		vm:     instance,
		env:    env,
		points: points,
		status: DebugExecutionNew,
	}
	exec.control = debugControl{
		owner: exec,
	}

	instance.sourcePointObserver = &exec.control

	return exec, nil
}

// Start begins execution and stops at the first executable source location.
func (d *debugExecution) Start(ctx context.Context) (*DebugExecutionEvent, error) {
	if err := validateOperationContext(ctx); err != nil {
		return nil, err
	}

	d.mu.Lock()
	defer d.mu.Unlock()

	if d.status != DebugExecutionNew {
		return nil, runtime.Error(runtime.ErrInvalidOperation, "debug execution has already started")
	}

	if err := d.vm.state.startRun(d.env); err != nil {
		d.status = DebugExecutionTerminated

		return nil, err
	}

	if err := warmup(d.vm, d.env); err != nil {
		d.terminalErr = d.vm.state.wrapRuntimeError(err)
		d.status = DebugExecutionPaused

		return &DebugExecutionEvent{Reason: DebugStopRuntimeError, Error: d.terminalErr}, nil
	}

	d.control.entry = true

	return d.runLocked(ctx)
}

// Resume continues a paused execution according to mode and the breakpoint predicate.
func (d *debugExecution) Resume(ctx context.Context, mode DebugResumeMode, breakpoints DebugBreakpointPredicate, admitted func()) (*DebugExecutionEvent, error) {
	if err := validateOperationContext(ctx); err != nil {
		return nil, err
	}

	d.mu.Lock()
	defer d.mu.Unlock()

	if d.status != DebugExecutionPaused {
		return nil, runtime.Error(runtime.ErrInvalidOperation, "debug execution is not paused")
	}

	if admitted != nil {
		admitted()
	}

	if d.terminalErr != nil {
		return d.terminate(d.terminalErr, nil, 0), nil
	}

	d.control.mode = mode
	d.control.breakpoints = breakpoints
	d.control.startDepth = d.vm.state.frames.Len()

	if d.current != nil {
		d.control.skip = true
		d.control.skipPC = d.current.PC
		d.control.skipDepth = d.control.startDepth
	}

	return d.runLocked(ctx)
}

// RequestPause asks a running execution to pause at its next debug point.
func (d *debugExecution) RequestPause() {
	if d != nil {
		d.pauseRequested.Store(true)
	}
}

func (d *debugExecution) Status() DebugExecutionStatus {
	if d == nil {
		return DebugExecutionClosed
	}

	d.mu.Lock()
	defer d.mu.Unlock()

	return d.status
}

// Locals returns values for bindings visible at the current stop.
func (d *debugExecution) Locals() ([]DebugLocal, error) {
	return d.FrameLocals(0)
}

// FrameLocals returns values for bindings visible in one paused frame.
func (d *debugExecution) FrameLocals(frame int) ([]DebugLocal, error) {
	d.mu.Lock()
	defer d.mu.Unlock()

	if d.status != DebugExecutionPaused {
		return nil, runtime.Error(runtime.ErrInvalidOperation, "debug execution is not paused at a source location")
	}

	if frame < 0 {
		return nil, runtime.Error(runtime.ErrInvalidArgument, "debug frame index must not be negative")
	}

	point := d.current
	registers := []runtime.Value(d.vm.state.registers)

	if frame > 0 {
		callers := d.vm.state.frames.DebugTraceEntries()
		index := frame - 1
		if index >= len(callers) {
			return nil, runtime.Errorf(runtime.ErrNotFound, "debug frame %d", frame)
		}

		caller := callers[index]
		point = d.points.NearestBeforeOrAtInFunction(caller.FunctionID, caller.PC)
		registers = caller.Registers
	}

	if point == nil {
		return nil, runtime.Errorf(runtime.ErrNotFound, "debug frame %d has no source location", frame)
	}

	out := make([]DebugLocal, 0, len(point.Bindings))
	for _, binding := range point.Bindings {
		value, err := d.debugBindingValue(registers, binding.Register)
		if err != nil {
			return nil, err
		}

		if binding.Cell {
			if handle, ok := value.(mem.CellHandle); ok {
				if cellValue, exists := d.vm.state.cells.Get(handle); exists {
					value = cellValue
				}
			}
		}

		out = append(out, DebugLocal{Name: binding.Name, Value: value, Mutable: binding.Mutable})
	}

	return out, nil
}

func (d *debugExecution) debugBindingValue(
	registers []runtime.Value,
	operand bytecode.Operand,
) (runtime.Value, error) {
	switch {
	case operand.IsRegister():
		index := int(operand)
		if index < 0 || index >= len(registers) {
			return nil, runtime.Errorf(runtime.ErrUnexpected, "debug binding register %d is unavailable", index)
		}

		return normalizeValue(registers[index]), nil
	case operand.IsConstant():
		index := operand.Constant()
		if index < 0 || index >= len(d.vm.program.Constants) {
			return nil, runtime.Errorf(runtime.ErrUnexpected, "debug binding constant %d is unavailable", index)
		}

		return normalizeValue(d.vm.program.Constants[index]), nil
	default:
		return runtime.None, nil
	}
}

// Params returns the bound host parameters for the current execution.
func (d *debugExecution) Params() runtime.Params {
	d.mu.Lock()
	defer d.mu.Unlock()

	out := runtime.NewParams()

	if d.env != nil {
		for name, value := range d.env.Params {
			out[name] = value
		}
	}

	return out
}

// Frames returns the current frame followed by callers from nearest to farthest.
func (d *debugExecution) Frames() ([]DebugFrame, error) {
	d.mu.Lock()
	defer d.mu.Unlock()

	if d.status != DebugExecutionPaused {
		return nil, runtime.Error(runtime.ErrInvalidOperation, "debug execution is not paused")
	}

	currentID := d.vm.state.frames.CurrentFunctionID()
	currentPC := d.vm.state.pc
	name := d.functionName(currentID)

	if d.current != nil {
		currentID = d.current.FunctionID
		currentPC = d.current.PC
		name = d.functionName(currentID)
	}

	out := []DebugFrame{{Name: name, FunctionID: currentID, PC: currentPC}}
	for _, trace := range d.vm.state.frames.DebugTraceEntries() {
		out = append(out, DebugFrame{
			Name:       d.functionName(trace.FunctionID),
			FunctionID: trace.FunctionID,
			PC:         trace.PC,
		})
	}

	return out, nil
}

func (d *debugExecution) runLocked(ctx context.Context) (event *DebugExecutionEvent, err error) {
	d.status = DebugExecutionRunning

	state := &d.vm.state

	defer func() {
		if recovered := recover(); recovered != nil {
			// The cleanup failures the panic left behind belong to this
			// stop, not to the stored result of Close.
			d.terminalErr = state.runtimeErrorFromPanic(recovered)
			stopErr := cleanup.WithFailures(d.terminalErr, joinCleanup(state.takePendingCleanup(), state.route.take()))
			d.status = DebugExecutionPaused
			d.current = d.errorPoint()
			event = &DebugExecutionEvent{Reason: DebugStopRuntimeError, Error: stopErr, Depth: state.frames.Len(), Point: d.current}
			err = nil
		}
	}()

	if d.vm.plan.hostReachable {
		// Each resumption has a new context. A pause seals this command's
		// route and carries its recorded failures with the execution.
		ctx = state.route.resolve(ctx, d.vm.config.cleanupErrorReporter)
	}

	root, action, runErr := d.vm.runCore(ctx, nil, true)

	if isExecutionCancellation(runErr) {
		point, depth := d.errorPoint(), state.frames.Len()

		return d.terminate(runErr, point, depth), nil
	}

	if runErr != nil {
		d.terminalErr = state.wrapRuntimeError(runErr)
		stopErr := d.terminalErr
		state.pendingCleanup = joinCleanup(state.pendingCleanup, state.route.take())
		if state.pendingCleanup != nil {
			stopErr = state.wrapRuntimeError(cleanup.WithPriorFailures(runErr, state.pendingCleanup))
			state.pendingCleanup = nil
		}
		d.status = DebugExecutionPaused
		d.current = d.errorPoint()

		return &DebugExecutionEvent{Reason: DebugStopRuntimeError, Error: stopErr, Point: d.current, Depth: state.frames.Len()}, nil
	}

	switch action {
	case sourcePointPause:
		state.pendingCleanup = joinCleanup(state.pendingCleanup, state.route.take())
		d.status = DebugExecutionPaused

		return &DebugExecutionEvent{Reason: d.control.reason, Point: d.current, Depth: state.frames.Len()}, nil
	case sourcePointTerminate:
		return d.terminate(nil, d.current, state.frames.Len()), nil
	}

	result := state.finishRun(root)
	d.status = DebugExecutionCompleted
	d.current = nil

	return &DebugExecutionEvent{Reason: DebugStopCompleted, Result: result}, nil
}

// terminate tears the execution down. The failures of the teardown and those
// its private operations recorded are joined after err in the event. Only the
// teardown's own failures are retained for Close: a clean cancellation must
// not make a later Close fail with the execution's termination cause.
func (d *debugExecution) terminate(err error, point *bytecode.DebugPoint, depth int) *DebugExecutionEvent {
	state := &d.vm.state
	pending := state.takePendingCleanup()
	if route := state.route.owned; route != nil {
		pending = joinCleanup(pending, route.scope.Take())
	}
	err = cleanup.WithPriorFailures(err, pending)
	closeErr := state.endRunWithError()
	d.closeErr = joinCleanup(d.closeErr, closeErr)
	err = cleanup.WithFailures(err, state.route.take())
	err = cleanup.WithCloseFailures(err, closeErr)

	d.status = DebugExecutionTerminated

	return &DebugExecutionEvent{Reason: DebugStopTerminated, Error: err, Point: point, Depth: depth}
}

func (d *debugExecution) errorPoint() *bytecode.DebugPoint {
	state := &d.vm.state
	pc := state.errorPC()
	if state.hasFail {
		pc = state.failure.debugPC
	}

	return d.points.NearestBeforeOrAtInFunction(state.frames.CurrentFunctionID(), pc)
}

func (d *debugExecution) functionName(functionID bytecode.FunctionID) string {
	if !functionID.InRange(len(d.vm.program.Functions.UserDefined)) {
		return "<main>"
	}

	name := d.vm.program.Functions.UserDefined[functionID].DisplayName
	if name == "" {
		name = d.vm.program.Functions.UserDefined[functionID].Name
	}

	return name
}

// Close releases retained execution state and permanently closes the VM.
func (d *debugExecution) Close() error {
	if d == nil {
		return nil
	}

	d.mu.Lock()
	defer d.mu.Unlock()

	if d.status == DebugExecutionClosed {
		return d.closeErr
	}

	if d.vm != nil {
		d.closeErr = errors.Join(d.closeErr, d.vm.Close())
	}

	d.status = DebugExecutionClosed

	return d.closeErr
}
