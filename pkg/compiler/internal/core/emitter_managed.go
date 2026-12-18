package core

import "github.com/MontFerret/ferret/v2/pkg/bytecode"

type cleanupHandlerRef struct {
	handler Label
	guard   Label
	rethrow bool
}

// MarkManagedLoop records a source FOR IN by the label of its ITNEXT. Labels
// follow later insertions, so the loop resolves when the program is built.
func (e *Emitter) MarkManagedLoop(cond Label) {
	if e.positionOnly {
		return
	}

	e.managedLoops = append(e.managedLoops, cond)
}

// MarkCleanupHandler records a catch handler that settles the guarded CLOSE
// at guard. A rethrow handler starts with its own guard.
func (e *Emitter) MarkCleanupHandler(handler, guard Label, rethrow bool) {
	if e.positionOnly {
		return
	}

	e.cleanupHandlers = append(e.cleanupHandlers, cleanupHandlerRef{handler: handler, guard: guard, rethrow: rethrow})
}

// ManagedLoops resolves the marked source loops. A loop whose lowering was
// discarded has no ITNEXT at its label and is skipped.
func (e *Emitter) ManagedLoops() []bytecode.ManagedLoop {
	var out []bytecode.ManagedLoop

	for _, cond := range e.managedLoops {
		pos, ok := e.LabelPosition(cond)
		if !ok || pos < 1 || pos >= len(e.instructions) {
			continue
		}

		next := e.instructions[pos]
		if next.Opcode != bytecode.OpIterNext || e.instructions[pos-1].Opcode != bytecode.OpIter {
			continue
		}

		out = append(out, bytecode.ManagedLoop{Iter: pos - 1, Close: int(next.Operands[0])})
	}

	return out
}

// CleanupHandlers resolves the marked WAITFOR cleanup handlers.
func (e *Emitter) CleanupHandlers() []bytecode.CleanupHandler {
	var out []bytecode.CleanupHandler

	for _, ref := range e.cleanupHandlers {
		handler, ok := e.LabelPosition(ref.handler)
		if !ok || handler >= len(e.instructions) {
			continue
		}

		guard, ok := e.LabelPosition(ref.guard)
		if !ok || guard >= len(e.instructions) {
			continue
		}

		out = append(out, bytecode.CleanupHandler{Handler: handler, Guard: guard, Rethrow: ref.rethrow})
	}

	return out
}
