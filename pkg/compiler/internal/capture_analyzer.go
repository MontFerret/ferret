package internal

import (
	"github.com/antlr4-go/antlr/v4"

	"github.com/MontFerret/ferret/v2/pkg/bytecode"
	"github.com/MontFerret/ferret/v2/pkg/compiler/internal/core"
	"github.com/MontFerret/ferret/v2/pkg/compiler/internal/optimization"
	"github.com/MontFerret/ferret/v2/pkg/parser/fql"
)

type CaptureAnalyzer struct {
	ctx      *CompilationSession
	bindings *BindingCompiler
	calls    *CallResolver
	states   map[*core.UDFInfo]*udfCaptureState
}

func NewCaptureAnalyzer(ctx *CompilationSession) *CaptureAnalyzer {
	return &CaptureAnalyzer{ctx: ctx}
}

func (c *CaptureAnalyzer) bind(bindings *BindingCompiler, calls *CallResolver) {
	if c == nil {
		return
	}

	c.bindings = bindings
	c.calls = calls
}

func (c *CaptureAnalyzer) AnalyzeProgram(body *fql.BodyContext) {
	if c == nil || c.ctx == nil || c.ctx.Program.UDFs == nil || body == nil {
		return
	}

	env := &udfCaptureEnv{}
	env.push()
	c.states = make(map[*core.UDFInfo]*udfCaptureState, len(c.ctx.Program.UDFs.Functions))

	for _, stmt := range body.AllBodyStatement() {
		if stmt == nil {
			continue
		}

		switch {
		case stmt.VariableDeclaration() != nil:
			c.addDeclarationCaptureBindings(env, stmt.VariableDeclaration())
		case stmt.FunctionDeclaration() != nil:
			decl := stmt.FunctionDeclaration().(*fql.FunctionDeclarationContext)
			name := decl.FunctionName().GetText()
			if fn, ok := c.ctx.Program.UDFs.Resolve(name, c.ctx.Program.UDFs.GlobalScope); ok {
				c.analyzeFunction(fn, env)
			}
		}
	}

	c.collectCallGraph()
	if c.ctx.Program.OptimizationLevel > optimization.None {
		c.selectExecutableFunctions(body)
	}

	c.propagateCallCaptures()
	c.publishCaptures()
}

func (c *CaptureAnalyzer) analyzeFunction(fn *core.UDFInfo, env *udfCaptureEnv) {
	if c == nil || c.ctx == nil || fn == nil || env == nil || fn.Decl == nil {
		return
	}

	state := &udfCaptureState{
		captures: make(map[core.BindingID]core.UDFCapture),
		order:    make([]core.BindingID, 0),
		outer:    env.bindingsByID(),
		owned:    make(map[core.BindingID]captureBindingInfo),
	}
	c.states[fn] = state

	env.push()
	for _, param := range fn.Params {
		binding := captureBindingInfo{ID: param.ID, Name: param.Name}
		env.addBinding(binding)
		state.owned[binding.ID] = binding
	}

	body := fn.Decl.FunctionBody()
	if body != nil {
		if arrow := body.FunctionArrow(); arrow != nil {
			if expr := arrow.Expression(); expr != nil {
				c.collectNodeUsage(expr, env, state)
			}
		}

		if block := body.FunctionBlock(); block != nil {
			for _, stmt := range block.AllFunctionStatement() {
				if stmt == nil {
					continue
				}

				switch {
				case stmt.VariableDeclaration() != nil:
					decl := stmt.VariableDeclaration()
					if decl != nil && decl.Expression() != nil {
						c.collectNodeUsage(decl.Expression(), env, state)
					}

					c.addOwnedDeclarationCaptureBindings(env, state, decl)
				case stmt.AssignmentStatement() != nil:
					c.collectNodeUsage(stmt.AssignmentStatement(), env, state)
				case stmt.FunctionDeclaration() != nil:
					decl := stmt.FunctionDeclaration().(*fql.FunctionDeclarationContext)
					name := decl.FunctionName().GetText()

					if nested, ok := fn.BodyScope.Functions[name]; ok {
						c.analyzeFunction(nested, env)
					}
				case stmt.ForExpression() != nil:
					c.collectForExpression(stmt.ForExpression(), env, state)
				case stmt.ExpressionStatement() != nil:
					c.collectNodeUsage(stmt.ExpressionStatement(), env, state)
				}
			}

			if ret := block.FunctionReturn(); ret != nil {
				c.collectReturnValue(ret.ReturnValue(), env, state)
			}
		}
	}

	env.pop()
}

func (c *CaptureAnalyzer) collectForExpression(
	ctx fql.IForExpressionContext,
	env *udfCaptureEnv,
	state *udfCaptureState,
) {
	if c == nil || ctx == nil || env == nil || state == nil {
		return
	}

	if src := ctx.ForExpressionSource(); src != nil {
		c.collectNodeUsage(src, env, state)
	}

	env.push()
	defer env.pop()

	if pattern := ctx.GetValuePattern(); pattern != nil {
		for _, leaf := range structuredBindingPatternLeaves(pattern) {
			c.addLoopCaptureBinding(env, state, leaf.Context, leaf.Name)
		}
	} else if value := ctx.GetValueVariable(); value != nil {
		c.addLoopCaptureBinding(env, state, value, textOfLoopVariable(value))
	}

	if counter := ctx.GetCounterVariable(); counter != nil {
		c.addLoopCaptureBinding(env, state, counter, textOfBindingIdentifier(counter))
	}

	if ctx.ForExpressionSource() == nil && ctx.Expression() != nil {
		c.collectNodeUsage(ctx.Expression(), env, state)
	}

	for _, body := range ctx.AllForExpressionBody() {
		c.collectForExpressionBody(body, env, state)
	}

	if ret := ctx.ReturnExpression(); ret != nil {
		c.collectReturnValue(ret.ReturnValue(), env, state)

		return
	}

	if terminal := ctx.ForExpressionReturn(); terminal != nil {
		if ret := terminal.ReturnExpression(); ret != nil {
			c.collectReturnValue(ret.ReturnValue(), env, state)
		} else if nested := terminal.ForExpression(); nested != nil {
			c.collectForExpression(nested, env, state)
		}
	}
}

func (c *CaptureAnalyzer) collectReturnValue(
	ctx fql.IReturnValueContext,
	env *udfCaptureEnv,
	state *udfCaptureState,
) {
	if c == nil || ctx == nil || env == nil || state == nil {
		return
	}

	if expr := ctx.Expression(); expr != nil {
		c.collectNodeUsage(expr, env, state)

		return
	}

	if loop := ctx.ForExpression(); loop != nil {
		c.collectForExpression(loop, env, state)
	}
}

func (c *CaptureAnalyzer) collectForExpressionBody(
	ctx fql.IForExpressionBodyContext,
	env *udfCaptureEnv,
	state *udfCaptureState,
) {
	if c == nil || ctx == nil || env == nil || state == nil {
		return
	}

	if stmt := ctx.ForExpressionStatement(); stmt != nil {
		if decl := stmt.VariableDeclaration(); decl != nil {
			c.collectNodeUsage(decl.Expression(), env, state)
			c.addOwnedDeclarationCaptureBindings(env, state, decl)

			return
		}

		if loop := stmt.ForExpression(); loop != nil {
			c.collectForExpression(loop, env, state)

			return
		}

		c.collectNodeUsage(stmt, env, state)

		return
	}

	if clause := ctx.ForExpressionClause(); clause != nil {
		c.collectNodeUsage(clause, env, state)

		if collect := clause.CollectClause(); collect != nil {
			c.addCollectCaptureBindings(env, state, collect)
		}
	}
}

func (c *CaptureAnalyzer) addDeclarationCaptureBindings(env *udfCaptureEnv, decl fql.IVariableDeclarationContext) {
	if decl == nil {
		return
	}

	if decl.StructuredBindingPattern() != nil {
		for _, binding := range c.bindings.captureBindingsForDestructuringDeclaration(decl) {
			env.addBinding(binding)
		}

		return
	}

	binding := c.bindings.captureBindingForDeclaration(decl)
	if binding.Name != "" {
		env.addBinding(binding)
	}
}

func (c *CaptureAnalyzer) addOwnedDeclarationCaptureBindings(
	env *udfCaptureEnv,
	state *udfCaptureState,
	decl fql.IVariableDeclarationContext,
) {
	if decl == nil {
		return
	}

	if decl.StructuredBindingPattern() != nil {
		for _, binding := range c.bindings.captureBindingsForDestructuringDeclaration(decl) {
			env.addBinding(binding)
			state.owned[binding.ID] = binding
		}

		return
	}

	binding := c.bindings.captureBindingForDeclaration(decl)
	if binding.Name != "" {
		env.addBinding(binding)
		state.owned[binding.ID] = binding
	}
}

func (c *CaptureAnalyzer) addLoopCaptureBinding(env *udfCaptureEnv, state *udfCaptureState, node any, name string) {
	if env == nil || state == nil || name == "" || name == core.IgnorePseudoVariable {
		return
	}

	rule, ok := node.(antlr.ParserRuleContext)
	if !ok {
		return
	}

	binding := captureBindingInfo{
		ID:   bindingIDFromRule(rule),
		Name: name,
		Decl: rule,
	}
	env.addBinding(binding)
	state.owned[binding.ID] = binding
}

func (c *CaptureAnalyzer) addCollectCaptureBindings(env *udfCaptureEnv, state *udfCaptureState, ctx fql.ICollectClauseContext) {
	if c == nil || env == nil || state == nil || ctx == nil {
		return
	}

	if grouping := ctx.CollectGrouping(); grouping != nil {
		for _, selector := range grouping.AllCollectSelector() {
			c.addLoopCaptureBinding(env, state, selector.BindingIdentifier(), textOfBindingIdentifier(selector.BindingIdentifier()))
		}
	}

	if aggregator := ctx.CollectAggregator(); aggregator != nil {
		for _, selector := range aggregator.AllCollectAggregateSelector() {
			c.addLoopCaptureBinding(env, state, selector.BindingIdentifier(), textOfBindingIdentifier(selector.BindingIdentifier()))
		}
	}

	if projection := ctx.CollectGroupProjection(); projection != nil {
		if selector := projection.CollectSelector(); selector != nil {
			c.addLoopCaptureBinding(env, state, selector.BindingIdentifier(), textOfBindingIdentifier(selector.BindingIdentifier()))
		} else if id := projection.BindingIdentifier(); id != nil {
			c.addLoopCaptureBinding(env, state, id, textOfBindingIdentifier(id))
		}
	}

	if counter := ctx.CollectCounter(); counter != nil && counter.BindingIdentifier() != nil {
		id := counter.BindingIdentifier()
		c.addLoopCaptureBinding(env, state, id, textOfBindingIdentifier(id))
	}
}

func (c *CaptureAnalyzer) collectNodeUsage(
	node antlr.Tree,
	env *udfCaptureEnv,
	state *udfCaptureState,
) {
	if c == nil || node == nil || env == nil || state == nil {
		return
	}

	switch typed := node.(type) {
	case *fql.ForExpressionContext:
		c.collectForExpression(typed, env, state)

		return
	case *fql.VariableContext:
		c.collectVariable(typed, env, state)
	case *fql.AssignmentStatementContext:
		c.collectAssignment(typed, env, state)
	}

	for childIdx := 0; childIdx < node.GetChildCount(); childIdx++ {
		c.collectNodeUsage(node.GetChild(childIdx), env, state)
	}
}

func (c *CaptureAnalyzer) collectVariable(
	ctx *fql.VariableContext,
	env *udfCaptureEnv,
	state *udfCaptureState,
) {
	if c == nil || ctx == nil || env == nil || state == nil {
		return
	}

	name, _ := variableName(ctx)
	if name == "" || env.currentHas(name) {
		return
	}

	binding, ok := env.resolveBinding(name)
	if !ok {
		return
	}

	if _, owned := state.owned[binding.ID]; owned {
		return
	}

	addUDFCapture(state.captures, &state.order, core.UDFCapture{
		ID:      binding.ID,
		Name:    binding.Name,
		Storage: core.BindingStorageValue,
		Visible: true,
	})
}

func (c *CaptureAnalyzer) collectAssignment(
	stmt *fql.AssignmentStatementContext,
	env *udfCaptureEnv,
	state *udfCaptureState,
) {
	if c == nil || c.ctx == nil || stmt == nil || env == nil || state == nil || stmt.AssignmentTarget() == nil {
		return
	}

	target, ok := newAssignmentTarget(stmt.AssignmentTarget())
	if !ok {
		return
	}

	name := target.Root
	if name == "" || env.currentHas(name) {
		return
	}

	binding, ok := env.resolveBinding(name)
	if !ok {
		return
	}

	if _, owned := state.owned[binding.ID]; owned {
		return
	}

	if len(target.Segments) > 0 {
		addUDFCapture(state.captures, &state.order, core.UDFCapture{
			ID:      binding.ID,
			Name:    binding.Name,
			Storage: core.BindingStorageValue,
			Visible: true,
		})

		return
	}

	storage := core.BindingStorageValue

	if binding.Mutable {
		storage = core.BindingStorageCell

		if binding.Decl != nil {
			// Storage affects the binding type facts used during lowering and
			// must be decided before selecting bodies for emission.
			c.bindings.PromoteDeclaration(binding.Decl)
		}
	}

	addUDFCapture(state.captures, &state.order, core.UDFCapture{
		ID:      binding.ID,
		Name:    binding.Name,
		Storage: storage,
		Visible: true,
	})
}

func (c *CaptureAnalyzer) collectCallGraph() {
	if c == nil || c.ctx == nil || c.ctx.Program.UDFs == nil || c.calls == nil {
		return
	}

	for _, fn := range c.ctx.Program.UDFs.Functions {
		state := c.states[fn]
		if fn == nil || state == nil || fn.Decl == nil || fn.Decl.FunctionBody() == nil {
			continue
		}

		var calls []*fql.FunctionCallContext
		findFunctionCallRefs(fn.Decl.FunctionBody(), &calls)
		seen := make(map[*core.UDFInfo]struct{})

		for _, call := range calls {
			callee, ok := c.calls.ResolveUDFInScope(call, fn.BodyScope)
			if !ok || callee == nil {
				continue
			}

			if _, ok := seen[callee]; ok {
				continue
			}

			seen[callee] = struct{}{}
			state.callees = append(state.callees, callee)
		}
	}
}

// selectExecutableFunctions marks which declarations contribute executable code.
// The same lexical call edges still participate in validation for every body.
func (c *CaptureAnalyzer) selectExecutableFunctions(body *fql.BodyContext) {
	table := c.ctx.Program.UDFs
	if len(table.Functions) == 0 {
		return
	}

	var calls []*fql.FunctionCallContext
	findFunctionCallRefs(body, &calls)
	reachable := make(map[*core.UDFInfo]struct{})
	var pending []*core.UDFInfo

	for _, call := range calls {
		if fn, ok := c.calls.ResolveUDFInScope(call, table.GlobalScope); ok {
			pending = append(pending, fn)
		}
	}

	for len(pending) > 0 {
		last := len(pending) - 1
		fn := pending[last]
		pending = pending[:last]
		if _, seen := reachable[fn]; seen {
			continue
		}

		reachable[fn] = struct{}{}
		if state := c.states[fn]; state != nil {
			pending = append(pending, state.callees...)
		}
	}

	var nextID bytecode.FunctionID
	for _, fn := range table.Functions {
		if _, ok := reachable[fn]; ok {
			fn.ID = nextID
			nextID++
		} else {
			fn.ID = bytecode.NoFunction
		}
	}
}

// propagateCallCaptures computes the transitive closure of captures required at
// UDF call sites. Forwarded captures remain tied to their lexical binding ID.
func (c *CaptureAnalyzer) propagateCallCaptures() {
	if c == nil || c.ctx == nil || c.ctx.Program.UDFs == nil {
		return
	}

	for {
		changed := false

		for _, fn := range c.ctx.Program.UDFs.Functions {
			state := c.states[fn]
			if state == nil {
				continue
			}

			for _, callee := range state.callees {
				calleeState := c.states[callee]
				if calleeState == nil {
					continue
				}

				for _, id := range calleeState.order {
					capture, ok := calleeState.captures[id]
					if !ok {
						continue
					}

					if _, ok := state.owned[id]; ok {
						continue
					}

					if _, ok := state.outer[id]; !ok {
						continue
					}

					capture.Visible = false

					if addUDFCapture(state.captures, &state.order, capture) {
						changed = true
					}
				}
			}
		}

		if !changed {
			return
		}
	}
}

func (c *CaptureAnalyzer) publishCaptures() {
	if c == nil || c.ctx == nil || c.ctx.Program.UDFs == nil {
		return
	}

	for _, fn := range c.ctx.Program.UDFs.Functions {
		state := c.states[fn]
		if fn == nil || state == nil {
			continue
		}

		fn.Captures = orderedUDFCaptures(state.captures, state.order)
	}
}
