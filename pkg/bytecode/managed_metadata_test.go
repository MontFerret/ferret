package bytecode

import (
	"errors"
	"testing"
)

// managedMarkerProgram holds one source loop and one guarded subscription
// CLOSE reached by a synthetic RETHROW handler and by an ON ERROR prelude.
func managedMarkerProgram() *Program {
	return &Program{
		Registers: 4,
		Bytecode: []Instruction{
			NewInstruction(OpIter, NewRegister(1), NewRegister(0)),
			NewInstruction(OpIterNext, Operand(3), NewRegister(1)),
			NewInstruction(OpJump, Operand(1)),
			NewInstruction(OpClose, NewRegister(1)),
			NewInstruction(OpJumpIfFalse, Operand(7), NewRegister(2)),
			NewInstruction(OpClose, NewRegister(3)),
			NewInstruction(OpLoadBool, NewRegister(2), Operand(0)),
			NewInstruction(OpRethrow),
			NewInstruction(OpLoadBool, NewRegister(0), Operand(1)),
			NewInstruction(OpJump, Operand(4)),
			NewInstruction(OpReturn, NewRegister(0)),
		},
		CatchTable: []Catch{{0, 3, 4}, {0, 6, 8}},
		Metadata: Metadata{
			ManagedLoops:    []ManagedLoop{{Iter: 0, Close: 3}},
			CleanupHandlers: []CleanupHandler{{Handler: 4, Guard: 4, Rethrow: true}, {Handler: 8, Guard: 4}},
		},
	}
}

func TestValidateManagedMetadata(t *testing.T) {
	if err := ValidateManagedMetadata(managedMarkerProgram()); err != nil {
		t.Fatalf("valid markers rejected: %v", err)
	}

	for _, tc := range []struct {
		name   string
		mutate func(*Program)
	}{
		{"loop close is not the exit", func(p *Program) { p.Metadata.ManagedLoops[0].Close = 2 }},
		{"loop iter is not ITER", func(p *Program) { p.Metadata.ManagedLoops[0].Iter = 1 }},
		{"loop out of range", func(p *Program) { p.Metadata.ManagedLoops[0] = ManagedLoop{Iter: -1, Close: 99} }},
		{"loop exit uses another register", func(p *Program) { p.Bytecode[3] = NewInstruction(OpClose, NewRegister(2)) }},
		{"duplicate loop", func(p *Program) {
			p.Metadata.ManagedLoops = append(p.Metadata.ManagedLoops, p.Metadata.ManagedLoops[0])
		}},
		{"handler is not a catch target", func(p *Program) { p.Metadata.CleanupHandlers[1].Handler = 9 }},
		{"guard is not a guarded CLOSE", func(p *Program) { p.Metadata.CleanupHandlers[1].Guard = 5 }},
		{"guard clears another flag", func(p *Program) { p.Bytecode[6] = NewInstruction(OpLoadBool, NewRegister(3), Operand(0)) }},
		{"rethrow handler away from its guard", func(p *Program) { p.Metadata.CleanupHandlers[1].Rethrow = true }},
		{"rethrow handler without RETHROW", func(p *Program) { p.Bytecode[7] = NewInstruction(OpReturn, NewRegister(0)) }},
		{"prelude jumps elsewhere", func(p *Program) { p.Bytecode[9] = NewInstruction(OpJump, Operand(3)) }},
		{"guard outside the prelude's region", func(p *Program) { p.CatchTable[1] = Catch{0, 2, 8} }},
		{"duplicate handler", func(p *Program) {
			p.Metadata.CleanupHandlers = append(p.Metadata.CleanupHandlers, p.Metadata.CleanupHandlers[0])
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := managedMarkerProgram()
			tc.mutate(p)
			if err := ValidateManagedMetadata(p); !errors.Is(err, ErrInvalidProgram) {
				t.Fatalf("error = %v", err)
			}
		})
	}
}
