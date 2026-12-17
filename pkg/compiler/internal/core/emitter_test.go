package core_test

import (
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/bytecode"
	"github.com/MontFerret/ferret/v2/pkg/compiler/internal/core"
)

func TestEmitterInsertRetargetsBackwardReferences(t *testing.T) {
	emitter := core.NewEmitter()
	before := emitter.NewLabel("before")
	start := emitter.NewLabel("start")
	after := emitter.NewLabel("after")

	emitter.MarkLabel(before)
	emitter.EmitLoadNone(bytecode.NewRegister(1))
	emitter.MarkLabel(start)
	emitter.EmitLoadNone(bytecode.NewRegister(2))
	emitter.MarkLabel(after)
	emitter.EmitLoadNone(bytecode.NewRegister(3))
	emitter.EmitJump(after)
	emitter.EmitJump(before)
	emitter.EmitMatchLoadPropertyConst(bytecode.NewRegister(4), bytecode.NewRegister(3), bytecode.NewConstant(0), after)

	emitter.InsertAx(start, bytecode.OpLoadArray, bytecode.NewRegister(5), 0)

	code := emitter.Bytecode()

	afterPos, _ := emitter.LabelPosition(after)
	if afterPos != 3 {
		t.Fatalf("label after the insertion = %d, want 3", afterPos)
	}
	if got := int(code[4].Operands[0]); got != afterPos {
		t.Fatalf("jump back over the insertion = %d, want %d", got, afterPos)
	}
	if got := emitter.MatchFailTargets()[6]; got != afterPos {
		t.Fatalf("match-fail target back over the insertion = %d, want %d", got, afterPos)
	}

	beforePos, _ := emitter.LabelPosition(before)
	if beforePos != 0 {
		t.Fatalf("label before the insertion = %d, want 0", beforePos)
	}
	if got := int(code[5].Operands[0]); got != beforePos {
		t.Fatalf("jump to a label before the insertion = %d, want %d", got, beforePos)
	}
}
