package compiler_test

import (
	"fmt"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/bytecode"
	"github.com/MontFerret/ferret/v2/pkg/compiler"
	"github.com/MontFerret/ferret/v2/test/spec"
	. "github.com/MontFerret/ferret/v2/test/spec/compile"
)

func findOpcodePC(program *bytecode.Program, opcode bytecode.Opcode) (int, error) {
	for pc, inst := range program.Bytecode {
		if inst.Opcode == opcode {
			return pc, nil
		}
	}

	return -1, fmt.Errorf("opcode %s not found", opcode)
}

func expectOpcodeAbsent(program *bytecode.Program, opcode bytecode.Opcode) error {
	if pc, err := findOpcodePC(program, opcode); err == nil {
		return fmt.Errorf("unexpected opcode %s at pc %d", opcode, pc)
	}

	return nil
}

func TestCompiler_OptionalQueryCatchEndsBeforeFollowingInstruction(t *testing.T) {
	RunSpecsLevels(t, []spec.Spec{
		ProgramCheck("LET q = (QUERY ONE `.items` IN @empty USING css)?\nRETURN q.foo", func(program *bytecode.Program) error {
			if got, want := len(program.CatchTable), 1; got != want {
				return fmt.Errorf("unexpected catch table size: got %d, want %d", got, want)
			}

			catch := program.CatchTable[0]
			propPC, err := findOpcodePC(program, bytecode.OpLoadPropertyConst)
			if err != nil {
				return err
			}

			if got, want := catch[1], propPC-3; got != want {
				return fmt.Errorf("unexpected catch end: got %d, want %d", got, want)
			}

			if got, want := catch[2], propPC-1; got != want {
				return fmt.Errorf("unexpected catch jump: got %d, want %d", got, want)
			}

			return nil
		}, "optional query catch ends before following instruction"),
	}, compiler.None, compiler.Full)
}

func TestCompiler_ExplicitQuerySuppressCatchEndsBeforeFollowingInstruction(t *testing.T) {
	RunSpecsLevels(t, []spec.Spec{
		ProgramCheck("LET q = QUERY ONE `.items` IN @empty USING css ON ERROR RETURN NONE\nRETURN q.foo", func(program *bytecode.Program) error {
			if got, want := len(program.CatchTable), 1; got != want {
				return fmt.Errorf("unexpected catch table size: got %d, want %d", got, want)
			}

			catch := program.CatchTable[0]
			propPC, err := findOpcodePC(program, bytecode.OpLoadPropertyConst)
			if err != nil {
				return err
			}

			if got, want := catch[1], propPC-3; got != want {
				return fmt.Errorf("unexpected catch end: got %d, want %d", got, want)
			}

			if got, want := catch[2], propPC-1; got != want {
				return fmt.Errorf("unexpected catch jump: got %d, want %d", got, want)
			}

			return nil
		}, "explicit query suppress catch ends before following instruction"),
	}, compiler.None, compiler.Full)
}

func TestCompiler_RetryWithoutFallbackLeavesFinalAttemptUnprotected(t *testing.T) {
	RunSpecsLevels(t, []spec.Spec{
		ProgramCheck("RETURN FAIL() ON ERROR RETRY 2", func(program *bytecode.Program) error {
			if got, want := len(program.CatchTable), 1; got != want {
				return fmt.Errorf("unexpected catch table size: got %d, want %d", got, want)
			}

			callCount := 0
			for _, inst := range program.Bytecode {
				if inst.Opcode == bytecode.OpHCall {
					callCount++
				}
			}

			if got, want := callCount, 2; got != want {
				return fmt.Errorf("unexpected host call count: got %d, want %d", got, want)
			}

			return nil
		}, "retry without fallback should leave one final uncaught attempt"),
	}, compiler.None, compiler.Full)
}

func TestCompiler_OptionalForCatchUsesInclusiveEndAndCleanupJump(t *testing.T) {
	RunSpecsLevels(t, []spec.Spec{
		ProgramCheck("LET xs = (FOR i IN ERROR() RETURN i)?\nRETURN xs.foo", func(program *bytecode.Program) error {
			if got, want := len(program.CatchTable), 2; got != want {
				return fmt.Errorf("unexpected catch table size: got %d, want %d", got, want)
			}

			body, source := program.CatchTable[0], program.CatchTable[1]
			callPC, err := findOpcodePC(program, bytecode.OpHCall)
			if err != nil {
				return err
			}
			propPC, err := findOpcodePC(program, bytecode.OpLoadPropertyConst)
			if err != nil {
				return err
			}
			closePC, err := findOpcodePC(program, bytecode.OpClose)
			if err != nil {
				return err
			}

			if callPC < source[0] || callPC > source[1] || source[1]+1 != body[0] {
				return fmt.Errorf("source call %d and body must have separate catches: %v", callPC, program.CatchTable)
			}
			if body[1] != closePC || body[2] != closePC {
				return fmt.Errorf("body catch %v must end and resume at cleanup %d", body, closePC)
			}
			if source[2] <= closePC || source[2] >= propPC || program.Bytecode[source[2]].Opcode != bytecode.OpLoadNone {
				return fmt.Errorf("source failure must skip cleanup and clear the result: %v", source)
			}

			return nil
		}, "optional FOR skips cleanup on source failure and closes after a body failure"),
	}, spec.AllOptimizationLevels()...)
}

func TestCompiler_GroupedForRetryRoutesThroughCleanup(t *testing.T) {
	RunSpecsLevels(t, []spec.Spec{
		ProgramCheck("LET xs = (FOR i IN [1, 2] LET y = ERROR() RETURN y + i) ON ERROR RETRY 2 OR RETURN []\nRETURN LENGTH(xs)", func(program *bytecode.Program) error {
			if got, want := len(program.CatchTable), 1; got != want {
				return fmt.Errorf("unexpected catch table size: got %d, want %d", got, want)
			}

			catch := program.CatchTable[0]
			closePC, err := findOpcodePC(program, bytecode.OpClose)
			if err != nil {
				return err
			}

			lengthPC, err := findOpcodePC(program, bytecode.OpLength)
			if err != nil {
				return err
			}

			if got := catch[2]; got <= closePC || got >= lengthPC {
				return fmt.Errorf("unexpected grouped for retry handler pc: got %d, want (%d, %d)", got, closePC, lengthPC)
			}

			return nil
		}, "grouped for retry should route failures through loop cleanup"),
	}, compiler.None, compiler.Full)
}

func TestCompiler_GroupedForRecoveryRoutesThroughCleanup(t *testing.T) {
	RunSpecsLevels(t, []spec.Spec{
		ProgramCheck("LET xs = (FOR i IN [1, 2] LET y = ERROR() RETURN y + i) ON ERROR RETURN []\nRETURN LENGTH(xs)", func(program *bytecode.Program) error {
			if got, want := len(program.CatchTable), 1; got != want {
				return fmt.Errorf("unexpected catch table size: got %d, want %d", got, want)
			}

			catch := program.CatchTable[0]
			closePC, err := findOpcodePC(program, bytecode.OpClose)
			if err != nil {
				return err
			}

			lengthPC, err := findOpcodePC(program, bytecode.OpLength)
			if err != nil {
				return err
			}

			if got := catch[2]; got <= closePC || got >= lengthPC {
				return fmt.Errorf("unexpected grouped for recovery handler pc: got %d, want (%d, %d)", got, closePC, lengthPC)
			}

			jumpPC := catch[2] + 1
			if jumpPC >= len(program.Bytecode) {
				return fmt.Errorf("grouped for recovery jump pc %d out of range", jumpPC)
			}

			if got, want := program.Bytecode[jumpPC].Opcode, bytecode.OpJump; got != want {
				return fmt.Errorf("unexpected grouped for recovery opcode at pc %d: got %s, want %s", jumpPC, got, want)
			}

			if got, want := int(program.Bytecode[jumpPC].Operands[0]), closePC; got != want {
				return fmt.Errorf("unexpected grouped for recovery cleanup jump: got %d, want %d", got, want)
			}

			return nil
		}, "grouped for recovery should route failures through loop cleanup"),
	}, compiler.None, compiler.Full)
}

func TestCompiler_WaitForEventSuppressCatchUsesCleanupJump(t *testing.T) {
	RunSpecsLevels(t, []spec.Spec{
		ProgramCheck("LET ok = WAITFOR EVENT \"test\" IN @obs ON ERROR RETURN NONE\nRETURN ok.foo", func(program *bytecode.Program) error {
			if got, want := len(program.CatchTable), 1; got != want {
				return fmt.Errorf("unexpected catch table size: got %d, want %d", got, want)
			}

			catch := program.CatchTable[0]
			propPC, err := findOpcodePC(program, bytecode.OpLoadPropertyConst)
			if err != nil {
				return err
			}
			closePC, err := findOpcodePC(program, bytecode.OpClose)
			if err != nil {
				return err
			}

			cleanupDonePC := closePC + 1
			if cleanupDonePC >= len(program.Bytecode) {
				return fmt.Errorf("waitfor event cleanup completion pc %d out of range", cleanupDonePC)
			}
			if got, want := program.Bytecode[cleanupDonePC].Opcode, bytecode.OpLoadBool; got != want {
				return fmt.Errorf("unexpected waitfor event cleanup completion opcode at pc %d: got %s, want %s", cleanupDonePC, got, want)
			}

			if got, want := catch[1], cleanupDonePC; got != want {
				return fmt.Errorf("unexpected catch end: got %d, want %d", got, want)
			}

			if got := catch[2]; got <= cleanupDonePC || got >= propPC {
				return fmt.Errorf("unexpected waitfor event recovery jump: got %d, want (%d, %d)", got, cleanupDonePC, propPC)
			}

			return nil
		}, "waitfor event suppress catch uses cleanup jump"),
	}, compiler.None, compiler.Full)
}

func TestCompiler_WaitForEventRetryUsesCleanupJump(t *testing.T) {
	RunSpecsLevels(t, []spec.Spec{
		ProgramCheck("LET ok = WAITFOR EVENT \"test\" IN @obs ON ERROR RETRY 2 OR RETURN NONE\nRETURN ok.foo", func(program *bytecode.Program) error {
			if got, want := len(program.CatchTable), 1; got != want {
				return fmt.Errorf("unexpected catch table size: got %d, want %d", got, want)
			}

			catch := program.CatchTable[0]
			propPC, err := findOpcodePC(program, bytecode.OpLoadPropertyConst)
			if err != nil {
				return err
			}
			closePC, err := findOpcodePC(program, bytecode.OpClose)
			if err != nil {
				return err
			}

			cleanupDonePC := closePC + 1
			if cleanupDonePC >= len(program.Bytecode) {
				return fmt.Errorf("waitfor event cleanup completion pc %d out of range", cleanupDonePC)
			}
			if got, want := program.Bytecode[cleanupDonePC].Opcode, bytecode.OpLoadBool; got != want {
				return fmt.Errorf("unexpected waitfor event cleanup completion opcode at pc %d: got %s, want %s", cleanupDonePC, got, want)
			}

			if got, want := catch[1], cleanupDonePC; got != want {
				return fmt.Errorf("unexpected catch end: got %d, want %d", got, want)
			}

			if got := catch[2]; got <= cleanupDonePC || got >= propPC {
				return fmt.Errorf("unexpected waitfor event retry jump: got %d, want (%d, %d)", got, cleanupDonePC, propPC)
			}

			return nil
		}, "waitfor event retry should route failures through stream cleanup"),
	}, compiler.None, compiler.Full)
}

func TestCompiler_GroupedWaitForEventRecoveryUsesTimeoutAwarePath(t *testing.T) {
	RunSpecsLevels(t, []spec.Spec{
		ProgramCheck("RETURN (WAITFOR EVENT \"test\" IN @obs TIMEOUT 1ms) ON TIMEOUT RETURN \"timeout\" ON ERROR RETURN \"error\"", func(program *bytecode.Program) error {
			if _, err := findOpcodePC(program, bytecode.OpIterNextTimeout); err != nil {
				return err
			}

			return expectOpcodeAbsent(program, bytecode.OpIterNext)
		}, "grouped waitfor event recovery should use timeout-aware bytecode"),
		ProgramCheck("RETURN (WAITFOR EVENT \"test\" IN @obs TIMEOUT 1ms) ON TIMEOUT RETURN \"timeout\" ON ERROR RETRY 2 OR RETURN \"error\"", func(program *bytecode.Program) error {
			if _, err := findOpcodePC(program, bytecode.OpIterNextTimeout); err != nil {
				return err
			}

			return expectOpcodeAbsent(program, bytecode.OpIterNext)
		}, "grouped waitfor event retry should use timeout-aware bytecode"),
	}, compiler.None, compiler.Full)
}

func TestCompiler_RecoveryReturnWideningKeepsGenericMemberAccess(t *testing.T) {
	RunSpecsLevels(t, []spec.Spec{
		ProgramCheck("LET x = QUERY ONE `.items` IN @doc USING css ON ERROR RETURN { \"0\": \"fallback\" }\nRETURN x[0]", func(program *bytecode.Program) error {
			lastLoadPC := -1
			lastLoadOpcode := bytecode.Opcode(0)

			for pc, inst := range program.Bytecode {
				switch inst.Opcode {
				case bytecode.OpLoadPropertyConst, bytecode.OpLoadKeyConst, bytecode.OpLoadIndexConst:
					lastLoadPC = pc
					lastLoadOpcode = inst.Opcode
				}
			}

			if lastLoadPC < 0 {
				return fmt.Errorf("no member load opcode found")
			}

			if got, want := lastLoadOpcode, bytecode.OpLoadPropertyConst; got != want {
				return fmt.Errorf("unexpected final member load opcode at pc %d: got %s, want %s", lastLoadPC, got, want)
			}

			return nil
		}, "recovery return should widen result type for later member access"),
	}, compiler.None, compiler.Full)
}

// Clauses that insert setup at a loop start after its body is lowered.
var loopStartInsertionQueries = []struct {
	name  string
	query string
}{
	{"nested SORT", `RETURN (FOR x IN [1, 2] FOR y IN [3, 4] LET e = %s SORT y DESC RETURN [x, y, e])`},
	{"nested COLLECT INTO", `RETURN (FOR x IN [1, 2] FOR y IN [3, 4] LET e = %s COLLECT k = y INTO g = e RETURN [x, k, g])`},
	{"nested COLLECT AGGREGATE", `RETURN (FOR x IN [1, 2] FOR y IN [3, 4] LET e = %s COLLECT AGGREGATE m = MAX(e) RETURN [x, m])`},
	{"nested grouped COLLECT AGGREGATE", `RETURN (FOR x IN [1, 2] FOR y IN [3, 4] LET e = %s COLLECT k = y AGGREGATE m = MAX(e) RETURN [x, k, m])`},
	{"single loop COLLECT AGGREGATE INTO", `RETURN (FOR x IN [1, 2] LET e = %s COLLECT AGGREGATE m = MAX(x) INTO g = e RETURN [m, g])`},
	{"single loop grouped COLLECT AGGREGATE INTO", `RETURN (FOR x IN [1, 2] LET e = %s COLLECT k = x AGGREGATE m = MAX(e) INTO g = e RETURN [k, m, g])`},
}

func TestCompiler_CatchRegionsFollowLoopStartInsertions(t *testing.T) {
	var cases []spec.Spec

	for _, shape := range loopStartInsertionQueries {
		cases = append(cases,
			ProgramCheck(fmt.Sprintf(shape.query, `(FAIL())?`), func(program *bytecode.Program) error {
				catch, callPC, err := catchCoveringHostCall(program)
				if err != nil {
					return err
				}

				if got := catch[2]; got <= catch[1] {
					return fmt.Errorf("suppression handler pc %d is inside catch [%d, %d] covering call at pc %d", got, catch[0], catch[1], callPC)
				}

				return nil
			}, shape.name+": suppression covers the host call"),
			ProgramCheck(fmt.Sprintf(shape.query, `(WAITFOR EVENT "test" IN @obs TRIGGER FAIL())`), func(program *bytecode.Program) error {
				catch, _, err := catchCoveringHostCall(program)
				if err != nil {
					return err
				}

				return expectRethrowBeforeJump(program, catch[2])
			}, shape.name+": WAITFOR trigger cleanup handler rethrows"),
		)
	}

	RunSpecsLevels(t, cases, spec.AllOptimizationLevels()...)
}

func TestCompiler_LoopStartInsertionKeepsInnerLoopBackEdges(t *testing.T) {
	RunSpecsLevels(t, []spec.Spec{
		ProgramCheck(`RETURN (FOR x IN [1, 2] FOR y IN [3, 4] LET zs = (FOR z IN [y, x] RETURN z) SORT y DESC RETURN zs)`, func(program *bytecode.Program) error {
			backEdges := 0

			for pc, inst := range program.Bytecode {
				if inst.Opcode != bytecode.OpJump {
					continue
				}

				target := int(inst.Operands[0])
				if target > pc {
					continue
				}

				backEdges++

				if got := program.Bytecode[target].Opcode; got != bytecode.OpIterNext {
					return fmt.Errorf("back edge at pc %d targets %s at pc %d, want %s", pc, got, target, bytecode.OpIterNext)
				}
			}

			if backEdges == 0 {
				return fmt.Errorf("no loop back edges found")
			}

			return nil
		}, "loop back edges target their iteration condition"),
	}, spec.AllOptimizationLevels()...)
}

func catchCoveringHostCall(program *bytecode.Program) (bytecode.Catch, int, error) {
	callPC, err := findOpcodePC(program, bytecode.OpHCall)
	if err != nil {
		return bytecode.Catch{}, -1, err
	}

	for _, catch := range program.CatchTable {
		if callPC >= catch[0] && callPC <= catch[1] {
			return catch, callPC, nil
		}
	}

	return bytecode.Catch{}, callPC, fmt.Errorf("host call at pc %d is outside catch table %v", callPC, program.CatchTable)
}

// expectRethrowBeforeJump follows straight-line handler code from pc and
// requires it to reach RETHROW before any unconditional jump away.
func expectRethrowBeforeJump(program *bytecode.Program, pc int) error {
	for ; pc < len(program.Bytecode); pc++ {
		switch program.Bytecode[pc].Opcode {
		case bytecode.OpRethrow:
			return nil
		case bytecode.OpJump, bytecode.OpReturn:
			return fmt.Errorf("handler leaves through %s at pc %d before RETHROW", program.Bytecode[pc].Opcode, pc)
		}
	}

	return fmt.Errorf("handler reaches the end of the program before RETHROW")
}
