package compiler_test

import (
	"fmt"
	"slices"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/bytecode"
	"github.com/MontFerret/ferret/v2/test/spec"
	. "github.com/MontFerret/ferret/v2/test/spec/compile"
	"github.com/MontFerret/ferret/v2/test/spec/compile/inspect"
)

func TestCollectProjectionCollectorOperands(t *testing.T) {
	cases := []struct {
		name         string
		query        string
		valueOpcodes []bytecode.Opcode
	}{
		{
			name:         "default",
			query:        "RETURN FOR i IN [1,2] { COLLECT g = i INTO groups RETURN [g, groups] }",
			valueOpcodes: []bytecode.Opcode{bytecode.OpObjectSetConst},
		},
		{
			name:         "keep",
			query:        "RETURN FOR i IN [1,2] { COLLECT g = i INTO groups KEEP i RETURN [g, groups] }",
			valueOpcodes: []bytecode.Opcode{bytecode.OpObjectSetConst},
		},
		{
			name:         "scalar",
			query:        "RETURN FOR i IN [1,2] { COLLECT g = i INTO groups = i + 100 RETURN [g, groups] }",
			valueOpcodes: []bytecode.Opcode{bytecode.OpAdd, bytecode.OpAddConst},
		},
		{
			name: "dynamic",
			query: `FUNC project(v) => v
RETURN FOR i IN [1,2] { COLLECT g = i INTO groups = project(i) RETURN [g, groups] }`,
			valueOpcodes: []bytecode.Opcode{bytecode.OpCall},
		},
	}

	specs := make([]spec.Spec, 0, len(cases))
	for _, tc := range cases {
		specs = append(specs, ProgramCheck(tc.query, func(prog *bytecode.Program) error {
			return checkCollectProjectionOperands(prog, tc.valueOpcodes)
		}, tc.name))
	}
	RunSpecsLevels(t, specs, spec.AllOptimizationLevels()...)
}

func checkCollectProjectionOperands(prog *bytecode.Program, valueOpcodes []bytecode.Opcode) error {
	push, ok := inspect.FindFirstOpcodeIndex(prog.Bytecode, bytecode.OpPushKV)
	if !ok {
		return fmt.Errorf("expected OpPushKV in bytecode")
	}

	key, value := prog.Bytecode[push].Operands[1], prog.Bytecode[push].Operands[2]
	if !key.IsRegister() || !value.IsRegister() || key == value {
		return fmt.Errorf("expected separate key and projection registers, got %v and %v", key, value)
	}

	keyOp, ok := inspect.LastRegisterDefOpcodeBefore(prog.Bytecode, push, key.Register())
	if !ok || keyOp != bytecode.OpIterValue {
		return fmt.Errorf("expected iterator value to reach the collector key, got %s (found: %t)", keyOp, ok)
	}

	// Object writes update the projection in place. The collector can consume
	// that object or an expression result directly.
	valueOp, ok := inspect.LastRegisterDefOpcodeBefore(prog.Bytecode, push, value.Register())
	if !ok || !slices.Contains(valueOpcodes, valueOp) {
		return fmt.Errorf("expected projection from %v, got %s (found: %t)", valueOpcodes, valueOp, ok)
	}

	return nil
}

func TestCollectAggregateGlobalPlanUsesAggregateUpdateOpcode(t *testing.T) {
	RunSpecs(t, []spec.Spec{
		ProgramCheck(`
LET users = [1, 2, 3]

FOR u IN users
	COLLECT AGGREGATE total = SUM(u)
	RETURN total
`, func(prog *bytecode.Program) error {
			if !inspect.HasOpcode(prog, bytecode.OpAggregateUpdate) {
				return fmt.Errorf("expected plan-backed global aggregation to use OpAggregateUpdate")
			}

			if inspect.HasOpcode(prog, bytecode.OpPushKV) {
				return fmt.Errorf("expected plan-backed global aggregation to avoid generic PushKV writes")
			}

			return nil
		}, "global aggregate uses aggregate update"),
	})
}

func TestCollectAggregateGlobalIntoUsesProjectionBufferArrayPush(t *testing.T) {
	RunSpecs(t, []spec.Spec{
		ProgramCheck(`
LET users = [1, 2, 3]

FOR u IN users
	COLLECT AGGREGATE total = SUM(u) INTO groups
	RETURN groups
`, func(prog *bytecode.Program) error {
			if !inspect.HasOpcode(prog, bytecode.OpAggregateUpdate) {
				return fmt.Errorf("expected global aggregate INTO to use OpAggregateUpdate")
			}

			if !inspect.HasOpcode(prog, bytecode.OpArrayPush) {
				return fmt.Errorf("expected global aggregate INTO to append projection rows into a hidden array")
			}

			if inspect.HasOpcode(prog, bytecode.OpPushKV) {
				return fmt.Errorf("expected global aggregate INTO to avoid pushing projection rows into the aggregate collector")
			}

			return nil
		}, "global aggregate into uses projection buffer"),
	})
}

func TestCollectProjectionCountUsesDedicatedCounterIncrement(t *testing.T) {
	RunSpecs(t, []spec.Spec{
		ProgramCheck(`
FOR i IN 1..10
	COLLECT WITH COUNT INTO total
	RETURN total
`, func(prog *bytecode.Program) error {
			if !inspect.HasOpcode(prog, bytecode.OpCounterInc) {
				return fmt.Errorf("expected COLLECT WITH COUNT INTO to use OpCounterInc")
			}

			if inspect.HasOpcode(prog, bytecode.OpPushKV) {
				return fmt.Errorf("expected COLLECT WITH COUNT INTO to avoid generic PushKV collector writes")
			}

			return nil
		}, "collect with count uses counter increment"),
	})
}
