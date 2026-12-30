package optimization

import (
	"context"

	"github.com/MontFerret/ferret/v2/pkg/bytecode"
)

const ConstantPropagationPassName = "constant-propagation"

type (
	// ConstantPropagationPass performs a simple constant propagation and folding.
	// It is conservative across control-flow merges: a register is considered constant
	// only if all predecessors agree on the same constant value.
	ConstantPropagationPass struct{}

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

	var scratch useDefCollector
	empty := newConstTable(maxDefinedRegister(ctx.CFG, &scratch))

	// Only the working table can own writable nodes. Both maps contain
	// snapshots that can safely be read and copied by value.
	in := make(map[int]constTable)
	out := make(map[int]constTable)
	state := empty
	env := constFoldEnv{
		state:      &state,
		program:    ctx.Program,
		constIndex: buildConstIndex(ctx.Program.Constants),
		bg:         context.Background(),
	}

	modified := false
	changed := true

	for changed {
		changed = false

		for _, block := range ctx.CFG.Blocks {
			if block == ctx.CFG.Exit {
				continue
			}

			inState := meetPreds(block, out, empty)
			prevIn := in[block.ID]
			if !prevIn.equal(&inState) {
				in[block.ID] = inState
				changed = true
			}

			state = inState.clone()

			for i := 0; i < len(block.Instructions); i++ {
				inst := block.Instructions[i]

				defs := scratch.definitions(inst)
				result := foldInstructionByOpcode(&inst, env)
				applyConstUpdates(&state, defs, result.newConsts)

				if result.modified {
					block.Instructions[i] = inst
					ctx.Program.Bytecode[block.Start+i] = inst
					modified = true
					changed = true
				}
			}

			prevOut := out[block.ID]
			if !prevOut.equal(&state) {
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
