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
	emitter.EmitA(bytecode.OpLoadNone, 5)
	catches.PushResumeAtEnd(resumeStart, emitter.MarkAnchor())

	emitter.InsertAx(loopStart, bytecode.OpLoadArray, 6, 0)

	want := []bytecode.Catch{{2, 2, 3}, {4, 5, 5}}
	if got := catches.Resolve(emitter); !slices.Equal(got, want) {
		t.Fatalf("catch table = %v, want %v", got, want)
	}
}
