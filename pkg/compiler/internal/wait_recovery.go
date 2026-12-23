package internal

import (
	"github.com/antlr4-go/antlr/v4"

	"github.com/MontFerret/ferret/v2/pkg/bytecode"
	"github.com/MontFerret/ferret/v2/pkg/compiler/internal/core"
	parserd "github.com/MontFerret/ferret/v2/pkg/parser/diagnostics"
	"github.com/MontFerret/ferret/v2/pkg/parser/fql"
)

// WaitCompiler handles the compilation of WAITFOR expressions in FQL queries.
// It transforms wait operations into VM instructions for event streaming and polling.
type WaitCompiler struct {
	ctx      *CompilationSession
	bindings *BindingCompiler
	dispatch *DispatchCompiler
	exprs    *ExprCompiler
	literals *LiteralCompiler
	recovery *RecoveryCompiler
	facts    *TypeFacts
}

// NewWaitCompiler creates a new instance of WaitCompiler with the given compiler context.
func NewWaitCompiler(ctx *CompilationSession) *WaitCompiler {
	return &WaitCompiler{
		ctx: ctx,
	}
}

func (c *WaitCompiler) bind(bindings *BindingCompiler, dispatch *DispatchCompiler, exprs *ExprCompiler, literals *LiteralCompiler, recovery *RecoveryCompiler, facts *TypeFacts) {
	if c == nil {
		return
	}

	c.bindings = bindings
	c.dispatch = dispatch
	c.exprs = exprs
	c.literals = literals
	c.recovery = recovery
	c.facts = facts
}

// Compile processes a WAITFOR expression from the FQL AST and generates the appropriate VM instructions.
func (c *WaitCompiler) Compile(ctx fql.IWaitForExpressionContext) bytecode.Operand {
	return c.CompileWithOuterRecoveryPlan(ctx, core.RecoveryPlan{})
}

// CompileWithOuterRecoveryPlan is the supported cross-compiler entrypoint for
// WAITFOR expressions that need their recovery tails merged with an outer plan.
func (c *WaitCompiler) CompileWithOuterRecoveryPlan(ctx fql.IWaitForExpressionContext, outerPlan core.RecoveryPlan) bytecode.Operand {
	return c.compileWithRecovery(ctx, outerPlan, false)
}

func (c *WaitCompiler) compileWithRecovery(ctx fql.IWaitForExpressionContext, outerPlan core.RecoveryPlan, suppressed bool) bytecode.Operand {
	if ctx == nil {
		return bytecode.NoopOperand
	}

	c.ctx.Function.Symbols.EnterScope()
	defer c.ctx.Function.Symbols.ExitScope()

	if c.ctx.Program.Semantics != nil {
		c.ctx.Program.Semantics.EnterScope(parserd.SpanFromRuleContext(ctx.(antlr.ParserRuleContext)))
		defer c.ctx.Program.Semantics.ExitScope()
	}

	return c.recovery.CompileOperation(c.newWaitOperationRecoverySpec(ctx, outerPlan, suppressed))
}

func (c *WaitCompiler) newWaitOperationRecoverySpec(ctx fql.IWaitForExpressionContext, outerPlan core.RecoveryPlan, suppressed bool) OperationRecoverySpec {
	spec := OperationRecoverySpec{
		Owner: ctx,
		Options: core.RecoveryPlanOptions{
			AllowTimeout: true,
			HasTimeout:   waitForHasExplicitTimeoutClause(ctx),
		},
		OuterPlan: outerPlan,
	}

	if ctx == nil {
		return spec
	}

	if timeout := waitForTimeoutClause(ctx); timeout != nil {
		spec.TimeoutSpan = waitForSpan(timeout, nil)
	}

	// An outer ? must resume after cleanup. Jumping to the last instruction
	// of a wait can re-enter FAILTIMEOUT and catch the same failure forever.
	if ev := ctx.WaitForEventGroupExpression(); ev != nil {
		guard := suppressed || waitForEventGroupTriggerClause(ev) != nil
		spec.CompilePlain = func() bytecode.Operand {
			if guard {
				return c.compileEventGroupWithGuardedCleanup(ev)
			}

			return c.compileEventGroup(ev)
		}

		spec.BuildProtected = func(recoveryLabel, timeoutLabel, endLabel core.Label) ProtectedRecoveryRegion {
			return c.buildProtectedEventGroupRecovery(ev, recoveryLabel, timeoutLabel, endLabel)
		}

		if waitForEventGroupTimeoutClause(ev) != nil {
			spec.CompileTimeoutAware = func(timeoutLabel, endLabel core.Label) bytecode.Operand {
				if guard {
					return c.compileEventGroupWithGuardedTimeoutCleanup(ev, timeoutLabel, endLabel)
				}

				return c.compileEventGroupWithTimeoutRecovery(ev, timeoutLabel, endLabel)
			}
		}

		return spec
	}

	if ev := ctx.WaitForEventExpression(); ev != nil {
		guard := suppressed || waitForEventTriggerClause(ev) != nil
		spec.CompilePlain = func() bytecode.Operand {
			if guard {
				return c.compileEventWithGuardedCleanup(ev)
			}

			return c.compileEvent(ev)
		}

		spec.BuildProtected = func(recoveryLabel, timeoutLabel, endLabel core.Label) ProtectedRecoveryRegion {
			return c.buildProtectedEventRecovery(ev, recoveryLabel, timeoutLabel, endLabel)
		}

		if waitForEventTimeoutClause(ev) != nil {
			spec.CompileTimeoutAware = func(timeoutLabel, endLabel core.Label) bytecode.Operand {
				if guard {
					return c.compileEventWithGuardedTimeoutCleanup(ev, timeoutLabel, endLabel)
				}

				return c.compileEventWithTimeoutRecovery(ev, timeoutLabel, endLabel)
			}
		}

		return spec
	}

	if pred := ctx.WaitForPredicateGroupExpression(); pred != nil {
		spec.CompilePlain = func() bytecode.Operand {
			return c.compilePredicateGroup(pred)
		}

		if pred.TimeoutClause() != nil {
			spec.CompileTimeoutAware = func(timeoutLabel, endLabel core.Label) bytecode.Operand {
				return c.compilePredicateGroupWithTimeoutRecovery(pred, timeoutLabel, endLabel)
			}

			spec.BuildProtected = func(recoveryLabel, timeoutLabel, endLabel core.Label) ProtectedRecoveryRegion {
				return c.buildProtectedPredicateGroupRecovery(pred, recoveryLabel, timeoutLabel, endLabel)
			}

			spec.ShouldBuildProtected = func(plan core.RecoveryPlan) bool {
				return plan.OnTimeout != nil
			}
		}

		return spec
	}

	if pred := ctx.WaitForPredicateExpression(); pred != nil {
		spec.CompilePlain = func() bytecode.Operand {
			return c.compilePredicate(pred)
		}

		if pred.TimeoutClause() != nil {
			spec.CompileTimeoutAware = func(timeoutLabel, endLabel core.Label) bytecode.Operand {
				return c.compilePredicateWithTimeoutRecovery(pred, timeoutLabel, endLabel)
			}

			spec.BuildProtected = func(recoveryLabel, timeoutLabel, endLabel core.Label) ProtectedRecoveryRegion {
				return c.buildProtectedPredicateRecovery(pred, recoveryLabel, timeoutLabel, endLabel)
			}

			spec.ShouldBuildProtected = func(plan core.RecoveryPlan) bool {
				return plan.OnTimeout != nil
			}
		}
	}

	return spec
}

func (c *WaitCompiler) buildProtectedPredicateGroupRecovery(
	ctx fql.IWaitForPredicateGroupExpressionContext,
	_ core.Label,
	timeoutLabel core.Label,
	endLabel core.Label,
) ProtectedRecoveryRegion {
	config, ok := c.prepareWaitPredicateGroupConfig(ctx)
	if !ok {
		return ProtectedRecoveryRegion{Result: bytecode.NoopOperand}
	}

	state := c.initWaitPredicatePollState(config.mode, config.waitPredicateScheduleConfig)
	hasTimeout := config.timeoutReg != bytecode.NoopOperand
	protectedTimeout := core.Label{}

	if hasTimeout {
		protectedTimeout = c.ctx.Program.Emitter.NewLabel()
	}

	startCatch := c.ctx.Program.Emitter.MarkAnchor()
	c.emitWaitPredicateGroupPollLoopWithRecovery(config, state, protectedTimeout, endLabel)
	endCatch := c.ctx.Program.Emitter.MarkAnchor()

	if hasTimeout {
		c.ctx.Program.Emitter.MarkLabel(protectedTimeout)
		c.ctx.Program.Emitter.EmitJump(timeoutLabel)
	}

	return ProtectedRecoveryRegion{
		Result:     state.resultReg,
		StartCatch: startCatch,
		EndCatch:   endCatch,
		HasTimeout: hasTimeout,
	}
}

func (c *WaitCompiler) buildProtectedEventRecovery(
	ctx fql.IWaitForEventExpressionContext,
	recoveryLabel, timeoutLabel, endLabel core.Label,
) ProtectedRecoveryRegion {
	hasTimeout := waitForEventTimeoutClause(ctx) != nil
	streamReg := c.ctx.Function.Registers.Allocate()
	resultReg := c.ctx.Function.Registers.Allocate()
	errorStateReg := c.ctx.Function.Registers.Allocate()
	streamReadyReg := c.ctx.Function.Registers.Allocate()
	timeoutStateReg := bytecode.NoopOperand

	if hasTimeout {
		timeoutStateReg = c.ctx.Function.Registers.Allocate()
		c.ctx.Program.Emitter.EmitBoolean(timeoutStateReg, false)
	}

	c.ctx.Program.Emitter.EmitLoadNone(resultReg)
	c.ctx.Program.Emitter.EmitBoolean(errorStateReg, false)
	c.ctx.Program.Emitter.EmitBoolean(streamReadyReg, false)

	startCatch := c.ctx.Program.Emitter.MarkAnchor()
	state, ok := c.buildWaitEventState(ctx)
	if !ok {
		return ProtectedRecoveryRegion{Result: bytecode.NoopOperand}
	}

	c.emitWaitEventStreamSetupWithReady(state, streamReg, streamReadyReg)
	c.compileWaitEventTrigger(ctx)

	start := c.ctx.Program.Emitter.NewLabel()
	iterationDone := c.ctx.Program.Emitter.NewLabel()
	cleanup := c.ctx.Program.Emitter.NewLabel()
	routeRecovery := c.ctx.Program.Emitter.NewLabel("waitfor", "event", "recover")

	c.ctx.Program.Emitter.MarkLabel(start)
	c.emitWaitEventIteration(ctx, state, streamReg, resultReg, timeoutStateReg, start, iterationDone)

	c.ctx.Program.Emitter.EmitJump(cleanup)
	c.ctx.Program.Emitter.MarkLabel(iterationDone)
	c.ctx.Program.Emitter.EmitJump(cleanup)

	c.ctx.Program.Emitter.MarkLabel(cleanup)
	c.emitWaitEventCleanupIfReady(state, streamReg, streamReadyReg)

	endCatch := c.ctx.Program.Emitter.MarkAnchor()

	if hasTimeout {
		c.ctx.Program.Emitter.EmitJumpIfTrue(timeoutStateReg, timeoutLabel)
	}
	c.ctx.Program.Emitter.EmitJumpIfTrue(errorStateReg, routeRecovery)
	c.ctx.Program.Emitter.EmitJump(endLabel)

	errorPrelude := c.ctx.Program.Emitter.MarkAnchor()
	prelude := c.ctx.Program.Emitter.NewLabel("waitfor", "event", "recover", "prelude")
	c.ctx.Program.Emitter.MarkLabel(prelude)
	c.ctx.Program.Emitter.MarkCleanupHandler(prelude, cleanup, false)
	c.ctx.Program.Emitter.EmitBoolean(errorStateReg, true)
	if hasTimeout {
		c.ctx.Program.Emitter.EmitBoolean(timeoutStateReg, false)
	}
	c.ctx.Program.Emitter.EmitJump(cleanup)

	c.ctx.Program.Emitter.MarkLabel(routeRecovery)
	c.ctx.Program.Emitter.EmitBoolean(errorStateReg, false)
	if hasTimeout {
		c.ctx.Program.Emitter.EmitBoolean(timeoutStateReg, false)
	}

	c.ctx.Program.Emitter.EmitJump(recoveryLabel)

	return ProtectedRecoveryRegion{
		Result:       resultReg,
		StartCatch:   startCatch,
		EndCatch:     endCatch,
		CatchHandler: errorPrelude,
		HasTimeout:   hasTimeout,
	}
}

func (c *WaitCompiler) buildProtectedPredicateRecovery(
	ctx fql.IWaitForPredicateExpressionContext,
	_ core.Label,
	timeoutLabel core.Label,
	endLabel core.Label,
) ProtectedRecoveryRegion {
	config, ok := c.prepareWaitPredicateConfig(ctx)
	if !ok {
		return ProtectedRecoveryRegion{Result: bytecode.NoopOperand}
	}

	state := c.initWaitPredicatePollState(config.mode, config.waitPredicateScheduleConfig)
	hasTimeout := config.timeoutReg != bytecode.NoopOperand

	start := c.ctx.Program.Emitter.NewLabel()
	success := c.ctx.Program.Emitter.NewLabel()
	protectedTimeout := core.Label{}

	if hasTimeout {
		protectedTimeout = c.ctx.Program.Emitter.NewLabel()
	}

	startCatch := c.ctx.Program.Emitter.MarkAnchor()

	c.ctx.Program.Emitter.MarkLabel(start)
	valueReg := c.emitWaitPredicatePollIteration(config, state, start, success, protectedTimeout)

	c.ctx.Program.Emitter.MarkLabel(success)
	c.emitWaitSuccessResult(config.mode, state.resultReg, valueReg)
	c.ctx.Program.Emitter.EmitJump(endLabel)

	endCatch := c.ctx.Program.Emitter.MarkAnchor()

	if hasTimeout {
		c.ctx.Program.Emitter.MarkLabel(protectedTimeout)
		c.ctx.Program.Emitter.EmitJump(timeoutLabel)
	}

	return ProtectedRecoveryRegion{
		Result:     state.resultReg,
		StartCatch: startCatch,
		EndCatch:   endCatch,
		HasTimeout: hasTimeout,
	}
}
