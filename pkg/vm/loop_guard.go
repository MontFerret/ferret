package vm

import (
	"context"
	"io"

	"github.com/MontFerret/ferret/v2/pkg/bytecode"
	"github.com/MontFerret/ferret/v2/pkg/internal/ownership"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/vm/internal/data"
)

type loopGuard struct {
	cursor runtime.Cursor
	depth  int
	start  int
	end    int
	reg    bytecode.Operand
}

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
	s.loops = append(s.loops, loopGuard{depth: s.frames.Len(), start: pc, end: end, reg: dst})
	cursor, err := runtime.OpenScopedCursor(&s.execution, ctx, input)
	if err != nil {
		s.popLoop()

		return err
	}

	// Only the guard gets the release right. The register is an ordinary
	// borrowed iterator even when the provider opened a physical resource.
	s.loops[len(s.loops)-1].cursor = cursor
	s.writeBorrowedRegister(dst, data.NewIterator(cursor.Iterator()))

	return nil
}

func (s *execState) popLoop() runtime.Cursor {
	last := len(s.loops) - 1
	cursor := s.loops[last].cursor
	s.loops[last] = loopGuard{}
	s.loops = s.loops[:last]

	return cursor
}

func (s *execState) closeLoop(pc int, dst bytecode.Operand) error {
	s.writeBorrowedRegister(dst, runtime.None)
	if len(s.loops) == 0 {
		return nil
	}

	// A retry prelude can revisit CLOSE after the catch already exited this
	// loop. An outer frame can have the very same register number.
	g := &s.loops[len(s.loops)-1]
	if g.depth != s.frames.Len() || g.end != pc || g.reg != dst {
		return nil
	}

	cursor := s.popLoop()

	return cursor.Close()
}

// A continuation inside a loop keeps it live. At the close itself the last
// dependent use is over. A negative PC leaves the entire indicated frame.
func (s *execState) unwindLoops(depth, pc int, faults []error) []error {
	for len(s.loops) > 0 {
		g := &s.loops[len(s.loops)-1]
		if g.depth < depth || (g.depth == depth && g.start < pc && pc < g.end) {
			break
		}

		cursor := s.popLoop()
		if err := cursor.Close(); err != nil {
			faults = append(faults, err)
		}
	}

	return faults
}

func (s *execState) leaveLoopFrame() {
	if len(s.loops) != 0 {
		s.execution.reporter.Notify(ownership.Join(s.unwindLoops(s.frames.Len(), -1, nil)...))
	}
}

// Suppressed operation errors have no caller for their known cleanup part.
// Keep ordinary host joins opaque and finish reporting before the next attempt.
func (s *execState) resumeLoops(err error) {
	var faults []error
	work := err
	if failed, ok := err.(*ownership.CursorFailure); ok {
		work = failed.Work
		faults = append(faults, failed.Cleanup)
	}

	fault := ownership.Join(s.unwindLoops(s.frames.Len(), s.pc, faults)...)

	// The subscription can be the first release to fail, even for a loan.
	// Preserve the destination now and attach only actual faults at RETHROW.
	handler, marked := s.cleanup[s.pc]
	if s.hasCaught && marked && handler.Rethrow {
		s.execution.rethrow = &ownership.CursorFailure{Work: work, Cleanup: fault}

		return
	}

	s.execution.recoveryClose = s.caughtCleanupPC(handler, marked)
	s.execution.reporter.Notify(fault)
}

// A triggered event uses the same guarded CLOSE in two different paths.
// The synthetic handler falls through to RETHROW. An ON ERROR prelude sets
// the recovery flag, clears an optional timeout flag and jumps back to CLOSE.
// Remember only the immediate, armed cleanup of this caught traversal.
// A later successful retry may execute the same CLOSE in ordinary code.
func (s *execState) caughtCleanupPC(handler bytecode.CleanupHandler, marked bool) int {
	if !s.hasCaught || !marked || handler.Rethrow {
		return 0
	}

	region, ok := s.tryCatch(s.caught.pc)
	if !ok || region[2] != s.pc {
		return 0
	}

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

// Request cancellation at CLOSE prevents the synthetic RETHROW from running.
func (s *execState) cancelRethrow(err error) error {
	pending := s.execution.rethrow
	if pending == nil {
		return err
	}

	s.execution.rethrow = nil

	return ownership.Join(pending.Work, err, pending.Cleanup)
}
