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
