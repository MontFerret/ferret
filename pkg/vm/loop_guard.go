package vm

import (
	"context"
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
	if fault == nil {
		return
	}

	if s.cleanupRethrows() {
		s.execution.rethrow = &ownership.CursorFailure{Work: work, Cleanup: fault}
		s.caught.err = s.execution.rethrow

		return
	}

	s.execution.reporter.Notify(fault)
}

// The compiler emits a guarded CLOSE followed by RETHROW for an event
// trigger. Both arms lead to the same rethrow. This is a cleanup step,
// not a suppression or a new attempt.
func (s *execState) cleanupRethrows() bool {
	pc, code := s.pc, s.program.Bytecode

	return s.hasCaught && pc >= 0 && pc+3 < len(code) &&
		code[pc].Opcode == bytecode.OpJumpIfFalse && int(code[pc].Operands[0]) == pc+3 &&
		code[pc+1].Opcode == bytecode.OpClose && code[pc+2].Opcode == bytecode.OpLoadBool &&
		code[pc+3].Opcode == bytecode.OpRethrow
}

// A failing or canceled CLOSE may replace the synthetic RETHROW. Keep the
// original work diagnostic and the single assignment of its cleanup faults.
func (s *execState) interruptRethrow(err error) error {
	pending := s.execution.rethrow
	if pending == nil {
		return err
	}

	s.execution.rethrow = nil

	return &ownership.CursorFailure{Work: ownership.Join(pending.Work, err), Cleanup: pending.Cleanup}
}
