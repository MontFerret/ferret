package internal

import (
	"encoding/binary"
	"hash/fnv"

	"github.com/MontFerret/ferret/v2/pkg/source"

	"github.com/MontFerret/ferret/v2/pkg/bytecode"
	"github.com/MontFerret/ferret/v2/pkg/compiler/internal/core"
	"github.com/MontFerret/ferret/v2/pkg/compiler/internal/optimization"
	"github.com/MontFerret/ferret/v2/pkg/parser/diagnostics"
)

type (
	// ProgramContext holds state that lives for the entire compilation of one
	// source file. It is shared across the main body and all UDF compilations.
	//
	// Source state is shared across all bodies. Lowering output is shared across
	// executable bodies and isolated while checking omitted functions.
	ProgramContext struct {
		Semantics       *SemanticRecorder
		UDFs            *core.UDFTable
		ForwardBindings *ForwardBindingIndex
		UseAliases      map[string]string
		Errors          *diagnostics.ErrorHandler
		*loweringOutput
		Source            source.Source
		OptimizationLevel optimization.Level
		DebugInfo         bool
	}

	loweringOutput struct {
		aggregatePlanByHash map[uint64][]int
		Emitter             *core.Emitter
		Constants           *core.ConstantPool
		CatchTable          *core.CatchStack
		HostParams          *core.HostParamTable
		HostFunctions       *core.HostFunctionTable
		aggregatePlans      []*bytecode.AggregatePlan
		DebugPoints         []bytecode.DebugPoint
	}

	// FunctionContext holds state that is local to a single function body
	// compilation. A fresh FunctionContext is created for the top-level body
	// and for every UDF body.
	//
	// Function-local state is NEVER inherited from an enclosing function: a
	// nested UDF starts with an empty RegisterAllocator, an empty SymbolTable
	// (locals and globals), a fresh TypeTracker, a fresh LoopTable, and its
	// own UDFScope pointing at the UDF's body scope for inner UDF name
	// lookup. Carrying any of these over from a parent function would produce
	// wrong bytecode.
	//
	// Anything that must be visible across function boundaries (host params,
	// host function refs, constants, catch table, UDF metadata, the emitter)
	// lives on ProgramContext instead.
	FunctionContext struct {
		Registers   *core.RegisterAllocator
		Symbols     *core.SymbolTable
		Types       *core.TypeTracker
		Loops       *core.LoopTable
		UDFScope    *core.UDFScope
		concatTypes concatTypeCache
		FunctionID  bytecode.FunctionID
	}

	// CompilationSession is the thin coordinator passed to all compilers.
	// It provides access to both program-wide and function-local state.
	// Function state is swapped while lowering UDFs or isolated expressions.
	// The Program pointer stays stable throughout a compilation.

	CompilationSession struct {
		Program  *ProgramContext
		Function *FunctionContext
	}
)

// NewFunctionContext creates a fresh function-local compilation state.
func NewFunctionContext(constants *core.ConstantPool) *FunctionContext {
	fc := &FunctionContext{
		Registers:  core.NewRegisterAllocator(),
		Types:      core.NewTypeTracker(),
		FunctionID: bytecode.NoFunction,
	}
	fc.Symbols = core.NewSymbolTable(fc.Registers, constants)
	fc.Loops = core.NewLoopTable(fc.Registers)

	return fc
}

// NewCompilationSession initializes a new CompilationSession with default values.
func NewCompilationSession(src source.Source, errors *diagnostics.ErrorHandler, level optimization.Level) *CompilationSession {
	return newCompilationSession(src, errors, level, nil)
}

// NewSemanticCompilationSession initializes a compilation session that records
// source semantics while lowering.
func NewSemanticCompilationSession(
	src source.Source,
	errors *diagnostics.ErrorHandler,
	level optimization.Level,
	recorder *SemanticRecorder,
) *CompilationSession {
	return newCompilationSession(src, errors, level, recorder)
}

func newCompilationSession(
	src source.Source,
	errors *diagnostics.ErrorHandler,
	level optimization.Level,
	recorder *SemanticRecorder,
) *CompilationSession {
	program := &ProgramContext{
		Source:            src,
		Errors:            errors,
		OptimizationLevel: level,
		Semantics:         recorder,
		loweringOutput:    newLoweringOutput(core.NewEmitter()),
		UseAliases:        make(map[string]string),
	}

	return &CompilationSession{
		Program:  program,
		Function: NewFunctionContext(program.Constants),
	}
}

func (c *FunctionContext) fork(output *loweringOutput) *FunctionContext {
	function := *c
	function.concatTypes = nil // The copied symbol table has its own revision history.
	registers := *function.Registers
	function.Registers = &registers
	function.Symbols = function.Symbols.Fork(&registers, output.Constants)
	function.Types = function.Types.Fork()
	function.Loops = function.Loops.Fork(&registers)

	return &function
}

func (c *CompilationSession) withLoweringState(output *loweringOutput, function *FunctionContext, lower func()) {
	previousOutput, previousFunction := c.Program.loweringOutput, c.Function
	c.Program.loweringOutput, c.Function = output, function
	defer func() {
		c.Program.loweringOutput, c.Function = previousOutput, previousFunction
	}()

	lower()
}

func newLoweringOutput(emitter *core.Emitter) *loweringOutput {
	return &loweringOutput{
		Emitter:             emitter,
		Constants:           core.NewConstantPool(),
		CatchTable:          core.NewCatchStack(),
		HostParams:          core.NewHostParamTable(),
		HostFunctions:       core.NewHostFunctionTable(),
		aggregatePlanByHash: make(map[uint64][]int),
	}
}

func (c *ProgramContext) AddAggregatePlan(plan *bytecode.AggregatePlan) int {
	if plan == nil {
		return -1
	}

	hash := c.aggregatePlanHash(plan)

	if existing, ok := c.aggregatePlanByHash[hash]; ok {
		for _, idx := range existing {
			if idx >= 0 && idx < len(c.aggregatePlans) && c.areAggregatePlansEqual(c.aggregatePlans[idx], plan) {
				return idx
			}
		}
	}

	idx := len(c.aggregatePlans)
	c.aggregatePlans = append(c.aggregatePlans, plan)
	c.aggregatePlanByHash[hash] = append(c.aggregatePlanByHash[hash], idx)

	return idx
}

func (c *ProgramContext) AggregatePlans() []bytecode.AggregatePlan {
	plans := make([]bytecode.AggregatePlan, len(c.aggregatePlans))

	for i, p := range c.aggregatePlans {
		if p != nil {
			plans[i] = *p
		}
	}

	return plans
}

func (c *ProgramContext) areAggregatePlansEqual(a, b *bytecode.AggregatePlan) bool {
	if len(a.Keys) == 0 || len(b.Keys) == 0 {
		return a == b
	}

	if len(a.Keys) != len(b.Keys) || a.TrackGroupValues != b.TrackGroupValues {
		return false
	}

	for i := 0; i < len(a.Keys); i++ {
		if a.Keys[i] != b.Keys[i] || a.Kinds[i] != b.Kinds[i] {
			return false
		}
	}

	return true
}

func (c *ProgramContext) aggregatePlanHash(plan *bytecode.AggregatePlan) uint64 {
	h := fnv.New64a()
	h.Write([]byte("aggregate_plan:"))

	if plan.TrackGroupValues {
		h.Write([]byte{1})
	} else {
		h.Write([]byte{0})
	}

	for i, key := range plan.Keys {
		h.Write([]byte(key))
		h.Write([]byte{0})

		var buf [8]byte
		binary.LittleEndian.PutUint64(buf[:], uint64(plan.Kinds[i]))
		h.Write(buf[:])
	}

	return h.Sum64()
}
