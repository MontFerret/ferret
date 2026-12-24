package optimization

import (
	"context"

	"github.com/MontFerret/ferret/v2/pkg/bytecode"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

const ConstantPropagationPassName = "constant-propagation"

type (
	// ConstantPropagationPass performs a simple constant propagation and folding.
	// It is conservative across control-flow merges: a register is considered constant
	// only if all predecessors agree on the same constant value.
	ConstantPropagationPass struct{}

	constState map[int]runtime.Value

	constFoldEnv struct {
		state      constReader
		program    *bytecode.Program
		constIndex map[string]int
		bg         context.Context
	}
)

// NewConstantPropagationPass creates a new constant propagation pass.
func NewConstantPropagationPass() Pass {
	return &ConstantPropagationPass{}
}

func (p *ConstantPropagationPass) Name() string {
	return ConstantPropagationPassName
}

func (p *ConstantPropagationPass) Requires() []string {
	return []string{}
}

func (p *ConstantPropagationPass) Run(ctx *PassContext) (*PassResult, error) {
	if ctx == nil || ctx.Program == nil || ctx.CFG == nil {
		return &PassResult{Modified: false}, nil
	}

	if len(ctx.Program.Bytecode) == 0 {
		return &PassResult{Modified: false}, nil
	}

	constIndex := buildConstIndex(ctx.Program.Constants)
	empty := newConstTable(maxDefinedRegister(ctx.CFG))
	in := make(map[int]constTable)
	out := make(map[int]constTable)

	modified := false
	changed := true
	bg := context.Background()

	for changed {
		changed = false

		for _, block := range ctx.CFG.Blocks {
			if block == ctx.CFG.Exit {
				continue
			}

			inState := meetPreds(block, out, empty)
			prevIn := in[block.ID]

			if !equalConstTables(prevIn, inState) {
				in[block.ID] = inState
				changed = true
			}

			state := inState.clone()

			for i := 0; i < len(block.Instructions); i++ {
				inst := block.Instructions[i]

				if applyConstFolding(&inst, &state, ctx.Program, constIndex, bg) {
					block.Instructions[i] = inst
					ctx.Program.Bytecode[block.Start+i] = inst
					modified = true
					changed = true
				}
			}

			if !equalConstTables(out[block.ID], state) {
				out[block.ID] = state.clone()
				changed = true
			}
		}
	}

	return &PassResult{
		Modified: modified,
		Metadata: map[string]any{},
	}, nil
}

func maxDefinedRegister(cfg *ControlFlowGraph) int {
	maxReg := 0

	for _, block := range cfg.Blocks {
		for _, inst := range block.Instructions {
			for _, reg := range defsOnly(inst) {
				maxReg = max(maxReg, reg)
			}
		}
	}

	return maxReg
}

// meetPreds keeps the registers on which every predecessor agrees.
func meetPreds(block *BasicBlock, out map[int]constTable, empty constTable) constTable {
	result := empty

	for _, pred := range block.Predecessors {
		if pred != nil {
			// out holds released tables, so sharing their nodes is safe.
			result.root = out[pred.ID].root

			break
		}
	}

	for _, pred := range block.Predecessors {
		if result.root == nil {
			break
		}

		other := out[pred.ID]
		result = meetConstTables(&result, &other)
	}

	return result
}

func applyConstFolding(inst *bytecode.Instruction, state *constTable, program *bytecode.Program, constIndex map[string]int, bg context.Context) bool {
	defs := defsOnly(*inst)
	env := constFoldEnv{
		state:      state,
		program:    program,
		constIndex: constIndex,
		bg:         bg,
	}
	result := foldInstructionByOpcode(inst, env)
	applyConstUpdates(state, defs, result.newConsts)

	return result.modified
}

func applyConstUpdates(state *constTable, defs []int, newConsts map[int]runtime.Value) {
	for _, reg := range defs {
		if val, ok := newConsts[reg]; ok {
			state.set(reg, val)
		} else {
			state.remove(reg)
		}
	}
}

func defsOnly(inst bytecode.Instruction) []int {
	_, defs := instructionUseDef(inst)

	return defs
}
