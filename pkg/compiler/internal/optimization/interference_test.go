package optimization

import (
	"math/rand"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/bytecode"
)

// TestMoveInterferenceMatchesFullGraph checks that the graph restricted to move
// pairs answers every question move coalescing asks as the full graph does.
func TestMoveInterferenceMatchesFullGraph(t *testing.T) {
	for seed := range 3000 {
		r := rand.New(rand.NewSource(int64(seed)))
		reg := func() bytecode.Operand { return bytecode.NewRegister(1 + r.Intn(9)) }
		n := 2 + r.Intn(30)
		code := make([]bytecode.Instruction, 0, n)

		for i := range n - 1 {
			switch r.Intn(8) {
			case 0:
				code = append(code, bytecode.NewInstruction(bytecode.OpLoadZero, reg()))
			case 1, 2, 3:
				code = append(code, bytecode.NewInstruction(bytecode.OpMove, reg(), reg()))
			case 4:
				code = append(code, bytecode.NewInstruction(bytecode.OpAdd, reg(), reg(), reg()))
			case 5:
				code = append(code, bytecode.NewInstruction(bytecode.OpIncr, reg()))
			case 6:
				target := bytecode.Operand(i + 1 + r.Intn(n-i-1))
				code = append(code, bytecode.NewInstruction(bytecode.OpJumpIfFalse, target, reg()))
			default:
				code = append(code, bytecode.NewInstruction(bytecode.OpConcat, reg(), bytecode.NewRegister(1+r.Intn(5)), bytecode.Operand(r.Intn(5))))
			}
		}

		code = append(code, bytecode.NewInstruction(bytecode.OpReturn, reg()))

		cfg, err := NewBuilder(&bytecode.Program{Bytecode: code, Registers: 10}).Build()
		if err != nil {
			t.Fatalf("seed %d: %v", seed, err)
		}

		liveness := computeLiveness(cfg)
		full := buildInterferenceGraph(cfg, liveness, 10)
		restricted := buildMoveInterference(cfg, liveness)

		for a, partners := range movePairs(cfg) {
			for b := range partners {
				if restricted[a][b] != full[a][b] {
					t.Fatalf("seed %d: interference of R%d and R%d = %v, want %v", seed, a, b, restricted[a][b], full[a][b])
				}
			}
		}
	}
}
