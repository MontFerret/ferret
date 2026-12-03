package compiler

import (
	"errors"
	"reflect"
	"strings"
	"sync"
	"testing"
	"unicode/utf8"

	diagnosticspkg "github.com/MontFerret/ferret/v2/pkg/diagnostics"
	"github.com/MontFerret/ferret/v2/pkg/source"
)

func TestAnalyzeRecordsPublicSemanticsAndExactSpans(t *testing.T) {
	query := `USE WEB::HTML AS html
LET outer = 1
FUNC add(p) => outer + p
LET value = add(@input)
RETURN [LENGTH([value]), html::PARSE("<p/>")]`

	analysis, err := mustNewCompiler(t).Analyze(source.New("analysis.fql", query))
	if err != nil {
		t.Fatal(err)
	}

	outer := requireAnalysisSymbol(t, analysis, "outer", SymbolKindBinding)
	assertAnalysisSpanText(t, query, outer.DeclarationSpan, "LET outer = 1")
	assertAnalysisSpanText(t, query, outer.SelectionSpan, "outer")
	if outer.Type != ValueTypeInteger {
		t.Fatalf("outer type = %v, want integer", outer.Type)
	}

	value := requireAnalysisSymbol(t, analysis, "value", SymbolKindBinding)
	assertAnalysisSpanText(t, query, value.DeclarationSpan, "LET value = add(@input)")
	assertAnalysisSpanText(t, query, value.SelectionSpan, "value")

	add := requireAnalysisSymbol(t, analysis, "add", SymbolKindUDF)
	assertAnalysisSpanText(t, query, add.DeclarationSpan, "FUNC add(p) => outer + p")
	assertAnalysisSpanText(t, query, add.SelectionSpan, "add")

	params := analysis.FunctionParameters(add.ID)
	if len(params) != 1 || params[0].Name != "p" || params[0].Kind != SymbolKindFunctionParameter {
		t.Fatalf("parameters = %+v, want p", params)
	}
	assertAnalysisSpanText(t, query, params[0].SelectionSpan, "p")

	bind := requireAnalysisSymbol(t, analysis, "input", SymbolKindBindParameter)
	if bind.HasDeclaration || bind.DeclarationSpan != (source.Span{}) || bind.SelectionSpan != (source.Span{}) {
		t.Fatalf("bind parameter has fabricated declaration: %+v", bind)
	}
	bindRefs := analysis.ReferencesTo(bind.ID)
	if len(bindRefs) != 1 {
		t.Fatalf("bind parameter references = %+v", bindRefs)
	}
	assertAnalysisSpanText(t, query, bindRefs[0].Span, "@input")

	alias := requireAnalysisSymbol(t, analysis, "html", SymbolKindNamespaceAlias)
	assertAnalysisSpanText(t, query, alias.SelectionSpan, "html")
	aliasRefs := analysis.ReferencesTo(alias.ID)
	if len(aliasRefs) != 1 {
		t.Fatalf("alias references = %+v", aliasRefs)
	}
	assertAnalysisSpanText(t, query, aliasRefs[0].Span, "html")

	calls := analysis.Calls()
	if len(calls) != 3 {
		t.Fatalf("calls = %+v, want 3", calls)
	}

	udfCall := requireAnalysisCall(t, calls, "add")
	if udfCall.Kind != CallKindUDF || udfCall.Target != add.ID || udfCall.Identity != "" || udfCall.ResultType != ValueTypeAny {
		t.Fatalf("UDF call = %+v", udfCall)
	}
	assertAnalysisSpanText(t, query, udfCall.Span, "add(@input)")
	assertAnalysisSpanText(t, query, udfCall.CalleeSpan, "add")
	if len(udfCall.ArgumentSpans) != 1 {
		t.Fatalf("UDF arguments = %+v", udfCall.ArgumentSpans)
	}
	assertAnalysisSpanText(t, query, udfCall.ArgumentSpans[0], "@input")

	builtinCall := requireAnalysisCall(t, calls, "LENGTH")
	if builtinCall.Kind != CallKindBuiltin || builtinCall.Target != 0 || builtinCall.Identity != "length" {
		t.Fatalf("builtin call = %+v", builtinCall)
	}
	assertAnalysisSpanText(t, query, builtinCall.CalleeSpan, "LENGTH")

	hostCall := requireAnalysisCall(t, calls, "WEB::HTML::PARSE")
	if hostCall.Kind != CallKindHost || hostCall.Target != 0 || hostCall.Identity != "web::html::parse" || hostCall.ResultType != ValueTypeAny {
		t.Fatalf("host call = %+v", hostCall)
	}
	assertAnalysisSpanText(t, query, hostCall.CalleeSpan, "html::PARSE")

	valueAt, ok := analysis.SymbolAt(strings.LastIndex(query, "value"))
	if !ok || valueAt.ID != value.ID {
		t.Fatalf("SymbolAt(value) = %+v, %t", valueAt, ok)
	}

	callAt, ok := analysis.CallAt(strings.Index(query, "<p/>"))
	if !ok || callAt.Identity != "web::html::parse" {
		t.Fatalf("CallAt(<p/>) = %+v, %t", callAt, ok)
	}

	fact, ok := analysis.TypeAt(strings.LastIndex(query, "[value]"))
	if !ok || fact.Type != ValueTypeArray {
		t.Fatalf("TypeAt([value]) = %+v, %t", fact, ok)
	}
}

func TestAnalyzeRecordsNestedReturnlessLoopSemantics(t *testing.T) {
	query := `LET items = [1]
FOR outer IN items {
  FOR inner IN [outer] {
    LET copy = inner
  }
  LET after = outer
}`

	analysis, err := mustNewCompiler(t).Analyze(source.NewAnonymous(query))
	if err != nil {
		t.Fatal(err)
	}

	outer := requireAnalysisSymbol(t, analysis, "outer", SymbolKindLoopBinding)
	inner := requireAnalysisSymbol(t, analysis, "inner", SymbolKindLoopBinding)
	copy := requireAnalysisSymbol(t, analysis, "copy", SymbolKindBinding)
	after := requireAnalysisSymbol(t, analysis, "after", SymbolKindBinding)

	assertAnalysisSpanText(t, query, outer.SelectionSpan, "outer")
	assertAnalysisSpanText(t, query, inner.SelectionSpan, "inner")
	assertAnalysisSpanText(t, query, copy.SelectionSpan, "copy")
	assertAnalysisSpanText(t, query, after.SelectionSpan, "after")

	if got, want := len(analysis.ReferencesTo(outer.ID)), 2; got != want {
		t.Fatalf("outer references = %d, want %d", got, want)
	}

	if got, want := len(analysis.ReferencesTo(inner.ID)), 1; got != want {
		t.Fatalf("inner references = %d, want %d", got, want)
	}
}

func TestAnalysisCallAtUsesNarrowestEnclosingCall(t *testing.T) {
	query := `LET value = 1
RETURN OUTER(INNER(value))`

	analysis, err := mustNewCompiler(t).Analyze(source.NewAnonymous(query))
	if err != nil {
		t.Fatal(err)
	}

	outer := requireAnalysisCall(t, analysis.Calls(), "OUTER")
	inner := requireAnalysisCall(t, analysis.Calls(), "INNER")

	call, ok := analysis.CallAt(outer.CalleeSpan.Start)
	if !ok || call.Name != "OUTER" {
		t.Fatalf("CallAt(OUTER) = %+v, %t", call, ok)
	}

	call, ok = analysis.CallAt(inner.CalleeSpan.Start)
	if !ok || call.Name != "INNER" {
		t.Fatalf("CallAt(INNER) = %+v, %t", call, ok)
	}

	argumentOffset := strings.LastIndex(query, "value")
	call, ok = analysis.CallAt(argumentOffset)
	if !ok || call.Name != "INNER" {
		t.Fatalf("CallAt(inner argument) = %+v, %t", call, ok)
	}
	if spanContains(inner.CalleeSpan, argumentOffset) {
		t.Fatal("inner argument unexpectedly falls within Call.CalleeSpan")
	}

	call, ok = analysis.CallAt(inner.Span.End)
	if !ok || call.Name != "OUTER" {
		t.Fatalf("CallAt(inner end) = %+v, %t, want enclosing OUTER call", call, ok)
	}

	if _, ok := analysis.CallAt(outer.Span.End); ok {
		t.Fatal("CallAt matched the half-open end of the outer call")
	}
}

func TestAnalysisReferenceAtBasicAndUTF8ByteOffsets(t *testing.T) {
	query := `LET prefix = "é"
LET value = 42
RETURN value`

	analysis, err := mustNewCompiler(t).Analyze(source.NewAnonymous(query))
	if err != nil {
		t.Fatal(err)
	}

	value := requireAnalysisSymbol(t, analysis, "value", SymbolKindBinding)
	declarationOffset := strings.Index(query, "value")
	if _, ok := analysis.ReferenceAt(declarationOffset); ok {
		t.Fatal("ReferenceAt matched a declaration selection")
	}

	useOffset := strings.LastIndex(query, "value")
	if useOffset == utf8.RuneCountInString(query[:useOffset]) {
		t.Fatal("test source does not distinguish byte and rune offsets")
	}

	reference, ok := analysis.ReferenceAt(useOffset)
	if !ok || reference.Symbol != value.ID || reference.Span.Start != useOffset {
		t.Fatalf("ReferenceAt(value) = %+v, %t", reference, ok)
	}

	if _, ok := analysis.ReferenceAt(reference.Span.End); ok {
		t.Fatal("ReferenceAt matched the half-open end of a reference")
	}
}

func TestAnalysisReferenceAtPreservesLexicalIdentity(t *testing.T) {
	query := `LET shared = 1
FUNC outer(param) {
  LET shared = param
  FUNC inner() => shared
  RETURN inner()
}
RETURN [outer(shared), shared]`

	analysis, err := mustNewCompiler(t).Analyze(source.NewAnonymous(query))
	if err != nil {
		t.Fatal(err)
	}

	shared := analysisSymbolsNamed(analysis.Symbols(), "shared", SymbolKindBinding)
	if len(shared) != 2 {
		t.Fatalf("shared symbols = %+v, want outer and shadowing declarations", shared)
	}

	outerShared := shared[0]
	innerShared := shared[1]
	param := requireAnalysisSymbol(t, analysis, "param", SymbolKindFunctionParameter)
	inner := requireAnalysisSymbol(t, analysis, "inner", SymbolKindUDF)

	paramUse := strings.Index(query, "shared = param") + len("shared = ")
	assertAnalysisReferenceSymbol(t, analysis, paramUse, param.ID)

	capturedUse := strings.Index(query, "=> shared") + len("=> ")
	assertAnalysisReferenceSymbol(t, analysis, capturedUse, innerShared.ID)

	udfCall := strings.LastIndex(query, "inner()")
	assertAnalysisReferenceSymbol(t, analysis, udfCall, inner.ID)

	outerUse := strings.Index(query, "outer(shared)") + len("outer(")
	assertAnalysisReferenceSymbol(t, analysis, outerUse, outerShared.ID)
}

func TestAnalysisReferenceAtUsesNarrowestValidSpan(t *testing.T) {
	analysis := newAnalysis(analysisData{
		references: []Reference{
			{Symbol: 1, Span: source.Span{Start: 1, End: 8}},
			{Symbol: 2, Span: source.Span{Start: 3, End: 6}},
			{Symbol: 3, Span: source.Span{}},
		},
		sourceLength: 8,
	})

	reference, ok := analysis.ReferenceAt(1)
	if !ok || reference.Symbol != 1 {
		t.Fatalf("ReferenceAt(first byte) = %+v, %t", reference, ok)
	}

	reference, ok = analysis.ReferenceAt(3)
	if !ok || reference.Symbol != 2 {
		t.Fatalf("ReferenceAt(overlap) = %+v, %t", reference, ok)
	}

	if _, ok := analysis.ReferenceAt(0); ok {
		t.Fatal("ReferenceAt matched a zero-length synthetic span")
	}

	if _, ok := analysis.ReferenceAt(8); ok {
		t.Fatal("ReferenceAt matched the half-open end of the widest reference")
	}
}

func TestAnalyzeVisibilityShadowingAndBindingKinds(t *testing.T) {
	query := `VAR x = 0
LET {left, nested: [right]} = {left: 1, nested: [2]}
FUNC inspect(x) {
  RETURN FOR item, index IN [x]
    COLLECT group = item WITH COUNT INTO count
    RETURN MATCH group { bound => [x, group, count, bound], _ => [] }
}
RETURN inspect(x)`

	analysis, err := mustNewCompiler(t).Analyze(source.NewAnonymous(query))
	if err != nil {
		t.Fatal(err)
	}

	requireAnalysisSymbol(t, analysis, "left", SymbolKindBinding)
	requireAnalysisSymbol(t, analysis, "right", SymbolKindBinding)
	item := requireAnalysisSymbol(t, analysis, "item", SymbolKindLoopBinding)
	index := requireAnalysisSymbol(t, analysis, "index", SymbolKindLoopBinding)
	group := requireAnalysisSymbol(t, analysis, "group", SymbolKindCollectBinding)
	count := requireAnalysisSymbol(t, analysis, "count", SymbolKindCollectBinding)
	bound := requireAnalysisSymbol(t, analysis, "bound", SymbolKindMatchBinding)

	sourcePos := strings.Index(query, "[x]") + 1
	if hasAnalysisSymbol(analysis.VisibleSymbols(sourcePos), item.ID) {
		t.Fatalf("loop binding visible in its input expression: %+v", analysis.VisibleSymbols(sourcePos))
	}

	collectExprPos := strings.Index(query, "group = item") + len("group = ")
	visibleAtCollect := analysis.VisibleSymbols(collectExprPos)
	if !hasAnalysisSymbol(visibleAtCollect, item.ID) || hasAnalysisSymbol(visibleAtCollect, group.ID) || hasAnalysisSymbol(visibleAtCollect, count.ID) {
		t.Fatalf("unexpected COLLECT visibility: %+v", visibleAtCollect)
	}
	midCollectPos := strings.Index(query, "WITH COUNT")
	if visible := analysis.VisibleSymbols(midCollectPos); hasAnalysisSymbol(visible, group.ID) || hasAnalysisSymbol(visible, count.ID) {
		t.Fatalf("COLLECT bindings visible before clause end: %+v", visible)
	}

	boundary := strings.Index(query, "INTO count") + len("INTO count")
	for _, offset := range []int{boundary - 1, boundary} {
		visible := analysis.VisibleSymbols(offset)
		row := offset < boundary
		if hasAnalysisSymbol(visible, item.ID) != row || hasAnalysisSymbol(visible, index.ID) != row || hasAnalysisSymbol(visible, group.ID) == row || hasAnalysisSymbol(visible, count.ID) == row {
			t.Fatalf("visible symbols at byte %d = %+v", offset, visible)
		}
	}
	assertAnalysisReferenceSymbol(t, analysis, collectExprPos, item.ID)
	matchPos := strings.Index(query, "MATCH group") + len("MATCH ")
	visibleAtMatch := analysis.VisibleSymbols(matchPos)
	if !hasAnalysisSymbol(visibleAtMatch, group.ID) || !hasAnalysisSymbol(visibleAtMatch, count.ID) || hasAnalysisSymbol(visibleAtMatch, bound.ID) {
		t.Fatalf("unexpected post-COLLECT visibility: %+v", visibleAtMatch)
	}

	boundResultPos := strings.Index(query, "[x, group, count, bound]")
	if !hasAnalysisSymbol(analysis.VisibleSymbols(boundResultPos), bound.ID) {
		t.Fatalf("MATCH binding is not visible in its arm result")
	}

	outerX := analysisSymbolsNamed(analysis.Symbols(), "x", SymbolKindBinding)
	parameterX := analysisSymbolsNamed(analysis.Symbols(), "x", SymbolKindFunctionParameter)
	if len(outerX) != 1 || len(parameterX) != 1 || outerX[0].ID == parameterX[0].ID {
		t.Fatalf("shadowed x symbols = outer %+v, parameter %+v", outerX, parameterX)
	}
	if !outerX[0].Mutable || parameterX[0].Mutable {
		t.Fatalf("mutability = outer %t, parameter %t", outerX[0].Mutable, parameterX[0].Mutable)
	}

	innerXPos := strings.Index(query, "[x]") + 1
	innerX, ok := analysis.SymbolAt(innerXPos)
	if !ok || innerX.ID != parameterX[0].ID {
		t.Fatalf("inner x resolved to %+v, want parameter %+v", innerX, parameterX[0])
	}

	outerXPos := strings.LastIndex(query, "inspect(x)") + len("inspect(")
	resolvedOuter, ok := analysis.SymbolAt(outerXPos)
	if !ok || resolvedOuter.ID != outerX[0].ID {
		t.Fatalf("outer x resolved to %+v, want %+v", resolvedOuter, outerX[0])
	}
}

func TestAnalyzeCapturesResolveOriginalSymbolsAndRejectFalseIdentities(t *testing.T) {
	query := `LET base = 1
FUNC outer(p) {
  LET local = p
  FUNC middle(q) {
    FUNC inner(r) => base + local + p + q + r
    RETURN inner(q)
	  }
	  RETURN middle(local)
	}
RETURN outer(base)`

	analysis, err := mustNewCompiler(t).Analyze(source.NewAnonymous(query))
	if err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name string
		kind SymbolKind
	}{
		{name: "base", kind: SymbolKindBinding},
		{name: "local", kind: SymbolKindBinding},
		{name: "p", kind: SymbolKindFunctionParameter},
		{name: "q", kind: SymbolKindFunctionParameter},
		{name: "r", kind: SymbolKindFunctionParameter},
	} {
		symbols := analysisSymbolsNamed(analysis.Symbols(), tc.name, tc.kind)
		if len(symbols) != 1 {
			t.Fatalf("%s symbols = %+v, want one original declaration", tc.name, symbols)
		}

		if len(analysis.ReferencesTo(symbols[0].ID)) == 0 {
			t.Fatalf("%s has no resolved references", tc.name)
		}
	}

	invalid := `FUNC f() => later
LET later = 1
RETURN [f(), missing]`
	partial, err := mustNewCompiler(t).Analyze(source.NewAnonymous(invalid))
	if err == nil || partial == nil || len(partial.Diagnostics()) == 0 {
		t.Fatalf("Analyze invalid = analysis %v, err %v", partial, err)
	}

	later := requireAnalysisSymbol(t, partial, "later", SymbolKindBinding)
	if refs := partial.ReferencesTo(later.ID); len(refs) != 0 {
		t.Fatalf("use-before-declaration received false identity: %+v", refs)
	}

	for _, reference := range partial.References() {
		assertValidAnalysisSymbolID(t, partial, reference.Symbol)
		if queryTextAt(invalid, reference.Span) == "missing" {
			t.Fatalf("unresolved reference received identity: %+v", reference)
		}
	}
}

func TestAnalyzeNestedLoopsForwardUDFsAndByteOffsets(t *testing.T) {
	query := `LET label = "é"
FUNC first(value) => second(value)
FUNC second(value) => value
RETURN FOR outer IN [[1]]
  RETURN FOR inner IN outer
    RETURN [label, first(inner)]`

	analysis, err := mustNewCompiler(t).Analyze(source.NewAnonymous(query))
	if err != nil {
		t.Fatal(err)
	}

	label := requireAnalysisSymbol(t, analysis, "label", SymbolKindBinding)
	if label.SelectionSpan.Start != strings.Index(query, "label") || label.SelectionSpan.End-label.SelectionSpan.Start != len("label") {
		t.Fatalf("label byte span = %+v", label.SelectionSpan)
	}
	labelReference := analysis.ReferencesTo(label.ID)
	if len(labelReference) != 1 || labelReference[0].Span.Start != strings.LastIndex(query, "label") {
		t.Fatalf("label reference byte span = %+v", labelReference)
	}

	outer := requireAnalysisSymbol(t, analysis, "outer", SymbolKindLoopBinding)
	inner := requireAnalysisSymbol(t, analysis, "inner", SymbolKindLoopBinding)
	innerSource := strings.Index(query, "IN outer") + len("IN ")
	visible := analysis.VisibleSymbols(innerSource)
	if !hasAnalysisSymbol(visible, outer.ID) || hasAnalysisSymbol(visible, inner.ID) {
		t.Fatalf("nested loop source visibility = %+v", visible)
	}

	second := requireAnalysisSymbol(t, analysis, "second", SymbolKindUDF)
	assertAnalysisSpanText(t, query, second.SelectionSpan, "second")
	secondParams := analysis.FunctionParameters(second.ID)
	if len(secondParams) != 1 {
		t.Fatalf("second parameters = %+v", secondParams)
	}
	assertAnalysisSpanText(t, query, secondParams[0].SelectionSpan, "value")
	forward := requireAnalysisCall(t, analysis.Calls(), "second")
	if forward.Kind != CallKindUDF || forward.Target != second.ID {
		t.Fatalf("forward call = %+v, want target %+v", forward, second)
	}
}

func TestAnalyzeRecordsGeneralExpressionStatementsAndGroupedLoopScopes(t *testing.T) {
	const query = `LET outer = 1
outer + 1
FUNC effect() {
  outer + 2
  (FOR item IN [outer] {
    item + outer
  })
}
RETURN effect()`

	analysis, err := mustNewCompiler(t).Analyze(source.NewAnonymous(query))
	if err != nil {
		t.Fatal(err)
	}

	for _, marker := range []string{"outer + 1", "outer + 2", "item + outer"} {
		position := strings.Index(query, marker)
		if position < 0 {
			t.Fatalf("marker %q not found", marker)
		}

		if _, ok := analysis.TypeAt(position); !ok {
			t.Fatalf("analysis has no type fact at %q", marker)
		}
	}

	itemPosition := strings.Index(query, "item + outer")
	item, ok := analysis.SymbolAt(itemPosition)
	if !ok || item.Kind != SymbolKindLoopBinding {
		t.Fatalf("grouped loop item resolved to %+v, %t", item, ok)
	}

	outerPosition := itemPosition + len("item + ")
	outer, ok := analysis.SymbolAt(outerPosition)
	if !ok || outer.Kind != SymbolKindBinding {
		t.Fatalf("grouped loop capture resolved to %+v, %t", outer, ok)
	}
}

func TestAnalyzeVisitsEveryMatchArm(t *testing.T) {
	query := `RETURN MATCH 1 {
  1 => FIRST(),
  2 => SECOND(),
  _ => THIRD(),
}`

	analysis, err := mustNewCompiler(t, WithOptimizationLevel(Full), WithDebugInfo()).Analyze(source.NewAnonymous(query))
	if err != nil {
		t.Fatal(err)
	}

	calls := analysis.Calls()
	for _, name := range []string{"FIRST", "SECOND", "THIRD"} {
		call := requireAnalysisCall(t, calls, name)
		if call.Kind != CallKindHost {
			t.Fatalf("%s call = %+v", name, call)
		}
	}
}

func TestAnalyzePartialResultsEmptySyntaxAndDefensiveCopies(t *testing.T) {
	compiler := mustNewCompiler(t)

	empty, err := compiler.Analyze(source.NewAnonymous(""))
	if err == nil || empty == nil || len(empty.Diagnostics()) != 1 || len(empty.Symbols()) != 0 {
		t.Fatalf("empty analysis = %+v, err %v", empty, err)
	}

	syntax, err := compiler.Analyze(source.NewAnonymous("LET = RETURN"))
	if err == nil || syntax == nil || len(syntax.Diagnostics()) == 0 || len(syntax.Symbols()) != 0 {
		t.Fatalf("syntax analysis = %+v, err %v", syntax, err)
	}

	query := `LET value = @input RETURN HOST(value, 1)`
	analysis, err := compiler.Analyze(source.New("copy.fql", query))
	if err != nil {
		t.Fatal(err)
	}

	symbols := analysis.Symbols()
	symbols[0].Name = "changed"
	if analysis.Symbols()[0].Name == "changed" {
		t.Fatal("Symbols returned mutable backing storage")
	}

	references := analysis.References()
	references[0].Span = source.Span{}
	if analysis.References()[0].Span == (source.Span{}) {
		t.Fatal("References returned mutable backing storage")
	}

	calls := analysis.Calls()
	calls[0].ArgumentSpans[0] = source.Span{}
	if analysis.Calls()[0].ArgumentSpans[0] == (source.Span{}) {
		t.Fatal("Calls returned mutable nested storage")
	}

	facts := analysis.TypeFacts()
	facts[0].Span = source.Span{}
	if analysis.TypeFacts()[0].Span == (source.Span{}) {
		t.Fatal("TypeFacts returned mutable backing storage")
	}

	diagnosticQuery := "LET text = \"é\"\nRETURN missing"
	diagnosticAnalysis, err := compiler.Analyze(source.New("diagnostic.fql", diagnosticQuery))
	if err == nil {
		t.Fatal("expected diagnostic")
	}

	diagnostics := diagnosticAnalysis.Diagnostics()
	assertAnalysisSpanText(t, diagnosticQuery, diagnostics[0].Spans[0].Span, "missing")
	diagnosticErr, ok := err.(*diagnosticspkg.Diagnostic)
	if !ok {
		t.Fatalf("diagnostic error type = %T", err)
	}
	assertAnalysisSpanText(t, diagnosticQuery, diagnosticErr.Spans[0].Span, "missing")
	diagnostics[0].Message = "changed"
	diagnostics[0].Spans[0].Label = "changed"
	if diagnosticAnalysis.Diagnostics()[0].Message == "changed" || diagnosticAnalysis.Diagnostics()[0].Spans[0].Label == "changed" {
		t.Fatal("Diagnostics returned mutable backing storage")
	}
}

func TestAnalyzeIsConcurrentSafeAndOptionIndependent(t *testing.T) {
	query := `LET base = 1
FUNC add(value) => base + value
RETURN add(@value)`
	src := source.NewAnonymous(query)
	shared := mustNewCompiler(t, WithOptimizationLevel(Full), WithDebugInfo())

	want, err := shared.Analyze(src)
	if err != nil {
		t.Fatal(err)
	}

	const workers = 24
	errs := make(chan error, workers)
	var wg sync.WaitGroup

	for range workers {
		wg.Add(1)

		go func() {
			defer wg.Done()

			got, analyzeErr := shared.Analyze(src)
			if analyzeErr != nil {
				errs <- analyzeErr

				return
			}

			if !reflect.DeepEqual(got.Symbols(), want.Symbols()) || !reflect.DeepEqual(got.References(), want.References()) || !reflect.DeepEqual(got.Calls(), want.Calls()) || !reflect.DeepEqual(got.TypeFacts(), want.TypeFacts()) {
				errs <- errors.New("concurrent analysis result mismatch")
			}
		}()
	}

	wg.Wait()
	close(errs)

	for concurrentErr := range errs {
		t.Fatal(concurrentErr)
	}

	none, err := mustNewCompiler(t, WithOptimizationLevel(None)).Analyze(src)
	if err != nil {
		t.Fatal(err)
	}

	if !reflect.DeepEqual(none.Symbols(), want.Symbols()) || !reflect.DeepEqual(none.References(), want.References()) || !reflect.DeepEqual(none.Calls(), want.Calls()) || !reflect.DeepEqual(none.TypeFacts(), want.TypeFacts()) {
		t.Fatal("Analyze depends on compiler optimization or debug options")
	}
}

func TestAnalyzeCollectScopeRestoresEnclosingNameAfterSort(t *testing.T) {
	const query = `VAR x = 1
RETURN FOR row IN [2] {
 SORT row
 LET x = row
 COLLECT g = x
 RETURN [g, x]
}`
	analysis, err := mustNewCompiler(t).Analyze(source.NewAnonymous(query))
	if err != nil {
		t.Fatal(err)
	}

	x := analysisSymbolsNamed(analysis.Symbols(), "x", SymbolKindBinding)
	if len(x) != 2 || x[0].DeclarationSpan.Start >= x[1].DeclarationSpan.Start {
		t.Fatalf("bindings named x = %+v, want enclosing declaration followed by row declaration", x)
	}

	input := strings.Index(query, "g = x") + len("g = ")
	output := strings.Index(query, "g, x") + len("g, ")
	assertAnalysisReferenceSymbol(t, analysis, input, x[1].ID)
	assertAnalysisReferenceSymbol(t, analysis, output, x[0].ID)
	if visible := analysis.VisibleSymbols(output); hasAnalysisSymbol(visible, x[1].ID) || !hasAnalysisSymbol(visible, x[0].ID) {
		t.Fatalf("bindings after COLLECT = %+v", visible)
	}
}

func requireAnalysisSymbol(t *testing.T, analysis *Analysis, name string, kind SymbolKind) Symbol {
	t.Helper()

	symbols := analysisSymbolsNamed(analysis.Symbols(), name, kind)
	if len(symbols) != 1 {
		t.Fatalf("symbols named %q kind %v = %+v, want one", name, kind, symbols)
	}

	return symbols[0]
}

func analysisSymbolsNamed(symbols []Symbol, name string, kind SymbolKind) []Symbol {
	out := make([]Symbol, 0)
	for _, symbol := range symbols {
		if symbol.Name == name && symbol.Kind == kind {
			out = append(out, symbol)
		}
	}

	return out
}

func requireAnalysisCall(t *testing.T, calls []Call, name string) Call {
	t.Helper()

	for _, call := range calls {
		if call.Name == name {
			return call
		}
	}

	t.Fatalf("call %q not found in %+v", name, calls)

	return Call{}
}

func assertAnalysisReferenceSymbol(t *testing.T, analysis *Analysis, offset int, want SymbolID) {
	t.Helper()

	reference, ok := analysis.ReferenceAt(offset)
	if !ok || reference.Symbol != want {
		t.Fatalf("ReferenceAt(%d) = %+v, %t, want symbol %d", offset, reference, ok, want)
	}
}

func assertAnalysisSpanText(t *testing.T, query string, span source.Span, want string) {
	t.Helper()

	if got := queryTextAt(query, span); got != want {
		t.Fatalf("span %+v text = %q, want %q", span, got, want)
	}
}

func queryTextAt(query string, span source.Span) string {
	if span.Start < 0 || span.End < span.Start || span.End > len(query) {
		return ""
	}

	return query[span.Start:span.End]
}

func hasAnalysisSymbol(symbols []Symbol, id SymbolID) bool {
	for _, symbol := range symbols {
		if symbol.ID == id {
			return true
		}
	}

	return false
}

func assertValidAnalysisSymbolID(t *testing.T, analysis *Analysis, id SymbolID) {
	t.Helper()

	for _, symbol := range analysis.Symbols() {
		if symbol.ID == id {
			return
		}
	}

	t.Fatalf("reference has invalid symbol ID %d", id)
}
