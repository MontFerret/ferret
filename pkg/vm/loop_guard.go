package vm

import (
	"context"
	"io"

	"github.com/MontFerret/ferret/v2/pkg/bytecode"
	"github.com/MontFerret/ferret/v2/pkg/internal/ownership"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/vm/internal/data"
)

type (
	waitStream interface {
		data.StreamIterable
		io.Closer
	}

	// Loops and waits can nest in either order. One stack keeps recovery
	// local to the exited guards, including in recursive UDF frames.
	resourceGuard struct {
		cursor runtime.Cursor
		wait   waitStream
		reader data.IteratorState
		depth  int
		start  int
		end    int
		reg    bytecode.Operand
	}
)

// The compiler lists each source FOR IN in the program's managed loop
// metadata. Array projections can otherwise have the very same instructions.
// The loops are validated before binding. Unlisted loops, and programs
// compiled before the metadata existed, retain their original dispatch.
func (p *execPlan) bindLoopExits(loops []bytecode.ManagedLoop) {
	for _, loop := range loops {
		p.instructions[loop.Iter].InlineSlot = loop.Close
		p.instructions[loop.Close].InlineSlot = loop.Iter
	}
}

// The compiler lists the catch handlers that settle a WAITFOR subscription.
func (s *execState) bindCleanupHandlers(handlers []bytecode.CleanupHandler) {
	if len(handlers) == 0 {
		return
	}

	s.cleanup = make(map[int]bytecode.CleanupHandler, len(handlers))
	for _, handler := range handlers {
		s.cleanup[handler.Handler] = handler
	}
}

func (s *execState) openLoop(ctx context.Context, input runtime.Iterable, pc, end int, dst bytecode.Operand) error {
	// Arm the guard before entering the provider. OpenScopedCursor owns a
	// partial acquisition up to commit. Only the guard owns it afterwards.
	s.guards = append(s.guards, resourceGuard{depth: s.frames.Len(), start: pc, end: end, reg: dst})
	cursor, err := runtime.OpenScopedCursor(&s.execution, ctx, input)
	if err != nil {
		s.popGuard()

		return err
	}

	// Only the guard gets the release right. The register is an ordinary
	// borrowed iterator even when the provider opened a physical resource.
	s.guards[len(s.guards)-1].cursor = cursor
	s.writeBorrowedRegister(dst, data.NewIterator(cursor.Iterator()))

	return nil
}

func (s *execState) popGuard() resourceGuard {
	last := len(s.guards) - 1
	guard := s.guards[last]
	s.guards[last] = resourceGuard{}
	s.guards = s.guards[:last]

	return guard
}

func (s *execState) closeLoop(pc int, dst bytecode.Operand) error {
	s.writeBorrowedRegister(dst, runtime.None)
	if len(s.guards) == 0 {
		return nil
	}

	// A retry prelude can revisit CLOSE after the catch already exited this
	// loop. An outer frame can have the very same register number.
	g := &s.guards[len(s.guards)-1]
	if g.depth != s.frames.Len() || g.end != pc || g.reg != dst {
		return nil
	}

	guard := s.popGuard()

	return guard.cursor.Close()
}

// A negative PC leaves the entire indicated frame. When a catch skips an
// inner wait's ordinary CLOSE, settle it before entering the outer handler.
func (s *execState) unwindGuards(depth, pc int, region *bytecode.Catch, faults []error) []error {
	for len(s.guards) > 0 {
		g := &s.guards[len(s.guards)-1]
		if g.depth < depth || (g.depth == depth && pc >= 0 && g.continues(pc, region)) {
			break
		}

		if payload := s.stopReaders(g); payload != nil {
			panic(&ownership.CursorPanic{Payload: payload, Cleanup: ownership.Join(faults...)})
		}

		// A marked handler performs the actual CLOSE. Join its readers
		// before assigning the failure: one may still panic on the way out.
		if g.wait != nil && g.depth == depth {
			if handler, marked := s.cleanup[pc]; marked && s.program.Bytecode[handler.Guard+1].Operands[0] == g.reg {
				break
			}
		}

		guard := s.popGuard()
		var err error
		if guard.wait != nil {
			err = guard.wait.Close()
		} else {
			err = guard.cursor.Close()
		}

		if err != nil {
			faults = append(faults, err)
		}
	}

	return faults
}

func (g *resourceGuard) continues(pc int, region *bytecode.Catch) bool {
	if g.wait == nil {
		return g.start < pc && pc < g.end
	}

	// Protected calls and catches inside a predicate or trigger leave the
	// surrounding subscription live. An untriggered inner wait can have
	// no handler of its own.
	return region == nil || g.start < region[0] || g.start > region[1]
}

func (s *execState) leaveGuardFrame() {
	if len(s.guards) != 0 {
		s.execution.reporter.Notify(ownership.Join(s.unwindGuards(s.frames.Len(), -1, nil, nil)...))
	}
}

// Suppressed operation errors have no caller for their known cleanup part.
// Keep ordinary host joins opaque and finish reporting before the next attempt.
func (s *execState) resumeGuards(region *bytecode.Catch, err error, streamClose bool) {
	var cleanup error
	work := err
	if failed, ok := err.(*ownership.CursorFailure); ok {
		work, cleanup = failed.Work, failed.Cleanup
	}

	// An ordinary CLOSE failure belongs to the operation's catch. Until
	// readers join, a work panic can still interrupt that assignment.
	var faults []error
	if streamClose {
		faults = append(faults, work)
	}

	if cleanup != nil {
		faults = append(faults, cleanup)
	}

	// A catch without a jump target resumes in place. Only an actual
	// transfer to a handler can leave a wait in the surviving frame.
	if region != nil && region[2] != s.pc {
		region = nil
	}

	faults = s.unwindGuards(s.frames.Len(), s.pc, region, faults)
	if streamClose {
		faults = faults[1:]
	}

	fault := ownership.Join(faults...)

	// The subscription can be the first release to fail, even for a loan.
	// Preserve the destination now and attach only actual faults at RETHROW.
	s.execution.recoveryClose = 0
	if handler, marked := s.cleanup[s.pc]; region != nil && marked {
		if handler.Rethrow {
			s.execution.rethrow = &ownership.CursorFailure{Work: work, Cleanup: fault}

			return
		}

		s.execution.recoveryClose = s.caughtCleanupPC(handler)
	}

	s.execution.reporter.Notify(fault)
}

// A triggered event uses the same guarded CLOSE in two different paths.
// The synthetic handler falls through to RETHROW. An ON ERROR prelude sets
// the recovery flag, clears an optional timeout flag and jumps back to CLOSE.
// Remember only the immediate, armed cleanup of this caught traversal.
// A later successful retry may execute the same CLOSE in ordinary code.
func (s *execState) caughtCleanupPC(handler bytecode.CleanupHandler) int {
	guard := handler.Guard
	ready := s.program.Bytecode[guard].Operands[1]
	if !ready.IsRegister() || int(ready) >= len(s.registers) || s.registers[ready] != runtime.True {
		return 0
	}

	return guard + 1
}

// A cleanup failure cannot displace the traversal's work, its source span
// or an earlier cursor release. Let RETHROW raise the augmented diagnostic.
// A genuine catch has already reported the cursor and retains its fallback.
func (s *execState) closeResource(pc int, closer io.Closer) error {
	if pending := s.execution.rethrow; pending != nil {
		pending.Cleanup = ownership.Join(pending.Cleanup, ownership.AttemptRelease(closer.Close))

		return nil
	}

	if pc != 0 && s.execution.recoveryClose == pc {
		s.execution.recoveryClose = 0
		s.execution.reporter.Notify(ownership.AttemptRelease(closer.Close))

		return nil
	}

	return closer.Close()
}

// Cancellation before or during the guarded CLOSE can preempt RETHROW.
// Attribute the work to its original instruction and keep the caller's
// cause ahead of the release faults.
func (s *execState) cancelRethrow(pc int, err error) error {
	pending := s.execution.rethrow
	if pending == nil {
		return err
	}

	s.execution.rethrow = nil

	work, cleanup := pending.Work, pending.Cleanup
	if s.caught.streamClose {
		work, cleanup = nil, ownership.Join(work, cleanup)
		s.caught.streamClose = false
	}

	work = ownership.Join(work, ownership.WithCancellationCause(s.execution.Context, err))
	if cleanup != nil {
		work = &ownership.CursorFailure{Work: work, Cleanup: cleanup}
	}

	// Cancellation is terminal. Transfer the caught location and deepest
	// trace just as RETHROW does, without looking for another handler.
	s.caught.err = work
	s.rethrowRuntimeAt(pc)

	return s.failureError()
}
