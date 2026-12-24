package optimization

import (
	"math/rand"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/bytecode"
)

// TestLiveAfterIndexAgainstLiveSets compares the index with the live sets a
// backward walk produces.
func TestLiveAfterIndexAgainstLiveSets(t *testing.T) {
	for seed := range 2000 {
		r := rand.New(rand.NewSource(int64(seed)))
		reg := func() bytecode.Operand { return bytecode.NewRegister(1 + r.Intn(6)) }
		code := make([]bytecode.Instruction, 1+r.Intn(30))

		for i := range code {
			switch r.Intn(5) {
			case 0:
				code[i] = bytecode.NewInstruction(bytecode.OpLoadZero, reg())
			case 1:
				code[i] = bytecode.NewInstruction(bytecode.OpMove, reg(), reg())
			case 2:
				code[i] = bytecode.NewInstruction(bytecode.OpAdd, reg(), reg(), reg())
			case 3:
				code[i] = bytecode.NewInstruction(bytecode.OpIncr, reg())
			default:
				code[i] = bytecode.NewInstruction(bytecode.OpConcat, reg(), bytecode.NewRegister(1+r.Intn(3)), bytecode.Operand(r.Intn(4)))
			}
		}

		liveOut := map[int]bool{}
		if r.Intn(2) == 0 {
			liveOut[1+r.Intn(6)] = true
		}

		index := newLiveAfterIndex(code, liveOut)
		live := map[int]bool{}

		for k := range liveOut {
			live[k] = true
		}

		for i := len(code) - 1; i >= 0; i-- {
			for candidate := range 8 {
				if got := index.live(i, candidate); got != live[candidate] {
					t.Fatalf("seed %d: live(%d, %d) = %v, want %v", seed, i, candidate, got, live[candidate])
				}
			}

			uses, defs := instructionUseDef(code[i])
			for _, def := range defs {
				delete(live, def)
			}

			for _, use := range uses {
				live[use] = true
			}
		}
	}
}

// TestRegisterPoolHandsOutTheLowestFreeRegister compares the pool with a scan
// from the first register.
func TestRegisterPoolHandsOutTheLowestFreeRegister(t *testing.T) {
	for seed := range 500 {
		r := rand.New(rand.NewSource(int64(seed)))
		pinned := map[int]bool{1 + r.Intn(8): true, 1 + r.Intn(8): true}
		pool := newRegisterPool(pinned)
		inUse := map[int]bool{}

		for step := range 300 {
			if r.Intn(2) == 0 {
				want := 1
				for pinned[want] || inUse[want] {
					want++
				}

				if got := pool.lowest(); got != want {
					t.Fatalf("seed %d step %d: lowest = %d, want %d", seed, step, got, want)
				}

				// A register may be asked for and left unclaimed.
				if r.Intn(4) != 0 {
					pool.claim(want)
					inUse[want] = true
				}

				continue
			}

			reg := 1 + r.Intn(20)
			if inUse[reg] {
				pool.release(reg)
				inUse[reg] = false
			}
		}
	}
}
