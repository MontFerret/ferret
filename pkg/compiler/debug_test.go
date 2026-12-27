package compiler

import (
	"fmt"
	"reflect"
	"slices"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/bytecode"
	"github.com/MontFerret/ferret/v2/pkg/bytecode/artifact"
	"github.com/MontFerret/ferret/v2/pkg/source"
)

func TestWithDebugInfoEmitsLogicalPointsAndForcesNone(t *testing.T) {
	program, err := mustNewCompiler(t, WithOptimizationLevel(Full), WithDebugInfo()).Compile(t.Context(),
		source.New("debug.fql", "LET x = 1\nVAR y = 2\ny = y + x\nRETURN y"),
	)
	if err != nil {
		t.Fatal(err)
	}

	if program.Metadata.OptimizationLevel != int(None) {
		t.Fatalf("optimization level = %d, want %d", program.Metadata.OptimizationLevel, None)
	}

	if len(program.Metadata.DebugPoints) != 4 {
		t.Fatalf("expected four debug points, got %#v", program.Metadata.DebugPoints)
	}
	assertSourcePointsMatchDebugPoints(t, program)

	if len(program.Metadata.DebugPoints[0].Bindings) != 0 {
		t.Fatalf("first declaration must not be visible before execution: %#v", program.Metadata.DebugPoints[0])
	}

	if got := program.Metadata.DebugPoints[1].Bindings; len(got) != 1 || got[0].Name != "x" {
		t.Fatalf("unexpected second point bindings: %#v", got)
	}

	if got := program.Metadata.DebugPoints[2].Bindings; len(got) != 2 {
		t.Fatalf("unexpected assignment bindings: %#v", got)
	}
}

func TestWithDebugInfoForcesNoneAfterLaterOptimizationOption(t *testing.T) {
	program, err := mustNewCompiler(
		t,
		WithDebugInfo(),
		WithOptimizationLevel(Full),
	).Compile(t.Context(), source.NewAnonymous("RETURN 1"))
	if err != nil {
		t.Fatal(err)
	}

	if program.Metadata.OptimizationLevel != int(None) {
		t.Fatalf("optimization level = %d, want %d", program.Metadata.OptimizationLevel, None)
	}
	if len(program.Metadata.DebugPoints) == 0 {
		t.Fatal("expected debug points")
	}
}

func TestDebugInfoArtifactRoundTrip(t *testing.T) {
	program, err := mustNewCompiler(t, WithDebugInfo()).Compile(t.Context(), source.New("debug.fql", "FOR i IN 1..2\n  RETURN i"))
	if err != nil {
		t.Fatal(err)
	}

	for _, format := range []artifact.FormatID{artifact.FormatJSON, artifact.FormatMsgPack} {
		t.Run(fmt.Sprintf("format_%d", format), func(t *testing.T) {
			data, err := artifact.Marshal(program, artifact.WithFormat(format))
			if err != nil {
				t.Fatal(err)
			}

			decoded, err := artifact.Unmarshal(data)
			if err != nil {
				t.Fatal(err)
			}

			if !reflect.DeepEqual(decoded.Metadata.DebugPoints, program.Metadata.DebugPoints) {
				t.Fatalf("debug points mismatch: got %#v, want %#v", decoded.Metadata.DebugPoints, program.Metadata.DebugPoints)
			}
			if !reflect.DeepEqual(decoded.Bytecode, program.Bytecode) {
				t.Fatalf("bytecode mismatch: got %#v, want %#v", decoded.Bytecode, program.Bytecode)
			}
			assertSourcePointsMatchDebugPoints(t, decoded)
		})
	}
}

func TestDebugInfoSourcePointsFollowLoopStartInsertions(t *testing.T) {
	// Each clause inserts setup at the start of a loop whose body already holds source points.
	queries := map[string]string{
		"nested SORT":                        "RETURN (FOR x IN [1, 2] FOR y IN [3]\n LET e = x + y\n SORT e\n RETURN e)",
		"nested COLLECT INTO":                "RETURN (FOR x IN [1, 2] FOR y IN [3]\n LET e = x + y\n COLLECT k = e INTO g = y\n RETURN [k, g])",
		"single loop COLLECT AGGREGATE INTO": "RETURN (FOR x IN [1, 2]\n LET e = x * 2\n COLLECT AGGREGATE m = MAX(e) INTO g = e\n RETURN [m, g])",
	}

	for name, query := range queries {
		t.Run(name, func(t *testing.T) {
			program, err := mustNewCompiler(t, WithDebugInfo()).Compile(t.Context(), source.NewAnonymous(query))
			if err != nil {
				t.Fatal(err)
			}

			assertSourcePointsMatchDebugPoints(t, program)

			if err := bytecode.ValidateProgram(program); err != nil {
				t.Fatalf("debug program is invalid: %v", err)
			}
		})
	}
}

func TestNormalCompilationDoesNotEmitDebugPoints(t *testing.T) {
	program, err := mustNewCompiler(t, WithOptimizationLevel(Full)).Compile(t.Context(), source.NewAnonymous("LET x = 1\nRETURN x"))
	if err != nil {
		t.Fatal(err)
	}

	if len(program.Metadata.DebugPoints) != 0 {
		t.Fatalf("normal compilation emitted debug points: %#v", program.Metadata.DebugPoints)
	}

	for pc, inst := range program.Bytecode {
		if inst.Opcode == bytecode.OpSourcePoint {
			t.Fatalf("normal compilation emitted source point at pc %d", pc)
		}
	}

	if program.Metadata.OptimizationLevel != int(Full) {
		t.Fatalf("normal compilation optimization level = %d, want %d", program.Metadata.OptimizationLevel, Full)
	}
}

func TestDebugInfoIncludesUDFArgumentsCapturesAndLoopVariables(t *testing.T) {
	program, err := mustNewCompiler(t, WithDebugInfo()).Compile(t.Context(), source.New("bindings.fql", `
LET base = 10
FUNC add(value) => base + value
RETURN (
  FOR item IN 1..2
    RETURN add(item)
)`))
	if err != nil {
		t.Fatal(err)
	}

	var udfBindings, loopBindings map[string]bool
	for _, point := range program.Metadata.DebugPoints {
		names := make(map[string]bool, len(point.Bindings))

		for _, binding := range point.Bindings {
			names[binding.Name] = true
		}

		if point.FunctionID != bytecode.NoFunction {
			udfBindings = names
		}

		position := program.Source.PositionAt(point.Span)
		if position.Line == 6 {
			loopBindings = names
		}
	}

	if !udfBindings["base"] || !udfBindings["value"] {
		t.Fatalf("UDF point missing argument/capture bindings: %#v", udfBindings)
	}

	if !loopBindings["item"] || !loopBindings["base"] {
		t.Fatalf("loop point missing visible bindings: %#v", loopBindings)
	}
}

func TestDebugInfoHidesForwardingOnlyCaptures(t *testing.T) {
	program, err := mustNewCompiler(t, WithDebugInfo()).Compile(t.Context(), source.New("hidden_capture.fql", `
LET base = 10
FUNC target(value) => base + value
FUNC forward(value) => target(value)
RETURN forward(1)
`))
	if err != nil {
		t.Fatal(err)
	}

	forwardID := bytecode.NoFunction
	for id, fn := range program.Functions.UserDefined {
		if fn.Name == "forward" {
			forwardID = bytecode.FunctionID(id)
			break
		}
	}

	if forwardID < 0 {
		t.Fatal("expected forward UDF metadata")
	}

	found := false
	for _, point := range program.Metadata.DebugPoints {
		if point.FunctionID != forwardID {
			continue
		}

		found = true
		for _, binding := range point.Bindings {
			if binding.Name == "base" {
				t.Fatalf("forwarding-only capture leaked into debugger bindings: %#v", point.Bindings)
			}
		}
	}

	if !found {
		t.Fatal("expected forward UDF debug point")
	}
}

func TestDebugInfoPreservesLexicalShadowing(t *testing.T) {
	program, err := mustNewCompiler(t, WithDebugInfo()).Compile(t.Context(), source.New("shadow.fql", `LET x = 1
RETURN (
  FOR x IN [2]
    RETURN x
)`))
	if err != nil {
		t.Fatal(err)
	}

	for _, point := range program.Metadata.DebugPoints {
		position := program.Source.PositionAt(point.Span)

		if position.Line != 4 {
			continue
		}

		count := 0
		for _, binding := range point.Bindings {
			if binding.Name == "x" {
				count++
			}
		}

		if count != 1 {
			t.Fatalf("expected one visible shadowed binding, got %#v", point.Bindings)
		}

		return
	}

	t.Fatal("expected loop return debug point")
}

func TestDebugInfoClassifiesReturnAndFunctionEntryPoints(t *testing.T) {
	program, err := mustNewCompiler(t, WithDebugInfo()).Compile(t.Context(), source.New("kinds.fql", `LET seed = 1
FUNC add(a) {
  LET b = a + 1
  RETURN b
}
RETURN add(seed)`))
	if err != nil {
		t.Fatal(err)
	}

	type pointKey struct {
		line       int
		functionID bytecode.FunctionID
	}

	kinds := make(map[pointKey]bytecode.DebugPointKind)
	for _, point := range program.Metadata.DebugPoints {
		position := program.Source.PositionAt(point.Span)
		kinds[pointKey{line: position.Line, functionID: point.FunctionID}] = point.Kind
	}

	if got := kinds[pointKey{line: 1, functionID: bytecode.NoFunction}]; got != bytecode.DebugPointStatement {
		t.Fatalf("unexpected top-level statement kind: %d", got)
	}
	if got := kinds[pointKey{line: 6, functionID: bytecode.NoFunction}]; got != bytecode.DebugPointReturn {
		t.Fatalf("unexpected top-level return kind: %d", got)
	}
	if got := kinds[pointKey{line: 3, functionID: 0}]; got != bytecode.DebugPointFunctionEntry {
		t.Fatalf("unexpected function entry kind: %d", got)
	}
	if got := kinds[pointKey{line: 4, functionID: 0}]; got != bytecode.DebugPointReturn {
		t.Fatalf("unexpected function return kind: %d", got)
	}
}

func TestDebugInfoFunctionEntryTakesPrecedenceForSinglePointUDF(t *testing.T) {
	program, err := mustNewCompiler(t, WithDebugInfo()).Compile(t.Context(), source.New("entry.fql", "FUNC one() => 1\nRETURN one()"))
	if err != nil {
		t.Fatal(err)
	}

	for _, point := range program.Metadata.DebugPoints {
		if point.FunctionID == 0 {
			if point.Kind != bytecode.DebugPointFunctionEntry {
				t.Fatalf("unexpected single-point UDF kind: %#v", point)
			}

			return
		}
	}

	t.Fatal("expected UDF debug point")
}

func assertSourcePointsMatchDebugPoints(t *testing.T, program *bytecode.Program) {
	t.Helper()

	ids := make(map[bytecode.DebugPointID]struct{}, len(program.Metadata.DebugPoints))

	for pointIndex, point := range program.Metadata.DebugPoints {
		if point.ID != bytecode.DebugPointID(pointIndex) {
			t.Fatalf("debug point %d has non-monotonic id %d", pointIndex, point.ID)
		}
		if _, exists := ids[point.ID]; exists {
			t.Fatalf("duplicate debug point id %d", point.ID)
		}
		ids[point.ID] = struct{}{}

		if point.PC < 0 || point.PC >= len(program.Bytecode) {
			t.Fatalf("debug point %d pc %d out of range", point.ID, point.PC)
		}

		inst := program.Bytecode[point.PC]
		if inst.Opcode != bytecode.OpSourcePoint || bytecode.DebugPointID(inst.Operands[0]) != point.ID {
			t.Fatalf("debug point %d does not match source point at pc %d: %#v", point.ID, point.PC, inst)
		}
	}
}

func TestDebugCollectScope(t *testing.T) {
	const q = `RETURN FOR row IN [1] {
 LET x = row
 COLLECT g = x
 RETURN g
}`
	program, err := mustNewCompiler(t, WithDebugInfo()).Compile(t.Context(), source.NewAnonymous(q))
	if err != nil {
		t.Fatal(err)
	}
	stops := map[int][]string{}
	for _, point := range program.Metadata.DebugPoints {
		line := program.Source.PositionAt(point.Span).Line
		for _, binding := range point.Bindings {
			stops[line] = append(stops[line], binding.Name)
		}
	}
	if !slices.Contains(stops[3], "row") || !slices.Contains(stops[3], "x") || slices.Contains(stops[3], "g") || !slices.Equal(stops[4], []string{"g"}) {
		t.Fatalf("bindings by source line = %v", stops)
	}
}

func TestDebugCollectScopePreservesSortedSnapshot(t *testing.T) {
	const query = `VAR x = 0
RETURN FOR row IN [1] {
 SORT row
 x = 5
 COLLECT g = row
 RETURN [g, x]
}`
	program, err := mustNewCompiler(t, WithDebugInfo()).Compile(t.Context(), source.NewAnonymous(query))
	if err != nil {
		t.Fatal(err)
	}

	bindings := map[int]map[string]bytecode.DebugBinding{}
	for _, point := range program.Metadata.DebugPoints {
		line := program.Source.PositionAt(point.Span).Line
		bindings[line] = make(map[string]bytecode.DebugBinding, len(point.Bindings))
		for _, binding := range point.Bindings {
			bindings[line][binding.Name] = binding
		}
	}

	before, beforeOK := bindings[5]["x"]
	after, afterOK := bindings[6]["x"]
	if !beforeOK || !afterOK || before.Register != after.Register || !after.Mutable {
		t.Fatalf("bindings before and after COLLECT = %v, %v", bindings[5], bindings[6])
	}
	if _, hasRow := bindings[6]["row"]; hasRow {
		t.Fatalf("expired row is still visible after COLLECT: %v", bindings[6])
	}
}
