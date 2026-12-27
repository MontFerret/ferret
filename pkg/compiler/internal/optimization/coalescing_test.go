package optimization

import (
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/bytecode"
)

// TestFoldMovesIntoDefs pins the liveness question behind both folds: a
// temporary is folded away only when nothing reads it after the instruction
// that consumes it.
func TestFoldMovesIntoDefs(t *testing.T) {
	inst, reg := bytecode.NewInstruction, bytecode.NewRegister

	for name, tc := range map[string]struct{ code, want []bytecode.Instruction }{
		"a result that is only moved is written to the move's destination": {
			code: []bytecode.Instruction{
				inst(bytecode.OpLoadZero, reg(1)),
				inst(bytecode.OpLoadZero, reg(2)),
				inst(bytecode.OpAdd, reg(3), reg(1), reg(2)),
				inst(bytecode.OpMove, reg(4), reg(3)),
				inst(bytecode.OpReturn, reg(4)),
			},
			want: []bytecode.Instruction{
				inst(bytecode.OpLoadZero, reg(1)),
				inst(bytecode.OpLoadZero, reg(2)),
				inst(bytecode.OpAdd, reg(4), reg(1), reg(2)),
				inst(bytecode.OpMove, reg(4), reg(4)),
				inst(bytecode.OpReturn, reg(4)),
			},
		},
		"a result that is read after the move stays in its register": {
			code: []bytecode.Instruction{
				inst(bytecode.OpLoadZero, reg(1)),
				inst(bytecode.OpLoadZero, reg(2)),
				inst(bytecode.OpAdd, reg(3), reg(1), reg(2)),
				inst(bytecode.OpMove, reg(4), reg(3)),
				inst(bytecode.OpAdd, reg(5), reg(3), reg(4)),
				inst(bytecode.OpReturn, reg(5)),
			},
			want: []bytecode.Instruction{
				inst(bytecode.OpLoadZero, reg(1)),
				inst(bytecode.OpLoadZero, reg(2)),
				inst(bytecode.OpAdd, reg(3), reg(1), reg(2)),
				inst(bytecode.OpMove, reg(4), reg(3)),
				inst(bytecode.OpAdd, reg(5), reg(3), reg(4)),
				inst(bytecode.OpReturn, reg(5)),
			},
		},
		"a constant that is read once is loaded into the reader's destination": {
			code: []bytecode.Instruction{
				inst(bytecode.OpLoadZero, reg(1)),
				inst(bytecode.OpLoadConst, reg(2), bytecode.NewConstant(0)),
				inst(bytecode.OpAdd, reg(3), reg(1), reg(2)),
				inst(bytecode.OpReturn, reg(3)),
			},
			want: []bytecode.Instruction{
				inst(bytecode.OpLoadZero, reg(1)),
				inst(bytecode.OpLoadConst, reg(3), bytecode.NewConstant(0)),
				inst(bytecode.OpAdd, reg(3), reg(1), reg(3)),
				inst(bytecode.OpReturn, reg(3)),
			},
		},
		"a constant that is read again stays in its register": {
			code: []bytecode.Instruction{
				inst(bytecode.OpLoadZero, reg(1)),
				inst(bytecode.OpLoadConst, reg(2), bytecode.NewConstant(0)),
				inst(bytecode.OpAdd, reg(3), reg(1), reg(2)),
				inst(bytecode.OpAdd, reg(4), reg(3), reg(2)),
				inst(bytecode.OpReturn, reg(4)),
			},
			want: []bytecode.Instruction{
				inst(bytecode.OpLoadZero, reg(1)),
				inst(bytecode.OpLoadConst, reg(2), bytecode.NewConstant(0)),
				inst(bytecode.OpAdd, reg(3), reg(1), reg(2)),
				inst(bytecode.OpAdd, reg(4), reg(3), reg(2)),
				inst(bytecode.OpReturn, reg(4)),
			},
		},
	} {
		t.Run(name, func(t *testing.T) {
			program := &bytecode.Program{Bytecode: tc.code, Registers: 6}

			cfg, err := NewBuilder(program).Build()
			if err != nil {
				t.Fatal(err)
			}

			foldMovesIntoDefs(program, cfg, computeLiveness(cfg), nil)

			assertBytecodeEqual(t, program.Bytecode, tc.want)
		})
	}
}
