package vm

import (
	"context"
	"io"
	"strings"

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

// The compiler marks a source FOR IN at its condition. Array projections
// can otherwise have the very same instructions. Accept only a marked,
// adjacent ITER and ITNEXT with a matching CLOSE target (also used by
// LIMIT). Older and unmarked programs retain their original dispatch.
func (p *execPlan) bindLoopExits(labels map[int]string) {
	for pc := range p.instructions {
		open := &p.instructions[pc]
		if open.Opcode != bytecode.OpIter || pc+1 == len(p.instructions) {
			continue
		}

		next := &p.instructions[pc+1]
		reg := open.Operands[0]
		if next.Opcode != bytecode.OpIterNext || next.Operands[1] != reg || !strings.HasPrefix(labels[pc+1], "for.in.") {
			continue
		}

		end := int(next.Operands[0])
		if end <= pc+1 || end >= len(p.instructions) {
			continue
		}

		exit := &p.instructions[end]
		if exit.Opcode == bytecode.OpClose && exit.Operands[0] == reg {
			open.InlineSlot = end
			exit.InlineSlot = pc
		}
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
	code := s.program.Bytecode
	if s.hasCaught && guardedClose(code, s.pc) && code[s.pc+3].Opcode == bytecode.OpRethrow {
		s.execution.rethrow = &ownership.CursorFailure{Work: work, Cleanup: fault}

		return
	}

	s.execution.recoveryClose = s.caughtCleanupPC()
	s.execution.reporter.Notify(fault)
}

// A triggered event uses the same guarded CLOSE in two different paths.
// The synthetic handler falls through to RETHROW. An ON ERROR prelude sets
// the recovery flag, clears an optional timeout flag and jumps back to CLOSE.
func guardedClose(code []bytecode.Instruction, pc int) bool {
	return pc >= 0 && pc < len(code)-3 &&
		code[pc].Opcode == bytecode.OpJumpIfFalse && int(code[pc].Operands[0]) == pc+3 &&
		code[pc+1].Opcode == bytecode.OpClose && code[pc+2].Opcode == bytecode.OpLoadBool &&
		code[pc+2].Operands[0] == code[pc].Operands[1] && code[pc+2].Operands[1] == 0
}

// Remember only the immediate, armed cleanup of this caught traversal.
// A later successful retry may execute the same CLOSE in ordinary code.
func (s *execState) caughtCleanupPC() int {
	pc, code := s.pc, s.program.Bytecode
	if !s.hasCaught || pc < 0 || pc >= len(code)-1 ||
		code[pc].Opcode != bytecode.OpLoadBool || code[pc].Operands[1] != 1 {
		return 0
	}

	pc++
	if code[pc].Opcode == bytecode.OpLoadBool && code[pc].Operands[1] == 0 {
		pc++
	}
	if pc >= len(code) || code[pc].Opcode != bytecode.OpJump {
		return 0
	}

	guard := int(code[pc].Operands[0])
	region, ok := s.tryCatch(s.caught.pc)
	if !ok || region[2] != s.pc || region[1]-2 != guard || !guardedClose(code, guard) {
		return 0
	}

	ready := code[guard].Operands[1]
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
