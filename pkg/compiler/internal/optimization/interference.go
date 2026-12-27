package optimization

import "github.com/MontFerret/ferret/v2/pkg/bytecode"

// coalescingInterference returns the interference answers register coalescing
// needs for cfg. Renumbering colors the whole graph only when control flow
// branches; without branches, move coalescing asks only about the two sides of
// each move.
//
// cfg and liveness are arguments on purpose. The pass replaces both after it
// coalesces moves, and a closure over them would keep the superseded liveness
// sets reachable while the next ones are computed.
func coalescingInterference(cfg *ControlFlowGraph, liveness map[int]*LivenessInfo, numRegisters int) map[int]map[int]bool {
	if isLinearCFG(cfg) {
		return buildMoveInterference(cfg, liveness)
	}

	return buildInterferenceGraph(cfg, liveness, numRegisters)
}

// movePairs returns, for every register of a register-to-register move, the
// registers it is moved to or from. These are the only pairs whose interference
// move coalescing asks about.
func movePairs(cfg *ControlFlowGraph) map[int]map[int]bool {
	pairs := make(map[int]map[int]bool)

	add := func(a, b int) {
		if pairs[a] == nil {
			pairs[a] = make(map[int]bool)
		}

		pairs[a][b] = true
	}

	for _, block := range cfg.Blocks {
		for _, inst := range block.Instructions {
			if inst.Opcode != bytecode.OpMove && inst.Opcode != bytecode.OpMoveTracked {
				continue
			}

			dst, src := inst.Operands[0], inst.Operands[1]
			if dst.IsRegister() && src.IsRegister() && dst.Register() != src.Register() {
				add(dst.Register(), src.Register())
				add(src.Register(), dst.Register())
			}
		}
	}

	return pairs
}

// buildMoveInterference records interference between move pairs only. The full
// graph has an edge for every two registers live at once, which is quadratic in
// the length of an argument or element list; a linear program needs no more of
// it than this.
func buildMoveInterference(cfg *ControlFlowGraph, liveness map[int]*LivenessInfo) map[int]map[int]bool {
	pairs := movePairs(cfg)
	graph := make(map[int]map[int]bool)

	if len(pairs) == 0 {
		return graph
	}

	// connect records reg against each of its partners found in set.
	connect := func(reg int, set map[int]bool) {
		add := func(other int) {
			if other == reg {
				return
			}

			if graph[reg] == nil {
				graph[reg] = make(map[int]bool)
			}

			if graph[other] == nil {
				graph[other] = make(map[int]bool)
			}

			graph[reg][other] = true
			graph[other][reg] = true
		}

		partners := pairs[reg]
		if len(partners) <= len(set) {
			for other := range partners {
				if set[other] {
					add(other)
				}
			}

			return
		}

		for other := range set {
			if partners[other] {
				add(other)
			}
		}
	}

	for _, block := range cfg.Blocks {
		info := liveness[block.ID]

		live := make(map[int]bool, len(info.LiveOut))
		for reg := range info.LiveOut {
			live[reg] = true
		}

		for i := len(block.Instructions) - 1; i >= 0; i-- {
			inst := block.Instructions[i]
			uses, defs := instructionUseDef(inst)

			if inst.Opcode != bytecode.OpMove && inst.Opcode != bytecode.OpMoveTracked {
				together := make(map[int]bool, len(uses)+len(defs))
				for _, reg := range uses {
					together[reg] = true
				}

				for _, reg := range defs {
					together[reg] = true
				}

				for reg := range together {
					connect(reg, together)
				}
			}

			for _, def := range defs {
				connect(def, live)
			}

			for _, def := range defs {
				delete(live, def)
			}

			for _, use := range uses {
				live[use] = true
			}
		}
	}

	return graph
}

// buildInterferenceGraph creates an interference graph from liveness information
func buildInterferenceGraph(cfg *ControlFlowGraph, liveness map[int]*LivenessInfo, numRegisters int) map[int]map[int]bool {
	graph := make(map[int]map[int]bool)

	// Initialize graph
	for i := 0; i < numRegisters; i++ {
		graph[i] = make(map[int]bool)
	}

	// Two registers interfere if they are both live at the same program point
	for _, block := range cfg.Blocks {
		info := liveness[block.ID]

		// Start with live-out at block end and walk instructions backward.
		live := make(map[int]bool, len(info.LiveOut))
		for reg := range info.LiveOut {
			live[reg] = true
		}

		for i := len(block.Instructions) - 1; i >= 0; i-- {
			inst := block.Instructions[i]
			uses, defs := instructionUseDef(inst)

			// Registers used/defined in the same instruction interfere,
			// except for moves where dst/src coalescing is desirable.
			if inst.Opcode != bytecode.OpMove && inst.Opcode != bytecode.OpMoveTracked {
				regs := make([]int, 0, len(uses)+len(defs))
				regs = append(regs, uses...)
				regs = append(regs, defs...)

				for x := 0; x < len(regs); x++ {
					for y := x + 1; y < len(regs); y++ {
						rx, ry := regs[x], regs[y]

						if rx == ry {
							continue
						}

						graph[rx][ry] = true
						graph[ry][rx] = true
					}
				}
			}

			// Add interferences: defs interfere with all currently-live regs.
			for _, def := range defs {
				for reg := range live {
					if reg == def {
						continue
					}

					graph[def][reg] = true
					graph[reg][def] = true
				}
			}

			// Update live = (live - defs) U uses
			for _, def := range defs {
				delete(live, def)
			}

			for _, use := range uses {
				live[use] = true
			}
		}
	}

	return graph
}

func collectPinnedRegs(program *bytecode.Program) map[int]bool {
	unsafeRegs := make(map[int]bool)

	for _, udf := range program.Functions.UserDefined {
		for reg := 1; reg <= udf.Params; reg++ {
			unsafeRegs[reg] = true
		}
	}

	markFixedRange := func(start bytecode.Operand, count int) {
		if !start.IsRegister() {
			return
		}

		startReg := start.Register()

		if startReg <= 0 || count <= 0 {
			return
		}

		for r := startReg; r < startReg+count; r++ {
			unsafeRegs[r] = true
		}
	}

	for i := range program.Bytecode {
		inst := program.Bytecode[i]

		if inst.Opcode == bytecode.OpMakeCell {
			dst := inst.Operands[0]

			if dst.IsRegister() && dst.Register() > 0 {
				unsafeRegs[dst.Register()] = true
			}
		}

		if bytecode.IsCallOpcode(inst.Opcode) {
			start := inst.Operands[1]
			end := inst.Operands[2]

			if start.IsRegister() && end.IsRegister() {
				startReg := start.Register()
				endReg := end.Register()

				// Keep multi-arg call ranges fixed so [src1..src2] remains valid
				// after any register remapping. Single-arg calls are safe to rename.
				if startReg > 0 && endReg > startReg {
					for r := startReg; r <= endReg; r++ {
						unsafeRegs[r] = true
					}
				}
			}
		}

		if inst.Opcode == bytecode.OpConcat {
			markFixedRange(inst.Operands[1], int(inst.Operands[2]))
		}
	}

	return unsafeRegs
}
