package bytecode

import "fmt"

// ValidateManagedMetadata checks the compiler's managed traversal markers
// against the instructions they name. A managed VM relies on them instead of
// recognizing instruction patterns, so a marker that does not fit is an
// invalid program rather than a silent fallback.
func ValidateManagedMetadata(program *Program) error {
	if program == nil {
		return fmt.Errorf("%w: program is nil", ErrInvalidProgram)
	}

	code := program.Bytecode
	loops := make(map[int]struct{}, len(program.Metadata.ManagedLoops))

	for i, loop := range program.Metadata.ManagedLoops {
		if !managedLoop(code, loop) {
			return fmt.Errorf("%w: managed loop %d (iter %d, close %d) does not match ITER, ITNEXT and CLOSE", ErrInvalidProgram, i, loop.Iter, loop.Close)
		}

		if _, dup := loops[loop.Iter]; dup {
			return fmt.Errorf("%w: managed loop %d repeats iter %d", ErrInvalidProgram, i, loop.Iter)
		}

		loops[loop.Iter] = struct{}{}
	}

	handlers := make(map[int]struct{}, len(program.Metadata.CleanupHandlers))

	for i, handler := range program.Metadata.CleanupHandlers {
		if !catchTarget(program.CatchTable, handler.Handler) {
			return fmt.Errorf("%w: cleanup handler %d at pc %d is not a catch target", ErrInvalidProgram, i, handler.Handler)
		}

		if !guardedClose(code, handler.Guard) {
			return fmt.Errorf("%w: cleanup handler %d guard %d is not a guarded CLOSE", ErrInvalidProgram, i, handler.Guard)
		}

		if handler.Rethrow {
			if handler.Handler != handler.Guard || code[handler.Guard+3].Opcode != OpRethrow {
				return fmt.Errorf("%w: cleanup handler %d at pc %d does not settle its guard before RETHROW", ErrInvalidProgram, i, handler.Handler)
			}
		} else if !recoveryPrelude(code, handler) {
			return fmt.Errorf("%w: cleanup handler %d at pc %d does not jump back to guard %d", ErrInvalidProgram, i, handler.Handler, handler.Guard)
		} else if !guardEndsRegions(program.CatchTable, handler) {
			return fmt.Errorf("%w: cleanup handler %d guard %d does not end its protected region", ErrInvalidProgram, i, handler.Guard)
		}

		if _, dup := handlers[handler.Handler]; dup {
			return fmt.Errorf("%w: cleanup handler %d repeats pc %d", ErrInvalidProgram, i, handler.Handler)
		}

		handlers[handler.Handler] = struct{}{}
	}

	return nil
}

// guardedClose reports whether pc starts JUMPIFFALSE(pc+3, ready), CLOSE and
// LOADBOOL(ready, false): a release that runs only while ready is set.
func guardedClose(code []Instruction, pc int) bool {
	return pc >= 0 && pc < len(code)-3 &&
		code[pc].Opcode == OpJumpIfFalse && int(code[pc].Operands[0]) == pc+3 &&
		code[pc+1].Opcode == OpClose && code[pc+2].Opcode == OpLoadBool &&
		code[pc+2].Operands[0] == code[pc].Operands[1] && code[pc+2].Operands[1] == 0
}

func managedLoop(code []Instruction, loop ManagedLoop) bool {
	if loop.Iter < 0 || loop.Iter >= len(code)-1 || loop.Close <= loop.Iter+1 || loop.Close >= len(code) {
		return false
	}

	open, next, exit := code[loop.Iter], code[loop.Iter+1], code[loop.Close]
	reg := open.Operands[0]

	return open.Opcode == OpIter && next.Opcode == OpIterNext && next.Operands[1] == reg &&
		int(next.Operands[0]) == loop.Close && exit.Opcode == OpClose && exit.Operands[0] == reg
}

// An ON ERROR prelude sets its error flag, may clear a timeout flag and jumps
// back to the guarded CLOSE.
func recoveryPrelude(code []Instruction, handler CleanupHandler) bool {
	pc := handler.Handler
	if pc < 0 || pc >= len(code)-1 || code[pc].Opcode != OpLoadBool || code[pc].Operands[1] != 1 {
		return false
	}

	pc++
	if code[pc].Opcode == OpLoadBool && code[pc].Operands[1] == 0 {
		pc++
	}

	return pc < len(code) && code[pc].Opcode == OpJump && int(code[pc].Operands[0]) == handler.Guard
}

// The guarded CLOSE of an ON ERROR prelude is the last cleanup inside every
// region that the prelude handles.
func guardEndsRegions(table []Catch, handler CleanupHandler) bool {
	for _, entry := range table {
		if entry[2] == handler.Handler && entry[1] != handler.Guard+2 {
			return false
		}
	}

	return true
}

func catchTarget(table []Catch, pc int) bool {
	for _, entry := range table {
		if entry[2] == pc {
			return true
		}
	}

	return false
}
