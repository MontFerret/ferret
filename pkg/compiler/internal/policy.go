package internal

import (
	"github.com/MontFerret/ferret/v2/pkg/bytecode"
	"github.com/MontFerret/ferret/v2/pkg/compiler/internal/core"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/source"
)

type (
	RecoveryCompiler struct {
		ctx      *CompilationSession
		exprs    *ExprCompiler
		literals *LiteralCompiler
		facts    *TypeFacts
	}

	// OperationRecoverySpec describes one operation's recovery-owned execution surface.
	// Operation compilers provide execution shapes while RecoveryCompiler owns plan
	// collection, plan merging, widening, retry/fallback orchestration, and catch setup.
	OperationRecoverySpec struct {
		Owner                core.RecoveryTailOwner
		OuterPlan            core.RecoveryPlan
		CompilePlain         func() bytecode.Operand
		CompileSuppressed    func() bytecode.Operand
		CompileTimeoutAware  func(timeoutLabel, endLabel core.Label) bytecode.Operand
		BuildProtected       func(recoveryLabel, timeoutLabel, endLabel core.Label) ProtectedRecoveryRegion
		ShouldBuildProtected func(plan core.RecoveryPlan) bool
		CompileFinalAttempt  func(plan core.RecoveryPlan) bytecode.Operand
		TimeoutSpan          source.Span
		JumpMode             core.CatchJumpMode
		Options              core.RecoveryPlanOptions
	}

	// ProtectedRecoveryRegion describes the guarded portion of an operation,
	// from StartCatch up to the EndCatch boundary. A zero CatchHandler means the
	// catch table should jump directly to the generic recovery handler emitted
	// by RecoveryCompiler.
	ProtectedRecoveryRegion struct {
		Result       bytecode.Operand
		StartCatch   core.Anchor
		EndCatch     core.Anchor
		CatchHandler core.Anchor
		HasTimeout   bool
	}
)

func NewRecoveryCompiler(ctx *CompilationSession) *RecoveryCompiler {
	return &RecoveryCompiler{ctx: ctx}
}

func (c *RecoveryCompiler) bind(exprs *ExprCompiler, literals *LiteralCompiler, facts *TypeFacts) {
	if c == nil {
		return
	}

	c.exprs = exprs
	c.literals = literals
	c.facts = facts
}

func (c *RecoveryCompiler) CompileWithErrorPolicy(policy core.ErrorPolicy, jumpMode core.CatchJumpMode, compile func() bytecode.Operand) bytecode.Operand {
	if compile == nil {
		return bytecode.NoopOperand
	}

	if policy != core.ErrorPolicySuppress {
		return compile()
	}

	firstTemp := c.ctx.Function.Registers.Size()
	startCatch := c.ctx.Program.Emitter.MarkAnchor()
	out := compile()
	endCatch := c.ctx.Program.Emitter.MarkAnchor()
	if c.ctx.Program.Emitter.IsEmptyRange(startCatch, endCatch) {
		return out
	}

	if jumpMode == core.CatchJumpModeEnd {
		c.ctx.Program.CatchTable.PushResumeAtEnd(startCatch, endCatch)

		return out
	}

	// A failure can skip the instruction that would have replaced a previous
	// iteration's result. Only clear our own result, never a caller's binding.
	clearResult := jumpMode == core.CatchJumpModeNone && out != bytecode.NoopOperand
	if clearResult {
		out = ensureOperandRegister(c.ctx, c.facts, out)
		if out.Register() < firstTemp {
			dst := c.ctx.Function.Registers.Allocate()
			c.facts.EmitMoveAuto(dst, out)
			out = dst
		}
		c.ctx.Function.Types.Set(out, core.TypeAny)
	}

	endLabel := c.ctx.Program.Emitter.NewLabel("error", "suppress", "end")
	c.ctx.Program.Emitter.EmitJump(endLabel)
	handler := c.ctx.Program.Emitter.MarkAnchor()
	if clearResult {
		c.ctx.Program.Emitter.EmitLoadNone(out)
	} else {
		c.ctx.Program.Emitter.EmitJump(endLabel)
	}
	c.ctx.Program.Emitter.MarkLabel(endLabel)

	c.ctx.Program.CatchTable.Push(startCatch, endCatch, handler)

	return out
}

func (c *RecoveryCompiler) CompileOperation(spec OperationRecoverySpec) bytecode.Operand {
	plan := c.NormalizePlan(c.MergePlans(c.CollectPlan(spec.Owner, spec.Options), spec.OuterPlan))

	if plan.OnError != nil && plan.OnError.ActionKind != core.RecoveryActionFail {
		if spec.shouldBuildProtected(plan) {
			return c.compileProtectedOperation(plan, spec)
		}

		return c.compileDirectOperation(plan, spec)
	}

	return c.WidenResultType(c.compileOperationFinalAttempt(spec, plan), plan)
}

func (c *RecoveryCompiler) compileDirectOperation(plan core.RecoveryPlan, spec OperationRecoverySpec) bytecode.Operand {
	if spec.CompilePlain == nil {
		return bytecode.NoopOperand
	}

	if hasErrorReturnNoneHandler(plan) {
		compile := spec.CompileSuppressed
		if compile == nil {
			compile = spec.CompilePlain
		}

		out := c.CompileWithErrorPolicy(core.ErrorPolicySuppress, spec.JumpMode, compile)
		return c.WidenResultType(out, plan)
	}

	buildProtected := c.directProtectedRegionBuilder(spec.CompilePlain)

	switch plan.OnError.ActionKind {
	case core.RecoveryActionReturn:
		return c.compileOperationWithErrorReturn(plan, spec.TimeoutSpan, buildProtected)
	case core.RecoveryActionRetry:
		return c.compileOperationWithErrorRetry(plan, spec.TimeoutSpan, buildProtected, func() bytecode.Operand {
			return c.compileOperationFinalAttempt(spec, core.RecoveryPlan{OnTimeout: plan.OnTimeout})
		})
	default:
		return c.WidenResultType(c.compileOperationFinalAttempt(spec, plan), plan)
	}
}

func (c *RecoveryCompiler) compileProtectedOperation(plan core.RecoveryPlan, spec OperationRecoverySpec) bytecode.Operand {
	if spec.BuildProtected == nil {
		return c.WidenResultType(c.compileOperationFinalAttempt(spec, plan), plan)
	}

	switch plan.OnError.ActionKind {
	case core.RecoveryActionReturn:
		return c.compileOperationWithErrorReturn(plan, spec.TimeoutSpan, spec.BuildProtected)
	case core.RecoveryActionRetry:
		return c.compileOperationWithErrorRetry(plan, spec.TimeoutSpan, spec.BuildProtected, func() bytecode.Operand {
			return c.compileOperationFinalAttempt(spec, core.RecoveryPlan{OnTimeout: plan.OnTimeout})
		})
	default:
		return c.WidenResultType(c.compileOperationFinalAttempt(spec, plan), plan)
	}
}

func (c *RecoveryCompiler) compileOperationFinalAttempt(spec OperationRecoverySpec, plan core.RecoveryPlan) bytecode.Operand {
	if spec.CompileFinalAttempt != nil {
		return spec.CompileFinalAttempt(plan)
	}

	if plan.OnTimeout != nil && spec.CompileTimeoutAware != nil {
		return c.compileWithTimeoutRecovery(plan, spec.TimeoutSpan, spec.CompileTimeoutAware)
	}

	if spec.CompilePlain != nil {
		return spec.CompilePlain()
	}

	return bytecode.NoopOperand
}

func (c *RecoveryCompiler) compileWithTimeoutRecovery(
	plan core.RecoveryPlan,
	timeoutSpan source.Span,
	compile func(timeoutLabel, endLabel core.Label) bytecode.Operand,
) bytecode.Operand {
	if compile == nil {
		return bytecode.NoopOperand
	}

	timeoutLabel := c.ctx.Program.Emitter.NewLabel("recovery", "timeout", "handle")
	endLabel := c.ctx.Program.Emitter.NewLabel("recovery", "timeout", "end")
	out := ensureOperandRegister(c.ctx, c.facts, compile(timeoutLabel, endLabel))

	if out == bytecode.NoopOperand {
		return out
	}

	c.emitTimeoutHandler(out, plan, timeoutSpan, timeoutLabel, endLabel)
	c.ctx.Program.Emitter.MarkLabel(endLabel)

	return c.WidenResultType(out, plan)
}

func (c *RecoveryCompiler) directProtectedRegionBuilder(compile func() bytecode.Operand) func(recoveryLabel, timeoutLabel, endLabel core.Label) ProtectedRecoveryRegion {
	return func(_ core.Label, _ core.Label, endLabel core.Label) ProtectedRecoveryRegion {
		startCatch := c.ctx.Program.Emitter.MarkAnchor()
		out := ensureOperandRegister(c.ctx, c.facts, compile())
		endCatch := c.ctx.Program.Emitter.MarkAnchor()
		region := ProtectedRecoveryRegion{
			Result:     out,
			StartCatch: startCatch,
			EndCatch:   endCatch,
		}

		if region.isEmpty(c.ctx.Program.Emitter) {
			return region
		}

		c.ctx.Program.Emitter.EmitJump(endLabel)

		return region
	}
}

func (c *RecoveryCompiler) compileOperationWithErrorReturn(
	plan core.RecoveryPlan,
	timeoutSpan source.Span,
	buildProtected func(recoveryLabel, timeoutLabel, endLabel core.Label) ProtectedRecoveryRegion,
) bytecode.Operand {
	recoveryLabel := c.ctx.Program.Emitter.NewLabel("recovery", "error", "handle")
	timeoutLabel := c.ctx.Program.Emitter.NewLabel("recovery", "timeout", "handle")
	endLabel := c.ctx.Program.Emitter.NewLabel("recovery", "error", "end")
	region := buildProtected(recoveryLabel, timeoutLabel, endLabel)

	if region.isEmpty(c.ctx.Program.Emitter) {
		return region.Result
	}

	handlerStart := c.ctx.Program.Emitter.MarkAnchor()
	c.ctx.Program.Emitter.MarkLabel(recoveryLabel)

	fallback := c.exprs.Compile(plan.OnError.Expr)
	c.facts.EmitMoveAuto(ensureOperandRegister(c.ctx, c.facts, region.Result), ensureOperandRegister(c.ctx, c.facts, fallback))
	c.ctx.Program.Emitter.EmitJump(endLabel)

	if region.HasTimeout {
		c.emitTimeoutHandler(region.Result, plan, timeoutSpan, timeoutLabel, endLabel)
	}

	c.ctx.Program.Emitter.MarkLabel(endLabel)

	c.pushProtectedCatch(region, handlerStart)

	return c.WidenResultType(region.Result, plan)
}

func (c *RecoveryCompiler) compileOperationWithErrorRetry(
	plan core.RecoveryPlan,
	timeoutSpan source.Span,
	buildProtected func(recoveryLabel, timeoutLabel, endLabel core.Label) ProtectedRecoveryRegion,
	compileFinalAttempt func() bytecode.Operand,
) bytecode.Operand {
	handler := plan.OnError
	if !recoveryHandlerRetries(handler) || handler.Retry == nil {
		if compileFinalAttempt != nil {
			return compileFinalAttempt()
		}

		return bytecode.NoopOperand
	}

	retry := handler.Retry
	if retry.FinalActionKind != core.RecoveryActionReturn && retry.Count <= 0 {
		if compileFinalAttempt != nil {
			return compileFinalAttempt()
		}

		return bytecode.NoopOperand
	}

	resultReg := bytecode.NoopOperand
	zeroReg := c.facts.LoadConstant(runtime.ZeroInt)
	retriesRemainingReg := c.facts.LoadConstant(runtime.NewInt64(retry.Count))

	state := c.initRetryDelayState(retry)
	retryStart := c.ctx.Program.Emitter.NewLabel("recovery", "retry", "start")
	recoveryLabel := c.ctx.Program.Emitter.NewLabel("recovery", "retry", "handle")
	timeoutLabel := c.ctx.Program.Emitter.NewLabel("recovery", "timeout", "handle")
	endLabel := c.ctx.Program.Emitter.NewLabel("recovery", "retry", "end")
	var finalAttemptLabel core.Label

	if retry.FinalActionKind != core.RecoveryActionReturn {
		finalAttemptLabel = c.ctx.Program.Emitter.NewLabel("recovery", "retry", "final")
	}

	c.ctx.Program.Emitter.MarkLabel(retryStart)
	region := buildProtected(recoveryLabel, timeoutLabel, endLabel)

	if region.isEmpty(c.ctx.Program.Emitter) {
		return region.Result
	}

	resultReg = ensureOperandRegister(c.ctx, c.facts, region.Result)

	handlerStart := c.ctx.Program.Emitter.MarkAnchor()
	c.ctx.Program.Emitter.MarkLabel(recoveryLabel)

	retriesAvailableReg := c.ctx.Function.Registers.Allocate()
	c.ctx.Program.Emitter.EmitGt(retriesAvailableReg, retriesRemainingReg, zeroReg)

	onExhausted := c.ctx.Program.Emitter.NewLabel("recovery", "retry", "exhausted")
	c.ctx.Program.Emitter.EmitJumpIfFalse(retriesAvailableReg, onExhausted)
	c.ctx.Program.Emitter.EmitA(bytecode.OpDecr, retriesRemainingReg)
	c.EmitRetryDelay(retry, state)

	if retry.FinalActionKind == core.RecoveryActionReturn {
		c.ctx.Program.Emitter.EmitJump(retryStart)
	} else {
		moreProtectedReg := c.ctx.Function.Registers.Allocate()
		c.ctx.Program.Emitter.EmitGt(moreProtectedReg, retriesRemainingReg, zeroReg)
		c.ctx.Program.Emitter.EmitJumpIfTrue(moreProtectedReg, retryStart)
		c.ctx.Program.Emitter.EmitJump(finalAttemptLabel)
	}

	c.ctx.Program.Emitter.MarkLabel(onExhausted)
	if retry.FinalActionKind == core.RecoveryActionReturn {
		fallback := c.exprs.Compile(retry.FinalExpr)
		c.facts.EmitMoveAuto(resultReg, ensureOperandRegister(c.ctx, c.facts, fallback))
		c.ctx.Program.Emitter.EmitJump(endLabel)
	} else {
		c.ctx.Program.Emitter.EmitJump(finalAttemptLabel)
	}

	if region.HasTimeout {
		c.emitTimeoutHandler(resultReg, plan, timeoutSpan, timeoutLabel, endLabel)
	}

	if retry.FinalActionKind != core.RecoveryActionReturn {
		c.ctx.Program.Emitter.MarkLabel(finalAttemptLabel)

		if compileFinalAttempt != nil {
			finalOut := ensureOperandRegister(c.ctx, c.facts, compileFinalAttempt())
			if finalOut != bytecode.NoopOperand && finalOut != resultReg {
				c.facts.EmitMoveAuto(resultReg, finalOut)
			}
		}
	}

	c.pushProtectedCatch(region, handlerStart)
	c.ctx.Program.Emitter.MarkLabel(endLabel)

	return c.WidenResultType(resultReg, plan)
}

func (c *RecoveryCompiler) emitTimeoutHandler(
	result bytecode.Operand,
	plan core.RecoveryPlan,
	timeoutSpan source.Span,
	timeoutLabel, endLabel core.Label,
) {
	c.ctx.Program.Emitter.MarkLabel(timeoutLabel)

	switch {
	case plan.OnTimeout != nil && plan.OnTimeout.ActionKind == core.RecoveryActionReturn:
		fallback := c.exprs.Compile(plan.OnTimeout.Expr)
		c.facts.EmitMoveAuto(ensureOperandRegister(c.ctx, c.facts, result), ensureOperandRegister(c.ctx, c.facts, fallback))
		c.ctx.Program.Emitter.EmitJump(endLabel)
	default:
		c.ctx.Program.Emitter.WithSpan(timeoutFailureSpan(plan, timeoutSpan), func() {
			c.ctx.Program.Emitter.Emit(bytecode.OpFailTimeout)
		})
	}
}

// isEmpty reports whether the region guards no instructions, including when
// its operation produced no result and recorded no boundaries.
func (r ProtectedRecoveryRegion) isEmpty(emitter *core.Emitter) bool {
	if r.Result == bytecode.NoopOperand || !r.StartCatch.Valid() || !r.EndCatch.Valid() {
		return true
	}

	return emitter.IsEmptyRange(r.StartCatch, r.EndCatch)
}

func (spec OperationRecoverySpec) shouldBuildProtected(plan core.RecoveryPlan) bool {
	if spec.BuildProtected == nil {
		return false
	}

	if spec.ShouldBuildProtected != nil {
		return spec.ShouldBuildProtected(plan)
	}

	return true
}

func (c *RecoveryCompiler) pushProtectedCatch(region ProtectedRecoveryRegion, handler core.Anchor) {
	if region.isEmpty(c.ctx.Program.Emitter) {
		return
	}

	if region.CatchHandler.Valid() {
		handler = region.CatchHandler
	}

	c.ctx.Program.CatchTable.Push(region.StartCatch, region.EndCatch, handler)
}
