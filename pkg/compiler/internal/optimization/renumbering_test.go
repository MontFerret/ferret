package optimization

import (
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/bytecode"
)

// TestLinearRenumberingAsksAboutLivenessAfterTheInstruction pins the three
// liveness questions of linear renumbering, each about the instruction at
// hand: which registers it reads for the last time and gives back, whether or
// not it also writes them, which of those its result may take, and whether its
// result is read at all.
func TestLinearRenumberingAsksAboutLivenessAfterTheInstruction(t *testing.T) {
	inst, reg := bytecode.NewInstruction, bytecode.NewRegister

	for name, tc := range map[string]struct{ code, want []bytecode.Instruction }{
		"two registers read for the last time by one instruction": {
			code: []bytecode.Instruction{
				inst(bytecode.OpLoadZero, reg(1)),
				inst(bytecode.OpLoadZero, reg(2)),
				inst(bytecode.OpPush, reg(1), reg(2)),
				inst(bytecode.OpLoadZero, reg(3)),
				inst(bytecode.OpLoadZero, reg(4)),
				inst(bytecode.OpAdd, reg(5), reg(3), reg(4)),
				inst(bytecode.OpReturn, reg(5)),
			},
			want: []bytecode.Instruction{
				inst(bytecode.OpLoadZero, reg(1)),
				inst(bytecode.OpLoadZero, reg(2)),
				inst(bytecode.OpPush, reg(1), reg(2)),
				inst(bytecode.OpLoadZero, reg(1)),
				inst(bytecode.OpLoadZero, reg(2)),
				inst(bytecode.OpAdd, reg(1), reg(1), reg(2)),
				inst(bytecode.OpReturn, reg(1)),
			},
		},
		"a register that is read again is not reused for a result": {
			code: []bytecode.Instruction{
				inst(bytecode.OpLoadZero, reg(1)),
				inst(bytecode.OpNot, reg(2), reg(1)),
				inst(bytecode.OpAdd, reg(3), reg(1), reg(2)),
				inst(bytecode.OpReturn, reg(3)),
			},
			want: []bytecode.Instruction{
				inst(bytecode.OpLoadZero, reg(1)),
				inst(bytecode.OpNot, reg(2), reg(1)),
				inst(bytecode.OpAdd, reg(1), reg(1), reg(2)),
				inst(bytecode.OpReturn, reg(1)),
			},
		},
		"a result that is read next keeps the register it was written to": {
			code: []bytecode.Instruction{
				inst(bytecode.OpLoadZero, reg(1)),
				inst(bytecode.OpLoadZero, reg(2)),
				inst(bytecode.OpSleep, reg(1)),
				inst(bytecode.OpNot, reg(3), reg(2)),
				inst(bytecode.OpReturn, reg(3)),
			},
			want: []bytecode.Instruction{
				inst(bytecode.OpLoadZero, reg(1)),
				inst(bytecode.OpLoadZero, reg(2)),
				inst(bytecode.OpSleep, reg(1)),
				inst(bytecode.OpNot, reg(2), reg(2)),
				inst(bytecode.OpReturn, reg(2)),
			},
		},
		"a register that the next instruction reads again is not given back": {
			code: []bytecode.Instruction{
				inst(bytecode.OpLoadZero, reg(1)),
				inst(bytecode.OpLoadZero, reg(2)),
				inst(bytecode.OpSleep, reg(1)),
				inst(bytecode.OpSleep, reg(2)),
				inst(bytecode.OpReturn, reg(2)),
			},
			want: []bytecode.Instruction{
				inst(bytecode.OpLoadZero, reg(1)),
				inst(bytecode.OpLoadZero, reg(2)),
				inst(bytecode.OpSleep, reg(1)),
				inst(bytecode.OpSleep, reg(2)),
				inst(bytecode.OpReturn, reg(2)),
			},
		},
		"a register updated in place and not read again": {
			code: []bytecode.Instruction{
				inst(bytecode.OpLoadZero, reg(1)),
				inst(bytecode.OpIncr, reg(1)),
				inst(bytecode.OpLoadZero, reg(2)),
				inst(bytecode.OpReturn, reg(2)),
			},
			want: []bytecode.Instruction{
				inst(bytecode.OpLoadZero, reg(1)),
				inst(bytecode.OpIncr, reg(1)),
				inst(bytecode.OpLoadZero, reg(1)),
				inst(bytecode.OpReturn, reg(1)),
			},
		},
	} {
		t.Run(name, func(t *testing.T) {
			program := &bytecode.Program{Bytecode: tc.code, Registers: 6}

			applyLinearRenumbering(program, map[int]bool{})

			assertBytecodeEqual(t, program.Bytecode, tc.want)
		})
	}
}

// TestLinearRenumberingClaimsTheRegistersItAssigns pins the two places where
// linear renumbering must tell the pool that a register is taken: a result that
// moves into the register of an operand it outlives, after that operand gave
// the register back, and a register that is read before any instruction wrote
// it. Without the claim the pool hands the same register out again.
func TestLinearRenumberingClaimsTheRegistersItAssigns(t *testing.T) {
	inst, reg := bytecode.NewInstruction, bytecode.NewRegister

	for name, tc := range map[string]struct{ code, want []bytecode.Instruction }{
		"a result in the register of a dead operand keeps it": {
			code: []bytecode.Instruction{
				inst(bytecode.OpLoadZero, reg(1)),
				inst(bytecode.OpLoadZero, reg(2)),
				inst(bytecode.OpAdd, reg(3), reg(1), reg(2)),
				inst(bytecode.OpLoadZero, reg(4)),
				inst(bytecode.OpAdd, reg(5), reg(3), reg(4)),
				inst(bytecode.OpReturn, reg(5)),
			},
			want: []bytecode.Instruction{
				inst(bytecode.OpLoadZero, reg(1)),
				inst(bytecode.OpLoadZero, reg(2)),
				inst(bytecode.OpAdd, reg(1), reg(1), reg(2)),
				inst(bytecode.OpLoadZero, reg(2)),
				inst(bytecode.OpAdd, reg(1), reg(1), reg(2)),
				inst(bytecode.OpReturn, reg(1)),
			},
		},
		"two registers read before they are written stay apart": {
			code: []bytecode.Instruction{
				inst(bytecode.OpPush, reg(4), reg(5)),
				inst(bytecode.OpReturn, reg(4)),
			},
			want: []bytecode.Instruction{
				inst(bytecode.OpPush, reg(1), reg(2)),
				inst(bytecode.OpReturn, reg(1)),
			},
		},
	} {
		t.Run(name, func(t *testing.T) {
			program := &bytecode.Program{Bytecode: tc.code, Registers: 6}

			applyLinearRenumbering(program, map[int]bool{})

			assertBytecodeEqual(t, program.Bytecode, tc.want)
		})
	}
}
