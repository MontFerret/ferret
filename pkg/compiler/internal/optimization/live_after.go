package optimization

import (
	"sort"

	"github.com/MontFerret/ferret/v2/pkg/bytecode"
)

type (
	// liveAfterIndex answers "is reg live after instruction i" for one
	// instruction sequence. Materializing the live set after every instruction
	// costs instructions times live registers; recording where each register is
	// mentioned costs only the operands.
	liveAfterIndex struct {
		mentions map[int][]regMention
		liveOut  map[int]bool
	}

	// regMention is one instruction that names a register. used is false when
	// the instruction only writes it.
	regMention struct {
		at   int
		used bool
	}
)

func newLiveAfterIndex(instructions []bytecode.Instruction, liveOut map[int]bool) liveAfterIndex {
	mentions := make(map[int][]regMention)

	for i, inst := range instructions {
		uses, defs := instructionUseDef(inst)

		for _, reg := range defs {
			mentions[reg] = append(mentions[reg], regMention{at: i})
		}

		// An instruction that reads and writes a register reads it first, so
		// its mention counts as a read. This relies on instructionUseDef
		// listing a register at most once among an instruction's definitions.
		for _, reg := range uses {
			list := mentions[reg]
			if n := len(list); n > 0 && list[n-1].at == i {
				list[n-1].used = true

				continue
			}

			mentions[reg] = append(list, regMention{at: i, used: true})
		}
	}

	return liveAfterIndex{mentions: mentions, liveOut: liveOut}
}

// live reports whether reg is read after instruction i before being rewritten,
// or survives to the end of the sequence and is live out of it.
func (x liveAfterIndex) live(i, reg int) bool {
	list := x.mentions[reg]

	next := sort.Search(len(list), func(k int) bool { return list[k].at > i })
	if next < len(list) {
		return list[next].used
	}

	return x.liveOut[reg]
}
