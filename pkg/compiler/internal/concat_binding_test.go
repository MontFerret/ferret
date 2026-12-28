package internal

import (
	"strings"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/compiler/internal/core"
	"github.com/MontFerret/ferret/v2/pkg/compiler/internal/optimization"
	"github.com/MontFerret/ferret/v2/pkg/parser"
	"github.com/MontFerret/ferret/v2/pkg/parser/diagnostics"
	"github.com/MontFerret/ferret/v2/pkg/source"
)

// TestConcatInferenceFollowsBinding revisits one operator node. Parsing each
// occurrence separately would miss a stale type attached to the first node.
func TestConcatInferenceFollowsBinding(t *testing.T) {
	t.Run("short", func(t *testing.T) {
		checkConcatBinding(t, "x + 1")
	})
	t.Run("long", func(t *testing.T) {
		checkConcatBinding(t, "x"+strings.Repeat(" + 1", 40))
	})
}

func TestConcatTypeCacheReuse(t *testing.T) {
	src := source.NewAnonymous("x + 1")
	atom := parser.New(src.Content()).Expression().Predicate().ExpressionAtom()
	session := NewCompilationSession(src, diagnostics.NewErrorHandler(src, 10), optimization.Full)
	facts := NewTypeFacts(session)
	parent := session.Function

	check := func(step string, facts *TypeFacts, want core.ValueType) {
		t.Helper()

		if got := inferConcatAtomType(session, facts, atom); got != want {
			t.Fatalf("%s: inferred type %v, want %v", step, got, want)
		}
	}

	if _, ok := parent.Symbols.DeclareLocal("x", core.TypeString); !ok {
		t.Fatal("declare parent x")
	}

	check("uncached", nil, core.TypeString)
	if parent.concatTypes != nil {
		t.Fatal("uncached inference allocated a cache")
	}

	check("initial inference", facts, core.TypeString)
	fact, ok := parent.concatTypes[atom]
	if !ok {
		t.Fatal("operator type was not cached")
	}

	// Mark the entry so a hit is distinguishable from recomputation.
	fact.typ = core.TypeDuration
	parent.concatTypes[atom] = fact
	check("bypass existing entry", nil, core.TypeString)
	check("cache hit", facts, core.TypeDuration)

	output := newLoweringOutput(core.NewPositionOnlyEmitter())
	fork := parent.fork(output)
	if fork.concatTypes != nil {
		t.Fatal("fork inherited the parent's cache")
	}

	session.withLoweringState(output, fork, func() {
		check("fork", facts, core.TypeString)
	})
	check("parent after fork", facts, core.TypeDuration)

	binding, ok := parent.Symbols.ResolveBinding("x")
	if !ok {
		t.Fatal("resolve parent x")
	}

	parent.Symbols.SetBindingType(binding, core.TypeInt)
	check("after retyping", facts, core.TypeInt)
}

func checkConcatBinding(t *testing.T, expression string) {
	t.Helper()

	src := source.NewAnonymous("x = 7 RETURN " + expression)
	body := parser.New(src.Content()).Program().Body()
	expr := body.BodyExpression().ReturnExpression().ReturnValue().Expression()
	atom := expr.Predicate().ExpressionAtom()
	handler := diagnostics.NewErrorHandler(src, 10)
	session := NewCompilationSession(src, handler, optimization.Full)
	front := NewCompilationFrontend(session)
	outer := session.Function

	check := func(step string, want core.ValueType) {
		t.Helper()

		if got := inferConcatAtomType(session, front.TypeFacts, atom); got != want {
			t.Fatalf("%s: inferred type %v, want %v", step, got, want)
		}
	}

	if _, ok := outer.Symbols.DeclareGlobalWithOptions("x", core.TypeString, core.BindingOptions{Mutable: true}); !ok {
		t.Fatal("declare outer x")
	}

	check("outer", core.TypeString)

	// Both functions have declared exactly one name.
	inner := NewFunctionContext(session.Program.Constants)
	if _, ok := inner.Symbols.DeclareLocal("x", core.TypeInt); !ok {
		t.Fatal("declare inner x")
	}

	if inner.Symbols.Revision() != outer.Symbols.Revision() {
		t.Fatal("expected distinct functions at the same binding revision")
	}

	session.withLoweringState(session.Program.loweringOutput, inner, func() {
		check("other function", core.TypeInt)
	})
	check("outer restored", core.TypeString)

	// The compiler checks omitted non-scalar MATCH arms in a fork.
	// Its first assignment can reach the outer declaration's revision.
	output := newLoweringOutput(core.NewPositionOnlyEmitter())
	session.withLoweringState(output, outer.fork(output), func() {
		front.Bindings.CompileAssignmentStatement(body.BodyStatement(0).AssignmentStatement())
		if handler.HasErrors() {
			t.Fatal(handler.Unwrap())
		}

		check("isolated assignment", core.TypeInt)
	})
	check("outer after fork", core.TypeString)

	front.Bindings.CompileAssignmentStatement(body.BodyStatement(0).AssignmentStatement())
	if handler.HasErrors() {
		t.Fatal(handler.Unwrap())
	}

	check("assignment", core.TypeInt)

	outer.Symbols.EnterScope()
	check("before shadowing", core.TypeInt)

	if _, ok := outer.Symbols.DeclareLocal("x", core.TypeString); !ok {
		t.Fatal("declare row x")
	}

	check("row shadows outer", core.TypeString)
	outer.Symbols.ReplaceRowScope()
	check("row replaced", core.TypeInt)

	if _, ok := outer.Symbols.DeclareLocal("x", core.TypeString); !ok {
		t.Fatal("declare replacement x")
	}

	check("replacement shadows outer", core.TypeString)
	outer.Symbols.ExitScope()
	check("scope exited", core.TypeInt)
}
