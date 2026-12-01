package internal

import (
	"fmt"

	"github.com/antlr4-go/antlr/v4"

	"github.com/MontFerret/ferret/v2/pkg/bytecode"

	"github.com/MontFerret/ferret/v2/pkg/compiler/internal/core"
	parserd "github.com/MontFerret/ferret/v2/pkg/parser/diagnostics"
	"github.com/MontFerret/ferret/v2/pkg/parser/fql"
)

type UDFCatalogBuilder struct {
	ctx *CompilationSession
}

func NewUDFCatalogBuilder(ctx *CompilationSession) *UDFCatalogBuilder {
	return &UDFCatalogBuilder{ctx: ctx}
}

func (c *UDFCatalogBuilder) BuildCatalog(program *fql.ProgramContext) {
	if c == nil || c.ctx == nil {
		return
	}

	table := core.NewUDFTable()
	table.GlobalScope = core.NewUDFScope(nil)

	c.ctx.Program.UDFs = table
	c.ctx.Function.UDFScope = table.GlobalScope

	if c.ctx.Program.Semantics != nil {
		c.ctx.Program.Semantics.RegisterGlobalUDFScope(table.GlobalScope)
	}

	if program == nil || program.Body() == nil {
		return
	}

	body, ok := program.Body().(*fql.BodyContext)
	if !ok {
		return
	}

	top := c.collectScopeFunctionsFromBody(body, table.GlobalScope)
	for _, fn := range top {
		c.collectNestedFunctions(fn)
	}

	c.validateBindingConflicts(body, table.GlobalScope)
}

func (c *UDFCatalogBuilder) collectScopeFunctionsFromBody(body *fql.BodyContext, scope *core.UDFScope) []*core.UDFInfo {
	if c == nil || c.ctx == nil || c.ctx.Program.UDFs == nil || body == nil {
		return nil
	}

	out := make([]*core.UDFInfo, 0)

	for _, stmt := range body.AllBodyStatement() {
		if stmt == nil {
			continue
		}

		if decl := stmt.FunctionDeclaration(); decl != nil {
			if fn := c.registerFunction(scope, decl.(*fql.FunctionDeclarationContext)); fn != nil {
				out = append(out, fn)
			}
		}
	}

	return out
}

func (c *UDFCatalogBuilder) collectNestedFunctions(fn *core.UDFInfo) {
	if c == nil || c.ctx == nil || c.ctx.Program.UDFs == nil || fn == nil || fn.Decl == nil {
		return
	}

	body := fn.Decl.FunctionBody()
	if body == nil {
		return
	}

	out := make([]*core.UDFInfo, 0)

	if block := body.FunctionBlock(); block != nil {
		for _, stmt := range block.AllFunctionStatement() {
			if stmt == nil {
				continue
			}

			if decl := stmt.FunctionDeclaration(); decl != nil {
				if nested := c.registerFunction(fn.BodyScope, decl.(*fql.FunctionDeclarationContext)); nested != nil {
					out = append(out, nested)
				}
			}
		}
	}

	for _, nested := range out {
		c.collectNestedFunctions(nested)
	}
}

func (c *UDFCatalogBuilder) validateBindingConflicts(body *fql.BodyContext, scope *core.UDFScope) {
	if c == nil || c.ctx == nil || body == nil || scope == nil {
		return
	}

	for _, stmt := range body.AllBodyStatement() {
		if stmt == nil {
			continue
		}

		if decl := stmt.VariableDeclaration(); decl != nil {
			c.validateVariableDeclarationConflict(decl, scope)

			continue
		}

		if decl := stmt.FunctionDeclaration(); decl != nil {
			fn, ok := scope.Functions[decl.FunctionName().GetText()]
			if ok {
				c.validateFunctionBindingConflicts(fn)
			}
		}
	}
}

func (c *UDFCatalogBuilder) validateFunctionBindingConflicts(fn *core.UDFInfo) {
	if c == nil || c.ctx == nil || fn == nil || fn.Decl == nil || fn.BodyScope == nil {
		return
	}

	body := fn.Decl.FunctionBody()
	if body == nil {
		return
	}

	block := body.FunctionBlock()
	if block == nil {
		return
	}

	for _, stmt := range block.AllFunctionStatement() {
		if stmt == nil {
			continue
		}

		if decl := stmt.VariableDeclaration(); decl != nil {
			c.validateVariableDeclarationConflict(decl, fn.BodyScope)

			continue
		}

		if decl := stmt.FunctionDeclaration(); decl != nil {
			nested, ok := fn.BodyScope.Functions[decl.FunctionName().GetText()]
			if ok {
				c.validateFunctionBindingConflicts(nested)
			}
		}
	}
}

func (c *UDFCatalogBuilder) validateVariableDeclarationConflict(decl fql.IVariableDeclarationContext, scope *core.UDFScope) {
	if c == nil || c.ctx == nil || decl == nil || scope == nil {
		return
	}

	if decl.StructuredBindingPattern() != nil {
		for _, leaf := range declarationBindingPatternLeaves(decl) {
			if _, exists := scope.Functions[leaf.Name]; !exists {
				continue
			}

			c.ctx.Program.Errors.Add(c.ctx.Program.Errors.Create(
				parserd.NameError,
				leaf.Context,
				fmt.Sprintf("Variable '%s' is already defined", leaf.Name),
			))
		}

		return
	}

	name := bindingDeclarationName(decl)
	if name == "" {
		return
	}

	if _, exists := scope.Functions[name]; !exists {
		return
	}

	c.ctx.Program.Errors.Add(c.ctx.Program.Errors.Create(
		parserd.NameError,
		decl.(antlr.ParserRuleContext),
		fmt.Sprintf("Variable '%s' is already defined", name),
	))
}

func (c *UDFCatalogBuilder) registerFunction(scope *core.UDFScope, decl *fql.FunctionDeclarationContext) *core.UDFInfo {
	if c == nil || c.ctx == nil || c.ctx.Program.UDFs == nil || scope == nil || decl == nil {
		return nil
	}

	displayName := decl.FunctionName().GetText()
	name := displayName

	if _, exists := scope.Functions[name]; exists {
		c.ctx.Program.Errors.Add(c.ctx.Program.Errors.Create(parserd.NameError, decl, fmt.Sprintf("Function '%s' is already defined", displayName)))

		return nil
	}

	fn := &core.UDFInfo{
		ID:          bytecode.FunctionID(len(c.ctx.Program.UDFs.Functions)),
		Name:        name,
		DisplayName: displayName,
		Params:      c.collectFunctionParams(decl),
		Decl:        decl,
		Scope:       scope,
		BodyScope:   core.NewUDFScope(scope),
	}

	scope.Functions[name] = fn
	c.ctx.Program.UDFs.Functions = append(c.ctx.Program.UDFs.Functions, fn)

	if c.ctx.Program.Semantics != nil {
		c.ctx.Program.Semantics.RecordUserFunction(fn)
	}

	return fn
}

func (c *UDFCatalogBuilder) collectFunctionParams(decl *fql.FunctionDeclarationContext) []core.UDFParam {
	if c == nil || c.ctx == nil || decl == nil {
		return nil
	}

	params := make([]core.UDFParam, 0)
	seen := make(map[string]struct{})

	list := decl.FunctionParameterList()
	if list == nil {
		return params
	}

	for _, param := range list.AllFunctionParameter() {
		if param == nil || param.BindingIdentifier() == nil {
			continue
		}

		name := textOfBindingIdentifier(param.BindingIdentifier())
		if _, exists := seen[name]; exists {
			c.ctx.Program.Errors.Add(c.ctx.Program.Errors.Create(parserd.NameError, param.(antlr.ParserRuleContext), fmt.Sprintf("Parameter '%s' is already defined", name)))
			continue
		}

		seen[name] = struct{}{}
		params = append(params, core.UDFParam{
			ID:   bindingIDFromRule(param.(antlr.ParserRuleContext)),
			Name: name,
		})
	}

	return params
}
