package optimization

import (
	"math"
	"slices"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/bytecode"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

func TestConstTablePredecessors(t *testing.T) {
	empty := newConstTable(256)
	block := NewBasicBlock(3, 0)
	out := map[int]constTable{}
	if got := meetPreds(block, out, empty); got.root != nil {
		t.Fatal("entry block has known constants")
	}

	first := empty
	negZero := runtime.Float(math.Copysign(0, -1))
	first.set(0, negZero)
	first.set(1, runtime.Float(math.NaN()))
	first.set(2, runtime.Int(1))
	first.set(3, runtime.None)
	first.set(4, runtime.Duration(5))
	first.set(17, runtime.NewString("keep"))
	first.set(256, runtime.True)
	out[0] = first.clone()
	NewBasicBlock(0, 0).AddSuccessor(block)
	one := meetPreds(block, out, empty)
	checkConstFact(t, &one, 1, nil)
	checkConstFact(t, &one, 3, runtime.None)

	second := first.clone()
	second.set(0, runtime.Float(0))
	second.set(2, runtime.Float(1))
	second.set(4, runtime.Int(5))
	out[1] = second.clone()
	NewBasicBlock(1, 0).AddSuccessor(block)
	two := meetPreds(block, out, empty)
	checkConstFact(t, &two, 0, negZero)
	checkConstFact(t, &two, 2, nil)
	checkConstFact(t, &two, 3, runtime.None)
	checkConstFact(t, &two, 4, nil)

	NewBasicBlock(2, 0).AddSuccessor(block)
	if got := meetPreds(block, out, empty); got.root != nil {
		t.Fatal("unvisited predecessor must withhold every fact")
	}

	third := second.clone()
	third.remove(3)
	third.set(256, runtime.False)
	out[2] = third.clone()
	three := meetPreds(block, out, empty)
	checkConstFact(t, &three, 0, negZero)
	checkConstFact(t, &three, 3, nil)
	checkConstFact(t, &three, 17, runtime.NewString("keep"))
	checkConstFact(t, &three, 256, nil)
	three.remove(17)
	checkConstFact(t, &two, 17, runtime.NewString("keep"))
	checkConstFact(t, &third, 17, runtime.NewString("keep"))
}

func TestConstTableRegisterDefinitions(t *testing.T) {
	// Vary which operand crosses a radix boundary. Iterators can define
	// operand 1 or 2, and a range of call arguments consists of uses.
	var scratch useDefCollector
	for opcode := range 256 {
		for _, ops := range [][3]bytecode.Operand{{256, 1, 2}, {1, 256, 257}, {2, 1, 256}, {16, 16, 16}, {0, 0, 0}} {
			inst := bytecode.NewInstruction(bytecode.Opcode(opcode), ops[0], ops[1], ops[2])
			_, defs := instructionUseDef(inst)

			if got := scratch.definitions(inst); !slices.Equal(got, defs) {
				t.Fatalf("%v: reused definitions %v, want %v", inst, got, defs)
			}

			block := NewBasicBlock(0, 0)
			block.AddInstruction(inst)
			cfg := &ControlFlowGraph{Blocks: []*BasicBlock{block}}
			maximum := maxDefinedRegister(cfg, &scratch)
			want := 0
			if len(defs) > 0 {
				want = slices.Max(defs)
			}

			if maximum != want {
				t.Fatalf("%v: maximum %d, definitions %v", inst, maximum, defs)
			}

			table := newConstTable(maximum)
			for _, reg := range defs {
				table.set(reg, runtime.True)
				checkConstFact(t, &table, reg, runtime.True)
			}
		}
	}
}

func TestConstantPropagationBranchAndLoop(t *testing.T) {
	// Both paths keep r16. Only the fallthrough replaces r1. The back
	// edge to pc 8 can change r2, but always assigns zero to r256.
	inst, r := bytecode.NewInstruction, bytecode.NewRegister
	code := []bytecode.Instruction{
		inst(bytecode.OpLoadZero, r(1)),
		inst(bytecode.OpLoadNone, r(16)),
		inst(bytecode.OpJumpIfFalse, 5, r(3)),
		inst(bytecode.OpLoadConst, r(1), bytecode.NewConstant(0)),
		inst(bytecode.OpJump, 5),
		inst(bytecode.OpMove, r(2), r(1)),
		inst(bytecode.OpMove, r(4), r(16)),
		inst(bytecode.OpLoadZero, r(256)),
		inst(bytecode.OpIncr, r(2)),
		inst(bytecode.OpMove, r(5), r(256)),
		inst(bytecode.OpLoadZero, r(256)),
		inst(bytecode.OpJumpIfTrue, 8, r(3)),
		inst(bytecode.OpReturn, r(5)),
	}
	want := slices.Clone(code)
	want[6] = inst(bytecode.OpLoadNone, r(4))
	want[9] = inst(bytecode.OpLoadZero, r(5))

	program := &bytecode.Program{Bytecode: code, Registers: 257, Constants: []runtime.Value{runtime.Int(7)}}
	result, err := runConstantPropagation(t, program)
	if err != nil {
		t.Fatal(err)
	}

	if err := bytecode.ValidateProgram(program); err != nil {
		t.Fatal(err)
	}

	if !result.Modified || !slices.Equal(program.Bytecode, want) {
		t.Fatalf("modified=%t, got %v, want %v", result.Modified, program.Bytecode, want)
	}
}
