package internal

import (
	"github.com/antlr4-go/antlr/v4"

	"github.com/MontFerret/ferret/v2/pkg/bytecode"
	"github.com/MontFerret/ferret/v2/pkg/compiler/internal/core"
	"github.com/MontFerret/ferret/v2/pkg/parser/diagnostics"
)

// WithDebugPoint records a logical source stop only when compiling the location
// emits executable bytecode. Bindings are captured before compilation.
func (c *CompilationSession) WithDebugPoint(ctx antlr.ParserRuleContext, compile func()) {
	c.WithDebugPointKind(ctx, bytecode.DebugPointStatement, compile)
}

// WithDebugPointKind records a logical source stop with an explicit semantic
// role only when compiling the location emits executable bytecode.
func (c *CompilationSession) WithDebugPointKind(ctx antlr.ParserRuleContext, kind bytecode.DebugPointKind, compile func()) {
	c.withDebugPointKind(ctx, kind, false, compile)
}

// WithRetainedDebugPointKind records a logical source stop even when the
// location's value is intentionally discarded and emits no other bytecode.
func (c *CompilationSession) WithRetainedDebugPointKind(ctx antlr.ParserRuleContext, kind bytecode.DebugPointKind, compile func()) {
	c.withDebugPointKind(ctx, kind, true, compile)
}

// ResolveDebugPoints binds every recorded debug point to the pc of its source
// point and returns the points. A point records its pc when it is lowered,
// but a later clause can insert instructions ahead of it. Each source point
// carries its point id, so the emitted code is the authority.
func (c *ProgramContext) ResolveDebugPoints() []bytecode.DebugPoint {
	points := c.DebugPoints
	if len(points) == 0 {
		return points
	}

	resolved := 0

	for pc, inst := range c.Emitter.Bytecode() {
		if inst.Opcode != bytecode.OpSourcePoint {
			continue
		}

		id := int(inst.Operands[0])
		if id < 0 || id >= len(points) || points[id].ID != bytecode.DebugPointID(id) {
			core.PanicInvariantf("source point at pc %d references unknown debug point %d", pc, id)
		}

		points[id].PC = pc
		resolved++
	}

	if resolved != len(points) {
		core.PanicInvariantf("resolved %d of %d debug points", resolved, len(points))
	}

	return points
}

func (c *CompilationSession) withDebugPointKind(
	ctx antlr.ParserRuleContext,
	kind bytecode.DebugPointKind,
	retainEmpty bool,
	compile func(),
) {
	if compile == nil {
		return
	}

	if c == nil || c.Program == nil || c.Function == nil || !c.Program.DebugInfo || ctx == nil {
		compile()
		return
	}

	pc := c.Program.Emitter.Size()
	vars := c.Function.Symbols.VisibleVariables()
	bindings := make([]bytecode.DebugBinding, 0, len(vars))

	for _, variable := range vars {
		bindings = append(bindings, bytecode.DebugBinding{
			Name:     variable.Name,
			Register: variable.Register,
			Mutable:  variable.Mutable,
			Cell:     variable.Storage == core.BindingStorageCell,
		})
	}

	span := diagnostics.SpanFromRuleContext(ctx)
	pointID := bytecode.DebugPointID(len(c.Program.DebugPoints))
	c.Program.DebugPoints = append(c.Program.DebugPoints, bytecode.DebugPoint{
		ID:         pointID,
		PC:         pc,
		FunctionID: c.Function.FunctionID,
		Kind:       kind,
		Span:       span,
		Bindings:   bindings,
	})

	c.Program.Emitter.WithSpan(span, func() {
		c.Program.Emitter.EmitA(bytecode.OpSourcePoint, bytecode.Operand(pointID))
	})

	compile()

	if !retainEmpty && c.Program.Emitter.Size() == pc+1 {
		c.Program.Emitter.Truncate(pc)
		c.Program.DebugPoints = c.Program.DebugPoints[:len(c.Program.DebugPoints)-1]
	}
}
