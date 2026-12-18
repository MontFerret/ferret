package bytecode

import (
	"errors"
	"math"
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

func TestManagedLoopIterBounds(t *testing.T) {
	size := len(managedMarkerProgram().Bytecode)

	for _, validator := range []struct {
		check func(*Program) error
		name  string
	}{
		{name: "ValidateManagedMetadata", check: ValidateManagedMetadata},
		{name: "ValidateProgram", check: ValidateProgram},
	} {
		t.Run(validator.name, func(t *testing.T) {
			for _, tc := range []struct {
				want error
				name string
				iter int
			}{
				{name: "valid", iter: 0, want: nil},
				{name: "negative", iter: -1, want: ErrInvalidProgram},
				{name: "final instruction", iter: size - 1, want: ErrInvalidProgram},
				{name: "past end", iter: size, want: ErrInvalidProgram},
				{name: "maximum int", iter: math.MaxInt, want: ErrInvalidProgram},
			} {
				t.Run(tc.name, func(t *testing.T) {
					p := managedMarkerProgram()
					p.Metadata.ManagedLoops[0].Iter = tc.iter

					if err := validator.check(p); !errors.Is(err, tc.want) {
						t.Fatalf("Iter = %d: error = %v, want %v", tc.iter, err, tc.want)
					}
				})
			}
		})
	}
}

func TestValidateManagedMetadata(t *testing.T) {
	if err := ValidateManagedMetadata(managedMarkerProgram()); err != nil {
		t.Fatalf("valid markers rejected: %v", err)
	}

	for _, tc := range []struct {
		mutate func(*Program)
		name   string
	}{
		{name: "loop close is not the exit", mutate: func(p *Program) { p.Metadata.ManagedLoops[0].Close = 2 }},
		{name: "loop iter is not ITER", mutate: func(p *Program) { p.Metadata.ManagedLoops[0].Iter = 1 }},
		{name: "loop out of range", mutate: func(p *Program) { p.Metadata.ManagedLoops[0] = ManagedLoop{Iter: -1, Close: 99} }},
		{name: "loop exit uses another register", mutate: func(p *Program) { p.Bytecode[3] = NewInstruction(OpClose, NewRegister(2)) }},
		{name: "duplicate loop", mutate: func(p *Program) {
			p.Metadata.ManagedLoops = append(p.Metadata.ManagedLoops, p.Metadata.ManagedLoops[0])
		}},
		{name: "handler is not a catch target", mutate: func(p *Program) { p.Metadata.CleanupHandlers[1].Handler = 9 }},
		{name: "guard is not a guarded CLOSE", mutate: func(p *Program) { p.Metadata.CleanupHandlers[1].Guard = 5 }},
		{name: "guard clears another flag", mutate: func(p *Program) { p.Bytecode[6] = NewInstruction(OpLoadBool, NewRegister(3), Operand(0)) }},
		{name: "rethrow handler away from its guard", mutate: func(p *Program) { p.Metadata.CleanupHandlers[1].Rethrow = true }},
		{name: "rethrow handler without RETHROW", mutate: func(p *Program) { p.Bytecode[7] = NewInstruction(OpReturn, NewRegister(0)) }},
		{name: "prelude jumps elsewhere", mutate: func(p *Program) { p.Bytecode[9] = NewInstruction(OpJump, Operand(3)) }},
		{name: "guard outside the prelude's region", mutate: func(p *Program) { p.CatchTable[1] = Catch{0, 2, 8} }},
		{name: "duplicate handler", mutate: func(p *Program) {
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
