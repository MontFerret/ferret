package optimization

import "github.com/MontFerret/ferret/v2/pkg/runtime"

func maxDefinedRegister(cfg *ControlFlowGraph, scratch *useDefCollector) int {
	maxReg := 0

	for _, block := range cfg.Blocks {
		for _, inst := range block.Instructions {
			for _, reg := range scratch.definitions(inst) {
				maxReg = max(maxReg, reg)
			}
		}
	}

	return maxReg
}

// meetPreds keeps the registers on which every predecessor agrees.
func meetPreds(block *BasicBlock, out map[int]constTable, empty constTable) constTable {
	result := empty

	for i, pred := range block.Predecessors {
		if pred == nil {
			return empty
		}

		other := out[pred.ID]
		if i == 0 {
			// Compare the first predecessor with itself too. Even a single
			// incoming edge must drop non-reflexive constants.
			result.root = other.root
		}

		result = result.meet(&other)
		if result.root == nil {
			break
		}
	}

	return result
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
