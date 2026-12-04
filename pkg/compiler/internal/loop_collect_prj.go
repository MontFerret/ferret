package internal

import (
	"github.com/MontFerret/ferret/v2/pkg/bytecode"
	"github.com/MontFerret/ferret/v2/pkg/compiler/internal/core"
	parser "github.com/MontFerret/ferret/v2/pkg/parser/diagnostics"
	"github.com/MontFerret/ferret/v2/pkg/parser/fql"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

// initializeProjection handles the projection setup for group variables and counters.
// It processes either a group projection or a counter projection, depending on which is present.
// For group projections, it compiles the variable projection. For counters, it extracts the counter variable name.
// Returns a CollectorProjection object that encapsulates the projection information.
func (c *CollectCompiler) initializeProjection(kv *core.KV, projection fql.ICollectGroupProjectionContext, counter fql.ICollectCounterContext) *core.CollectorProjection {
	// Handle group variable projection
	if projection != nil {
		varName, value := c.compileGroupVariableProjection(projection)
		kv.Value = value

		return core.NewCollectorGroupProjection(varName, projection)
	}

	// Handle counter projection
	if counter != nil {
		// Extract the target variable after INTO
		varName := textOfBindingIdentifier(counter.BindingIdentifier())
		if varName == "" {
			err := c.ctx.Program.Errors.Create(parser.SemanticError, counter, "Missing counter projection variable")
			err.Hint = "Use WITH COUNT INTO <variable>."
			c.ctx.Program.Errors.Add(err)

			return nil
		}

		// Create a count projection with the variable name
		return core.NewCollectorCountProjection(varName, counter)
	}

	// If neither projection nor counter is present, return nil
	return nil
}

// finalizeProjection completes the projection setup by creating and assigning local variables.
// It handles different behaviors based on whether grouping and aggregation are used.
// Returns the register containing the projected value.
func (c *CollectCompiler) finalizeProjection(spec *core.Collector, aggregator bytecode.Operand) bytecode.Operand {
	loop := c.ctx.Function.Loops.Current()
	varName := spec.Projection().VariableName()

	if spec.HasGrouping() || !spec.HasAggregation() {
		// For cases with grouping or without aggregation:
		// Now we need to expand group variables from the dataset
		loop.ValueName = varName

		// Assign the aggregator value to the local variable with the projection name
		if !c.assignLocalOrReport(spec.Projection().Context(), loop.ValueName, core.TypeUnknown, aggregator) {
			if existing, found := c.ctx.Function.Symbols.ResolveBinding(loop.ValueName); found {
				if existing.Storage == core.BindingStorageCell {
					c.ctx.Program.Emitter.EmitStoreCell(existing.Register, ensureOperandRegister(c.ctx, c.facts, aggregator))
				} else {
					c.facts.EmitMoveAuto(existing.Register, aggregator)
				}
			}
		}

		return loop.Value
	}

	// For cases with aggregation but without grouping:
	// Load the value from the aggregator using the projection variable name as key
	key := c.facts.LoadConstant(runtime.String(varName))
	val := c.declareLocalOrReport(spec.Projection().Context(), varName, core.TypeUnknown)
	c.ctx.Program.Emitter.EmitABC(bytecode.OpLoadKey, val, aggregator, key)

	return val
}

// compileGroupVariableProjection returns the projection binding and its input to the collector.
func (c *CollectCompiler) compileGroupVariableProjection(groupVar fql.ICollectGroupProjectionContext) (string, bytecode.Operand) {
	if identifier := groupVar.BindingIdentifier(); identifier != nil {
		return identifier.GetText(), c.compileDefaultGroupProjection(groupVar.CollectGroupProjectionFilter())
	}

	if selector := groupVar.CollectSelector(); selector != nil {
		value := c.exprs.Compile(selector.Expression())

		return textOfBindingIdentifier(selector.BindingIdentifier()), ensureOperandRegister(c.ctx, c.facts, value)
	}

	return "", bytecode.NoopOperand
}

// compileDefaultGroupProjection builds an object from all row bindings or an explicit KEEP list.
func (c *CollectCompiler) compileDefaultGroupProjection(keeper fql.ICollectGroupProjectionFilterContext) bytecode.Operand {
	dst := c.ctx.Function.Registers.Allocate()

	if keeper == nil {
		variables := c.ctx.Function.Symbols.LocalVariables()
		scope := core.NewScopeProjection(c.ctx.Function.Registers, c.ctx.Program.Emitter, c.ctx.Function.Symbols, c.ctx.Function.Types, variables)
		scope.EmitAsObject(dst)

		return dst
	}

	variables := keeper.AllIdentifier()
	resolved := make([]bytecode.Operand, len(variables))

	for i, variable := range variables {
		varName := variable.GetText()
		binding, found := c.ctx.Function.Symbols.ResolveBinding(varName)

		if !found {
			reportVariableNotFound(c.ctx, variable.GetSymbol(), varName)
			noneReg := c.ctx.Function.Registers.Allocate()
			c.ctx.Program.Emitter.EmitA(bytecode.OpLoadNone, noneReg)
			c.ctx.Function.Types.Set(noneReg, core.TypeNone)
			resolved[i] = noneReg

			continue
		}

		if c.ctx.Program.Semantics != nil {
			c.ctx.Program.Semantics.RecordBindingReference(binding.ID, parser.SpanFromToken(variable.GetSymbol()))
		}

		resolved[i] = c.bindings.LoadBindingValue(binding)
	}

	c.ctx.Program.Emitter.EmitObject(dst, len(variables))
	c.ctx.Function.Types.Set(dst, core.TypeObject)

	for i, variable := range variables {
		keyConst := c.ctx.Function.Symbols.AddConstant(runtime.String(variable.GetText()))
		c.ctx.Program.Emitter.EmitObjectSetConst(dst, keyConst, resolved[i])
	}

	return dst
}
