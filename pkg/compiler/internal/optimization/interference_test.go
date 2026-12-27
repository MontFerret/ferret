package optimization

import (
	"math/rand"
	"reflect"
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
			switch r.Intn(9) {
			case 0:
				code = append(code, bytecode.NewInstruction(bytecode.OpLoadZero, reg()))
			case 1, 2:
				code = append(code, bytecode.NewInstruction(bytecode.OpMove, reg(), reg()))
			case 3, 4:
				code = append(code, bytecode.NewInstruction(bytecode.OpMoveTracked, reg(), reg()))
			case 5:
				code = append(code, bytecode.NewInstruction(bytecode.OpAdd, reg(), reg(), reg()))
			case 6:
				code = append(code, bytecode.NewInstruction(bytecode.OpIncr, reg()))
			case 7:
				target := bytecode.Operand(i + 1 + r.Intn(n-i-1))
				code = append(code, bytecode.NewInstruction(bytecode.OpJumpIfFalse, target, reg()))
			default:
				code = append(code, bytecode.NewInstruction(bytecode.OpConcat, reg(), bytecode.NewRegister(1+r.Intn(5)), bytecode.Operand(r.Intn(5))))
			}
		}

		code = append(code, bytecode.NewInstruction(bytecode.OpReturn, reg()))

		program := &bytecode.Program{Bytecode: code, Registers: 10}

		cfg, err := NewBuilder(program).Build()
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

		// The pairs above come from movePairs itself. Coalescing reads the moves
		// on its own, so a move that movePairs misses changes its decisions.
		defCounts := countRegisterDefs(program)
		want := findCoalesceCandidates(program, cfg, full, nil, defCounts)

		if got := findCoalesceCandidates(program, cfg, restricted, nil, defCounts); !reflect.DeepEqual(got, want) {
			t.Fatalf("seed %d: coalescing with move interference = %v, want %v", seed, got, want)
		}
	}
}

// TestCoalescingInterferenceFollowsControlFlow checks which graph the pass
// works with: move pairs only while control flow does not branch, and the full
// graph, which renumbering then colors, once it does.
func TestCoalescingInterferenceFollowsControlFlow(t *testing.T) {
	r1, r2, r3 := bytecode.NewRegister(1), bytecode.NewRegister(2), bytecode.NewRegister(3)

	for name, code := range map[string][]bytecode.Instruction{
		"linear": {
			bytecode.NewInstruction(bytecode.OpLoadZero, r1),
			bytecode.NewInstruction(bytecode.OpLoadZero, r3),
			bytecode.NewInstruction(bytecode.OpMove, r2, r1),
			bytecode.NewInstruction(bytecode.OpIncr, r1),
			bytecode.NewInstruction(bytecode.OpAdd, r3, r3, r2),
			bytecode.NewInstruction(bytecode.OpReturn, r3),
		},
		"branching": {
			bytecode.NewInstruction(bytecode.OpLoadZero, r1),
			bytecode.NewInstruction(bytecode.OpLoadZero, r3),
			bytecode.NewInstruction(bytecode.OpMove, r2, r1),
			bytecode.NewInstruction(bytecode.OpJumpIfFalse, bytecode.Operand(5), r3),
			bytecode.NewInstruction(bytecode.OpIncr, r1),
			bytecode.NewInstruction(bytecode.OpAdd, r3, r3, r2),
			bytecode.NewInstruction(bytecode.OpReturn, r3),
		},
	} {
		t.Run(name, func(t *testing.T) {
			cfg, err := NewBuilder(&bytecode.Program{Bytecode: code, Registers: 4}).Build()
			if err != nil {
				t.Fatal(err)
			}

			liveness := computeLiveness(cfg)
			want := buildInterferenceGraph(cfg, liveness, 4)

			if name == "linear" {
				want = buildMoveInterference(cfg, liveness)
			}

			if got := coalescingInterference(cfg, liveness, 4); !reflect.DeepEqual(got, want) {
				t.Fatalf("interference = %v, want %v", got, want)
			}
		})
	}
}
