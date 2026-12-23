package core_test

import (
	"slices"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/bytecode"
	"github.com/MontFerret/ferret/v2/pkg/compiler/internal/core"
)

func TestEmitterAnchorsFollowInsertionsBeforeTheirBoundary(t *testing.T) {
	emitter := core.NewEmitter()
	loopStart := emitter.NewLabel("loop", "start")

	emitter.MarkLabel(loopStart)
	atLoopStart := emitter.MarkAnchor()
	emitter.EmitA(bytecode.OpLoadNone, 1)
	inside := emitter.MarkAnchor()
	emitter.EmitA(bytecode.OpLoadNone, 2)
	end := emitter.MarkAnchor()

	emitter.InsertAx(loopStart, bytecode.OpLoadArray, 3, 0)

	for name, tc := range map[string]struct {
		anchor core.Anchor
		want   int
	}{
		"at the insertion point": {atLoopStart, 0},
		"after one instruction":  {inside, 2},
		"at the end":             {end, 3},
	} {
		if got := emitter.AnchorPosition(tc.anchor); got != tc.want {
			t.Errorf("anchor %s = %d, want %d", name, got, tc.want)
		}
	}

	if got := emitter.Bytecode()[0].Opcode; got != bytecode.OpLoadArray {
		t.Fatalf("inserted opcode = %s, want %s", got, bytecode.OpLoadArray)
	}
}

func TestEmitterAnchorsAfterTruncationMoveToTheNewEnd(t *testing.T) {
	emitter := core.NewEmitter()
	emitter.EmitA(bytecode.OpLoadNone, 1)
	kept := emitter.MarkAnchor()
	emitter.EmitA(bytecode.OpLoadNone, 2)
	dropped := emitter.MarkAnchor()

	emitter.Truncate(1)

	if got := emitter.AnchorPosition(kept); got != 1 {
		t.Errorf("kept anchor = %d, want 1", got)
	}

	if got := emitter.AnchorPosition(dropped); got != 1 {
		t.Errorf("dropped anchor = %d, want 1", got)
	}
}

func TestEmitterTruncatePreservesAnchorOrder(t *testing.T) {
	for name, emitter := range map[string]*core.Emitter{
		"normal":        core.NewEmitter(),
		"position only": core.NewPositionOnlyEmitter(),
	} {
		t.Run(name, func(t *testing.T) {
			emitter.Truncate(0)
			start := emitter.MarkAnchor()
			emitter.EmitA(bytecode.OpLoadNone, 1)
			loop := emitter.NewLabel()
			emitter.MarkLabel(loop)
			atCut := emitter.MarkAnchor()
			same := emitter.MarkAnchor()
			emitter.EmitA(bytecode.OpLoadNone, 2)
			inside := emitter.MarkAnchor()
			emitter.EmitA(bytecode.OpLoadNone, 3)
			end := emitter.MarkAnchor()
			emitter.InsertAx(loop, bytecode.OpLoadArray, 4, 0)

			emitter.Truncate(1)
			emitter.Truncate(1)
			emitter.EmitA(bytecode.OpLoadNone, 5)
			appended := emitter.MarkAnchor()
			anchors := []core.Anchor{start, atCut, same, inside, end, appended}
			for i, want := range []int{0, 1, 1, 1, 1, 2} {
				if got := emitter.AnchorPosition(anchors[i]); got != want {
					t.Errorf("anchor %d after append = %d, want %d", i, got, want)
				}
			}

			emitter.Truncate(0)
			for i, anchor := range anchors {
				if got := emitter.AnchorPosition(anchor); got != 0 {
					t.Errorf("anchor %d after truncating to zero = %d", i, got)
				}
			}
		})
	}
}

func TestEmitterInsertionRetargetsBackwardReferences(t *testing.T) {
	emitter := core.NewEmitter()
	outerStart := emitter.NewLabel("outer", "start")
	innerCond := emitter.NewLabel("inner", "cond")
	matchFail := emitter.NewLabel("match", "fail")

	emitter.MarkLabel(outerStart)
	emitter.EmitA(bytecode.OpLoadNone, 1)
	emitter.MarkLabel(innerCond)
	emitter.MarkLabel(matchFail)
	emitter.EmitA(bytecode.OpLoadNone, 2)
	emitter.EmitJump(innerCond)
	emitter.EmitMatchLoadPropertyConst(3, 4, 5, matchFail)

	emitter.InsertAx(outerStart, bytecode.OpLoadArray, 6, 0)

	condPC, ok := emitter.LabelPosition(innerCond)
	if !ok || condPC != 2 {
		t.Fatalf("inner condition label = %d, %t, want 2", condPC, ok)
	}

	jump := emitter.Bytecode()[3]
	if jump.Opcode != bytecode.OpJump || int(jump.Operands[0]) != condPC {
		t.Fatalf("backward jump = %s %d, want %s %d", jump.Opcode, jump.Operands[0], bytecode.OpJump, condPC)
	}

	if got := emitter.MatchFailTargets(); !slices.Equal(got, []int{-1, -1, -1, -1, condPC}) {
		t.Fatalf("match-fail targets = %v, want backward target %d", got, condPC)
	}
}

func TestEmitterInsertionPreservesEarlierJumpTarget(t *testing.T) {
	emitter := core.NewEmitter()
	before := emitter.NewLabel("before")
	start := emitter.NewLabel("start")

	emitter.MarkLabel(before)
	emitter.EmitLoadNone(bytecode.NewRegister(1))
	emitter.MarkLabel(start)
	emitter.EmitLoadNone(bytecode.NewRegister(2))
	emitter.EmitJump(before)

	emitter.InsertAx(start, bytecode.OpLoadArray, bytecode.NewRegister(3), 0)

	beforePC, ok := emitter.LabelPosition(before)
	if !ok || beforePC != 0 {
		t.Fatalf("label before the insertion = %d, %t, want 0, true", beforePC, ok)
	}

	jump := emitter.Bytecode()[3]
	if jump.Opcode != bytecode.OpJump || int(jump.Operands[0]) != beforePC {
		t.Fatalf("backward jump = %s %d, want %s %d", jump.Opcode, jump.Operands[0], bytecode.OpJump, beforePC)
	}
}

func TestCatchStackResolvesRegionsAfterInsertion(t *testing.T) {
	emitter := core.NewEmitter()
	loopStart := emitter.NewLabel("loop", "start")
	catches := core.NewCatchStack()

	emitter.MarkLabel(loopStart)
	emitter.EmitA(bytecode.OpLoadNone, 1)

	start := emitter.MarkAnchor()
	emitter.EmitA(bytecode.OpLoadNone, 2)
	end := emitter.MarkAnchor()
	emitter.EmitA(bytecode.OpLoadNone, 3)
	catches.Push(start, end, end)

	resumeStart := emitter.MarkAnchor()
	emitter.EmitA(bytecode.OpLoadNone, 4)
	exit := emitter.NewLabel("loop", "end")
	emitter.MarkLabel(exit)
	emitter.EmitA(bytecode.OpClose, 5)
	emitter.EmitA(bytecode.OpLoadZero, 6)
	catches.PushLoop(resumeStart, emitter.MarkAnchor(), exit)

	rethrowStart := emitter.MarkAnchor()
	emitter.EmitA(bytecode.OpLoadNone, 2)
	catches.PushRethrow(rethrowStart, emitter.MarkAnchor())

	emitter.InsertAx(loopStart, bytecode.OpLoadArray, 6, 0)

	want := []bytecode.Catch{{2, 2, 3}, {4, 6, 5}, {7, 7, 8}}
	got, rethrows := catches.Resolve(emitter)
	if !slices.Equal(rethrows, []int{8}) {
		t.Fatalf("rethrow handlers = %v, want [8]", rethrows)
	}

	if !slices.Equal(got, want) {
		t.Fatalf("catch table = %v, want %v", got, want)
	}
}

func TestEmitterLoopEntryIncludesInsertedSetup(t *testing.T) {
	emitter := core.NewEmitter()
	outer := emitter.NewLabel("outer", "start")
	entry := emitter.NewLabel("entry")
	loop := emitter.NewLabel("loop", "start")

	emitter.MarkLabel(outer)
	emitter.EmitJumpIfFalse(1, entry)
	emitter.MarkLabel(entry)
	emitter.MarkLabel(loop)
	emitter.EmitAx(bytecode.OpDataSetCollector, 2, int(bytecode.CollectorTypeAggregate))

	// The projection belongs to every entry into this loop, including a
	// later poll. An enclosing loop can then insert its own setup.
	emitter.InsertAx(loop, bytecode.OpLoadArray, 3, 8)
	emitter.EmitJump(entry)
	emitter.InsertAx(outer, bytecode.OpDataSetSorter, 4, 0)

	code := emitter.Bytecode()
	jumps := 0

	for pc, inst := range code {
		if inst.Opcode != bytecode.OpJumpIfFalse && inst.Opcode != bytecode.OpJump {
			continue
		}

		jumps++
		target := int(inst.Operands[0])
		if target < 0 || target >= len(code) || code[target].Opcode != bytecode.OpLoadArray {
			t.Errorf("jump at pc %d targets pc %d, want the projection buffer initialization", pc, target)
		}
	}

	if jumps != 2 {
		t.Errorf("entry jumps = %d, want a forward and a backward jump", jumps)
	}
}

func TestEmitterRepeatedInsertionKeepsEntryAndPatchLocationDistinct(t *testing.T) {
	emitter := core.NewEmitter()
	outer := emitter.NewLabel()
	// The two roles depend on label identity, even with identical names.
	entry := emitter.NewLabel("start")
	loop := emitter.NewLabel("start")

	emitter.MarkLabel(outer)
	emitter.EmitMatchLoadPropertyConst(1, 2, 3, entry)
	entryPC := emitter.Size()
	emitter.MarkLabel(entry)
	emitter.MarkLabel(loop)
	emitter.EmitAx(bytecode.OpDataSetCollector, 4, 0)
	emitter.InsertAx(loop, bytecode.OpLoadArray, 5, 8)
	emitter.EmitMatchLoadPropertyConst(6, 2, 3, entry)
	emitter.InsertAxy(loop, bytecode.OpDataSetSorter, 7, 1, 2)

	if got, ok := emitter.LabelPosition(entry); !ok || got != entryPC {
		t.Fatalf("entry label after both insertions = %d, %t, want %d, true", got, ok, entryPC)
	}

	emitter.InsertAx(outer, bytecode.OpLoadArray, 8, 0)
	emitter.Patchx(loop, int(bytecode.CollectorTypeAggregate))

	if got := emitter.MatchFailTargets(); !slices.Equal(got, []int{-1, 2, -1, -1, -1, 2}) {
		t.Errorf("match failures = %v, want both to enter the first loop setup at pc 2", got)
	}

	want := []bytecode.Instruction{
		bytecode.NewInstruction(bytecode.OpLoadArray, 5, 8, bytecode.NoopOperand),
		bytecode.NewInstruction(bytecode.OpDataSetSorter, 7, 1, 2),
		bytecode.NewInstruction(bytecode.OpDataSetCollector, 4, bytecode.Operand(bytecode.CollectorTypeAggregate)),
	}
	if got := emitter.Bytecode()[2:5]; !slices.Equal(got, want) {
		t.Errorf("setup and patched collector = %v, want %v", got, want)
	}
}
