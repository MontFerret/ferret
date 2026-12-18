package compiler

import (
	"cmp"
	"slices"
	"strings"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/bytecode"
	"github.com/MontFerret/ferret/v2/pkg/source"
)

// The managed VM used to recognize source loops by the "for.in." label and
// WAITFOR cleanup by instruction patterns. The compiler now emits explicit
// markers. At every level they must name exactly what that recognition found,
// so replacing it changes no program's behavior.
func TestManagedMarkersMatchLegacyRecognition(t *testing.T) {
	const (
		loops = iota
		handlers
		none
	)

	cases := []struct {
		query string
		want  int
	}{
		{"RETURN (FOR x IN @src RETURN x)", loops},
		{"RETURN (FOR x IN @src SORT x DESC RETURN x)", loops},
		{"RETURN (FOR x IN @src COLLECT g = x % 20 RETURN g)", loops},
		{"RETURN (FOR x IN @src COLLECT WITH COUNT INTO c RETURN c)", loops},
		{"RETURN (FOR x IN @src COLLECT g = x > 15 INTO items RETURN {g, n: LENGTH(items)})", loops},
		{"RETURN (FOR x IN @src COLLECT AGGREGATE s = SUM(x) RETURN s)", loops},
		{"RETURN (FOR x IN @src LIMIT 1, 1 RETURN x)", loops},
		{"RETURN (FOR x IN @src FILTER x > 10 LIMIT 1 RETURN x)", loops},
		{"RETURN (FOR x IN @src RETURN DISTINCT x % 20)", loops},
		{"RETURN (FOR x, i IN @src RETURN i)", loops},
		{"RETURN (FOR x IN @src FOR y IN @src2 LIMIT 2 RETURN x + y)", loops},
		{"RETURN (FOR x IN @src LET y = (FOR z IN @src2 LIMIT 1 RETURN z) RETURN [x, y])", loops},
		{"RETURN (FOR x IN @src RETURN (FOR y IN @src2 FILTER y == x RETURN y))", loops},
		{"RETURN FIRST((FOR x IN @src RETURN x))", loops},
		{"RETURN (FOR x IN @src RETURN x) ANY == 20", loops},
		{"FUNC f(v) => (FOR x IN v LIMIT 1 RETURN x) FUNC g(v) => f(v) RETURN g(@src)", loops},
		{"RETURN (FOR x IN @src RETURN failx(x))?", loops},
		{"RETURN (FOR x IN @src RETURN x) ON ERROR RETURN 9", loops},
		{"RETURN @src[*]", none},
		{"RETURN LENGTH(@src[*])", none},
		{"RETURN WAITFOR EVENT 'tick' IN @obs WHEN count(@src) > 0 TRIGGER ()", handlers},
		{"RETURN WAITFOR EVENT 'tick' IN @obs WHEN count(@src) > 0 TRIGGER () TIMEOUT 20ms ON TIMEOUT RETURN 0", handlers},
		{"RETURN WAITFOR EVENT 'tick' IN @obs WHEN count(@src) > 0 TRIGGER () ON ERROR RETURN 9", handlers},
		{"RETURN WAITFOR EVENT 'tick' IN @obs WHEN count(@src) > 0 TRIGGER () TIMEOUT 20ms ON ERROR RETURN 9 ON TIMEOUT RETURN 0", handlers},
		{"RETURN WAITFOR EVENT 'tick' IN @obs WHEN count(@src) > 0 TRIGGER () ON ERROR RETRY 1 OR RETURN 9", handlers},
		{"RETURN WAITFOR EVENT 'tick' IN @obs WHEN (FOR x IN @src RETURN x) == [] TRIGGER () ON ERROR RETURN 9", handlers},
		{"RETURN WAITFOR EVENT ANY { 'a' IN @obs 'b' IN @obs } TRIGGER ()", handlers},
		{"RETURN WAITFOR EVENT ANY { 'a' IN @obs 'b' IN @obs } TRIGGER () TIMEOUT 20ms ON TIMEOUT RETURN 0", handlers},
		{"RETURN WAITFOR EVENT ALL { 'a' IN @obs 'b' IN @obs } TRIGGER () ON ERROR RETURN 9", handlers},
		{"RETURN (FOR x IN @a LET e = (WAITFOR EVENT 'tick' IN @obs TRIGGER ()) COLLECT g = e INTO items RETURN g)", handlers},
		// SORT in a nested FOR inserts an instruction ahead of the recorded
		// catch entry, so neither recognition reaches the trigger cleanup.
		{"RETURN (FOR x IN @a FOR y IN @b LET e = (WAITFOR EVENT 'tick' IN @obs TRIGGER ()) SORT e RETURN e)", loops},
		{"RETURN (FOR x IN @a FOR y IN @b LET e = (WAITFOR EVENT 'tick' IN @obs TRIGGER () ON ERROR RETURN 9) SORT e RETURN e)", loops},
		{"RETURN (FOR x IN @a FOR y IN @b LET e = (WAITFOR EVENT 'tick' IN @obs TRIGGER ()) COLLECT g = e INTO items RETURN g)", loops},
	}

	for _, level := range []OptimizationLevel{None, Basic, Full} {
		for _, tc := range cases {
			t.Run(level.String()+"/"+tc.query, func(t *testing.T) {
				program, err := mustNewCompiler(t, WithOptimizationLevel(level)).Compile(t.Context(), source.NewAnonymous(tc.query))
				if err != nil {
					t.Fatal(err)
				}

				if err := bytecode.ValidateProgram(program); err != nil {
					t.Fatalf("invalid markers: %v", err)
				}

				gotLoops := sortedLoops(program.Metadata.ManagedLoops)
				wantLoops := sortedLoops(legacyLoops(program))
				if !slices.Equal(gotLoops, wantLoops) {
					t.Fatalf("loops %v, legacy recognition %v", gotLoops, wantLoops)
				}

				// A lowering that separates ITER from ITNEXT would drop a
				// source loop from both; every condition label must be marked.
				conditions := 0
				for pc, name := range program.Metadata.Labels {
					if strings.HasPrefix(name, "for.in.") && strings.HasSuffix(name, ".cond") &&
						program.Bytecode[pc].Opcode == bytecode.OpIterNext {
						conditions++
					}
				}

				if conditions != len(gotLoops) {
					t.Fatalf("%d source loop conditions, %d marked", conditions, len(gotLoops))
				}

				gotHandlers := sortedHandlers(program.Metadata.CleanupHandlers)
				wantHandlers := sortedHandlers(legacyHandlers(program))
				if !slices.Equal(gotHandlers, wantHandlers) {
					t.Fatalf("handlers %v, legacy recognition %v", gotHandlers, wantHandlers)
				}

				switch tc.want {
				case loops:
					if len(gotLoops) == 0 {
						t.Fatal("no source loop marked")
					}
				case handlers:
					if len(gotHandlers) == 0 {
						t.Fatal("no cleanup handler marked")
					}
				default:
					if len(gotLoops) != 0 || len(gotHandlers) != 0 {
						t.Fatalf("projection marked: %v %v", gotLoops, gotHandlers)
					}
				}
			})
		}
	}
}

// legacyLoops is the label-based recognition the managed VM used before the
// markers: a "for.in." label on an ITNEXT that follows ITER, exiting to CLOSE.
func legacyLoops(program *bytecode.Program) []bytecode.ManagedLoop {
	var out []bytecode.ManagedLoop
	code := program.Bytecode

	for pc := 0; pc+1 < len(code); pc++ {
		next := code[pc+1]
		reg := code[pc].Operands[0]
		if code[pc].Opcode != bytecode.OpIter || next.Opcode != bytecode.OpIterNext || next.Operands[1] != reg ||
			!strings.HasPrefix(program.Metadata.Labels[pc+1], "for.in.") {
			continue
		}

		end := int(next.Operands[0])
		if end > pc+1 && end < len(code) && code[end].Opcode == bytecode.OpClose && code[end].Operands[0] == reg {
			out = append(out, bytecode.ManagedLoop{Iter: pc, Close: end})
		}
	}

	return out
}

// legacyHandlers is the pattern recognition the managed VM used before the
// markers: a guarded CLOSE followed by RETHROW at a catch target, or an ON
// ERROR prelude jumping back to the guarded CLOSE that ends its region.
func legacyHandlers(program *bytecode.Program) []bytecode.CleanupHandler {
	code := program.Bytecode
	found := map[int]bytecode.CleanupHandler{}

	for _, entry := range program.CatchTable {
		pc := entry[2]
		if legacyGuardedClose(code, pc) && code[pc+3].Opcode == bytecode.OpRethrow {
			found[pc] = bytecode.CleanupHandler{Handler: pc, Guard: pc, Rethrow: true}

			continue
		}

		at := pc
		if at < 0 || at >= len(code)-1 || code[at].Opcode != bytecode.OpLoadBool || code[at].Operands[1] != 1 {
			continue
		}

		at++
		if code[at].Opcode == bytecode.OpLoadBool && code[at].Operands[1] == 0 {
			at++
		}

		if at >= len(code) || code[at].Opcode != bytecode.OpJump {
			continue
		}

		guard := int(code[at].Operands[0])
		if entry[1]-2 == guard && legacyGuardedClose(code, guard) {
			found[pc] = bytecode.CleanupHandler{Handler: pc, Guard: guard}
		}
	}

	out := make([]bytecode.CleanupHandler, 0, len(found))
	for _, handler := range found {
		out = append(out, handler)
	}

	return out
}

func sortedLoops(loops []bytecode.ManagedLoop) []bytecode.ManagedLoop {
	out := slices.Clone(loops)
	slices.SortFunc(out, func(a, b bytecode.ManagedLoop) int { return cmp.Compare(a.Iter, b.Iter) })

	return out
}

func sortedHandlers(handlers []bytecode.CleanupHandler) []bytecode.CleanupHandler {
	out := slices.Clone(handlers)
	slices.SortFunc(out, func(a, b bytecode.CleanupHandler) int { return cmp.Compare(a.Handler, b.Handler) })

	return out
}

// legacyGuardedClose is the guarded CLOSE shape the managed VM matched before
// the markers, kept apart from the validator it checks.
func legacyGuardedClose(code []bytecode.Instruction, pc int) bool {
	return pc >= 0 && pc < len(code)-3 &&
		code[pc].Opcode == bytecode.OpJumpIfFalse && int(code[pc].Operands[0]) == pc+3 &&
		code[pc+1].Opcode == bytecode.OpClose && code[pc+2].Opcode == bytecode.OpLoadBool &&
		code[pc+2].Operands[0] == code[pc].Operands[1] && code[pc+2].Operands[1] == 0
}
