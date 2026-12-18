package compile

import (
	"fmt"
	"math"

	"github.com/MontFerret/ferret/v2/pkg/bytecode"
	"github.com/MontFerret/ferret/v2/pkg/diagnostics"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/test/spec/assert"
	"github.com/MontFerret/ferret/v2/test/spec/compile/inspect"
)

// EqualBytecode asserts that the bytecode of the actual program matches the expected program's bytecode.
// It compares each instruction's opcode and operands, returning an error message if any mismatch is found.
func EqualBytecode(a, e any) error {
	actual := inspect.CastToProgram(a)
	expected := inspect.CastToProgram(e)

	if len(actual.Bytecode) != len(expected.Bytecode) {
		return fmt.Errorf("expected %d instruction(s), got %d", len(expected.Bytecode), len(actual.Bytecode))
	}
	for i, want := range expected.Bytecode {
		if got := actual.Bytecode[i]; got != want {
			return fmt.Errorf("instruction %d: expected %v, got %v", i, want, got)
		}
	}

	return nil
}

// ContainsOpcode asserts that the actual program's bytecode contains (or does not contain) specific opcodes, or that certain opcodes appear a specific number of times, based on the provided expectation type (OpcodeExistence or OpcodeCount).
func ContainsOpcode(a any, e any) error {
	actual := inspect.CastToProgram(a)

	switch expectation := e.(type) {
	case OpcodeExistence:
		return checkOpcodeExistence(actual, expectation)
	case OpcodeCount:
		return checkOpcodeCount(actual, expectation)
	default:
		return fmt.Errorf("unsupported opcode expectation type: %T", e)
	}
}

// EqualRegisters asserts that the maximum register index used by the
// program bytecode is == expected.
func EqualRegisters(a any, e any) error {
	// Keep the expected width when checking a 64-bit FQL index on a 32-bit host.
	switch n := e.(type) {
	case runtime.Int:
		e = int64(n)
	case int, int32, int64, uint, uint32, uint64:
	default:
		return fmt.Errorf("expected a max register index, got %T", e)
	}

	program := inspect.CastToProgram(a)
	highest := 0
	for pc, inst := range program.Bytecode {
		index, err := maxInstructionRegister(inst)
		if err != nil {
			return fmt.Errorf("instruction %d: %w", pc, err)
		}
		highest = max(highest, index)
	}
	if assert.Equal(highest, e) != nil {
		return fmt.Errorf("expected max register == %v, got %d", e, highest)
	}

	return nil
}

func IsCompilationError(actual, expected any) error {
	var e error

	switch ex := expected.(type) {
	case *assert.ExpectedError, assert.ExpectedError:
		err, ok := actual.(*diagnostics.Diagnostic)

		if !ok {
			err2, ok := actual.(*diagnostics.DiagnosticSet)

			if !ok {
				return fmt.Errorf("expected diagnostic set but got %T", actual)
			}

			err = err2.First()
		}

		e = assert.DiagnosticError(err, ex)
	case *assert.ExpectedMultiError, assert.ExpectedMultiError:
		err, ok := actual.(*diagnostics.DiagnosticSet)

		if !ok {
			return fmt.Errorf("expected diagnostic set but got %T", actual)
		}

		e = assert.DiagnosticErrors(err, ex)
	default:
		e = fmt.Errorf("expected a compilation error")
	}

	return e
}

func CallArgsLoadedFromConsts(actual, expected any) error {
	program := inspect.CastToProgram(actual)
	exp, ok := expected.(CallArgsLoadedExpectation)

	if !ok {
		return fmt.Errorf("expected CallArgsLoadedExpectation, got %T", expected)
	}

	code := program.Bytecode
	call := code[exp.Index]

	if !call.Operands[1].IsRegister() || !call.Operands[2].IsRegister() {
		return fmt.Errorf("expected register range operands in call, got %v", call.Operands)
	}

	start := call.Operands[1].Register()
	end := call.Operands[2].Register()

	if got := end - start + 1; got != exp.ArgsCount {
		return fmt.Errorf("expected %d call args, got %d (range R%d..R%d)", exp.ArgsCount, got, start, end)
	}

	for reg := start; reg <= end; reg++ {
		op, ok := inspect.LastRegisterDefOpcodeBefore(code, exp.Index, reg)
		if !ok {
			return fmt.Errorf("expected to find definition for argument register R%d", reg)
		}

		if op != bytecode.OpLoadConst {
			return fmt.Errorf("expected argument register R%d to be loaded via LOADC, got %s", reg, op)
		}
	}

	return nil
}

func checkOpcodeCount(actual *bytecode.Program, expected OpcodeCount) error {
	current := make(map[bytecode.Opcode]int)

	for _, inst := range actual.Bytecode {
		current[inst.Opcode]++
	}

	for opcode, count := range expected.Count {
		if current[opcode] != count {
			return fmt.Errorf("expected %d occurrences of opcode %s, got %d", count, opcode.String(), current[opcode])
		}
	}

	return nil
}

func checkOpcodeExistence(actual *bytecode.Program, expected OpcodeExistence) error {
	exists := func(op bytecode.Opcode) bool {
		for _, inst := range actual.Bytecode {
			if inst.Opcode == op {
				return true
			}
		}

		return false
	}

	for _, opcode := range expected.Exists {
		if !exists(opcode) {
			return fmt.Errorf("expected opcode %s to be present", opcode.String())
		}
	}

	for _, opcode := range expected.NotExists {
		if exists(opcode) {
			return fmt.Errorf("unexpected opcode %s in bytecode", opcode.String())
		}
	}

	return nil
}

// maxInstructionRegister considers only the register-bearing operand positions.
// Constants have negative encodings. Branch targets, counts and flags can have
// the same encoding as a register and must be excluded by opcode.
func maxInstructionRegister(inst bytecode.Instruction) (int, error) {
	dst, first, second := int(inst.Operands[0]), int(inst.Operands[1]), int(inst.Operands[2])
	switch inst.Opcode {
	case bytecode.OpJump, bytecode.OpSourcePoint, bytecode.OpFail, bytecode.OpFailTimeout, bytecode.OpRethrow:
		return 0, nil
	case bytecode.OpReturn, bytecode.OpLoadNone, bytecode.OpLoadZero, bytecode.OpLoadConst,
		bytecode.OpLoadBool, bytecode.OpLoadParam, bytecode.OpLoadArray, bytecode.OpLoadObject,
		bytecode.OpIncr, bytecode.OpDecr, bytecode.OpClose, bytecode.OpRethrowClose, bytecode.OpSleep, bytecode.OpRand, bytecode.OpElapsed,
		bytecode.OpDataSet, bytecode.OpDataSetCollector, bytecode.OpDataSetSorter, bytecode.OpDataSetMultiSorter,
		bytecode.OpDeleteKeyConst, bytecode.OpDeletePropertyConst, bytecode.OpAssertDestructure, bytecode.OpCounterInc:
		return dst, nil
	case bytecode.OpJumpIfFalse, bytecode.OpJumpIfTrue, bytecode.OpJumpIfNone, bytecode.OpIterNext,
		bytecode.OpJumpIfNeConst, bytecode.OpJumpIfEqConst, bytecode.OpJumpIfMissingPropertyConst:
		return first, nil
	case bytecode.OpJumpIfNe, bytecode.OpJumpIfEq, bytecode.OpJumpIfMissingProperty,
		bytecode.OpIterNextTimeout, bytecode.OpIterSkip, bytecode.OpIterLimit:
		return max(first, second), nil
	case bytecode.OpObjectSetConst, bytecode.OpSetIndexConst, bytecode.OpSetKeyConst, bytecode.OpSetPropertyConst:
		return max(dst, second), nil
	case bytecode.OpMove, bytecode.OpMoveTracked, bytecode.OpDistinct, bytecode.OpLength, bytecode.OpType,
		bytecode.OpNegate, bytecode.OpFlipPositive, bytecode.OpFlipNegative, bytecode.OpCastBool, bytecode.OpNot,
		bytecode.OpMakeCell, bytecode.OpStoreCell, bytecode.OpLoadCell, bytecode.OpExists, bytecode.OpFlatten,
		bytecode.OpPush, bytecode.OpArrayPush, bytecode.OpArraySpread, bytecode.OpObjectSpread,
		bytecode.OpIter, bytecode.OpIterValue, bytecode.OpIterKey, bytecode.OpStreamGroupArmDone,
		bytecode.OpDeleteKey, bytecode.OpDeleteProperty, bytecode.OpLoadAggregateKey, bytecode.OpAggregateUpdate,
		bytecode.OpAggregateReduce, bytecode.OpAddConst, bytecode.OpLoadIndexConst, bytecode.OpLoadIndexOptionalConst,
		bytecode.OpLoadKeyConst, bytecode.OpLoadKeyOptionalConst, bytecode.OpLoadPropertyConst,
		bytecode.OpLoadPropertyOptionalConst, bytecode.OpMatchLoadPropertyConst:
		return max(dst, first), nil
	case bytecode.OpConcat:
		if first < 0 || second < 0 || (second > 0 && first > math.MaxInt-(second-1)) {
			return 0, fmt.Errorf("invalid CONCAT register range starting at %d with count %d", first, second)
		}
		if second == 0 {
			return dst, nil
		}
		return max(dst, first+(second-1)), nil
	case bytecode.OpLoadRange, bytecode.OpLoadIndex, bytecode.OpLoadIndexOptional, bytecode.OpLoadKey,
		bytecode.OpLoadKeyOptional, bytecode.OpLoadProperty, bytecode.OpLoadPropertyOptional,
		bytecode.OpPushKV, bytecode.OpObjectSet, bytecode.OpDispatch, bytecode.OpStream, bytecode.OpStreamIter,
		bytecode.OpStreamGroup, bytecode.OpAdd, bytecode.OpSub, bytecode.OpMul, bytecode.OpDiv, bytecode.OpMod,
		bytecode.OpCmp, bytecode.OpEq, bytecode.OpNe, bytecode.OpGt, bytecode.OpLt, bytecode.OpGte, bytecode.OpLte,
		bytecode.OpIn, bytecode.OpLike, bytecode.OpRegexp, bytecode.OpAllEq, bytecode.OpAllNe, bytecode.OpAllGt,
		bytecode.OpAllGte, bytecode.OpAllLt, bytecode.OpAllLte, bytecode.OpAllIn, bytecode.OpAnyEq,
		bytecode.OpAnyNe, bytecode.OpAnyGt, bytecode.OpAnyGte, bytecode.OpAnyLt, bytecode.OpAnyLte,
		bytecode.OpAnyIn, bytecode.OpNoneEq, bytecode.OpNoneNe, bytecode.OpNoneGt, bytecode.OpNoneGte,
		bytecode.OpNoneLt, bytecode.OpNoneLte, bytecode.OpNoneIn, bytecode.OpAggregateGroupUpdate,
		bytecode.OpSetIndex, bytecode.OpSetKey, bytecode.OpSetProperty, bytecode.OpQuery,
		bytecode.OpQueryExists, bytecode.OpQueryCount, bytecode.OpQueryOne,
		bytecode.OpHCall, bytecode.OpProtectedHCall, bytecode.OpCall, bytecode.OpProtectedCall, bytecode.OpTailCall:
		// Call operands bound an inclusive register range.
		return max(dst, first, second), nil
	default:
		return 0, fmt.Errorf("unsupported opcode %d in register expectation", inst.Opcode)
	}
}
