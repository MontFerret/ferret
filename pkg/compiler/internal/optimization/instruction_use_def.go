package optimization

import "github.com/MontFerret/ferret/v2/pkg/bytecode"

// instructionUseDef returns registers used and defined by an instruction.
// Only registers (non-constants) are included.
func instructionUseDef(inst bytecode.Instruction) (uses []int, defs []int) {
	return collectUseDef(inst, useDefCollector{})
}

func collectUseDef(inst bytecode.Instruction, collector useDefCollector) (uses, defs []int) {
	opcode := inst.Opcode
	dst, src1, src2 := inst.Operands[0], inst.Operands[1], inst.Operands[2]

	if applyTerminalUseDef(opcode, dst, &collector) ||
		applyMoveLoadUseDef(opcode, dst, src1, src2, &collector) ||
		applyBinaryUseDef(opcode, dst, src1, src2, &collector) ||
		applyUnaryUseDef(opcode, dst, src1, &collector) ||
		applyControlFlowUseDef(opcode, src1, src2, &collector) ||
		applyDatasetUseDef(opcode, dst, src1, src2, &collector) ||
		applyIteratorUseDef(opcode, dst, src1, src2, &collector) ||
		applyCallUseDef(opcode, dst, src1, src2, &collector) ||
		applyStreamUseDef(opcode, dst, src1, src2, &collector) ||
		applyUtilityUseDef(opcode, dst, &collector) {
		return collector.uses, collector.defs
	}

	return collector.uses, collector.defs
}
