package ferret_test

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"

	"github.com/MontFerret/api"
	apidiagnostics "github.com/MontFerret/api/diagnostics"

	"github.com/MontFerret/ferret/v2"
	"github.com/MontFerret/ferret/v2/pkg/compiler"
	"github.com/MontFerret/ferret/v2/pkg/diagnostics"
	"github.com/MontFerret/ferret/v2/pkg/formatter"
	"github.com/MontFerret/ferret/v2/uapi"
)

const (
	lexicalOutputChild = "FERRET_LEXICAL_OUTPUT_CHILD"
	incompleteEscape   = "Incomplete escape sequence in template literal"
)

// Malformed input is reported through the returned diagnostics. Neither
// failing nor successful operations write to the process's standard error.
// The checks run in a child process because ANTLR writes to os.Stderr.
func TestPublicOperationsReportLexicalFailuresWithoutOutput(t *testing.T) {
	if os.Getenv(lexicalOutputChild) != "" {
		checkLexicalFailureReports(t)
		fmt.Println("checked public operations")

		return
	}

	cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestPublicOperationsReportLexicalFailuresWithoutOutput$", "-test.count=1")
	cmd.Env = append(os.Environ(), lexicalOutputChild+"=1", "GOCOVERDIR="+t.TempDir())
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("child: %v\n%s%s", err, stdout.String(), stderr.String())
	}

	if stderr.Len() != 0 {
		t.Fatalf("unsolicited output: %q", stderr.String())
	}

	if !strings.HasPrefix(stdout.String(), "checked public operations\nPASS\n") {
		t.Fatalf("unexpected child stdout: %q", stdout.String())
	}
}

func checkLexicalFailureReports(t *testing.T) {
	c, err := compiler.New()
	if err != nil {
		t.Fatal(err)
	}

	f, err := formatter.New()
	if err != nil {
		t.Fatal(err)
	}

	engine, err := ferret.New()
	if err != nil {
		t.Fatal(err)
	}
	defer engine.Close()

	plan, err := engine.CompileDebug(t.Context(), ferret.NewAnonymousSource("RETURN 1"))
	if err != nil {
		t.Fatal(err)
	}
	defer plan.Close()

	session, err := plan.NewDebugSession(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()

	if _, err := session.Start(t.Context()); err != nil {
		t.Fatal(err)
	}

	if value, err := session.EvaluateFrame(t.Context(), 0, "`a\\"); err == nil || err.Error() != "line 1:3 "+incompleteEscape || value != (ferret.DebugValue{}) {
		t.Fatalf("public debugger lexical failure: %+v, %v", value, err)
	}

	for _, tc := range []struct{ expression, want string }{
		{"[ 'é x'' ]", "line 1:8 Unexpected token '''"},
		{"F(1,\n", "line 1:5 Unclosed function call"},
		{"F(1," + strings.Repeat("\n", 64), "line 1:5 Unclosed function call"},
		{"F(1," + strings.Repeat("/*c*/", 65), "line 1:5 Unclosed function call"},
		{"F" + strings.Repeat("\n", 65) + "(1,", "line 66:4 Unclosed function call"},
	} {
		value, err := session.EvaluateFrame(t.Context(), 0, tc.expression)
		if err == nil || err.Error() != tc.want || value != (ferret.DebugValue{}) {
			t.Errorf("incomplete call: %+v, %v, want %q", value, err, tc.want)
		}
	}

	portableRuntime, err := uapi.New("dev")
	if err != nil {
		t.Fatal(err)
	}
	defer portableRuntime.Close()

	const reportLikeQuery = "// 😀\nRETURN QUERY `.x` \"stringliteral\" IN @doc"
	for _, tc := range []struct {
		query string
		want  []string
	}{
		{"return `abc\\", []string{incompleteEscape}},
		{"return `a\\", []string{incompleteEscape}},
		{"LET a = [1 2]\nRETURN `x\\", []string{"Expected ',' between array items", incompleteEscape}},
		// Exercise both buffered-token matchers and silent source inspections.
		{"RETURN WAITFOR EVENT `a\\", []string{"Expected 'IN' after event expression in WAITFOR EVENT", incompleteEscape}},
		{"RETURN WAITFOR EVENT `x` IN @obs EVERY `a\\", []string{"EVERY is not valid for WAITFOR EVENT", incompleteEscape}},
		{"LET doc = {}\nRETURN QUERY `.x` IN doc USING `css\\", []string{"Dialect after USING must be an identifier", incompleteEscape}},
		{"RETURN MATCH 1 { 1 => 2 3 => `a\\", []string{"Expected ',' between MATCH arms", incompleteEscape}},
		{reportLikeQuery, []string{"Unexpected token '\"stringliteral\"'"}},
		{"return `abc`", nil},
		{"return `a${`b`}\\\\c`", nil},
	} {
		src := ferret.NewSource("lexical.fql", tc.query)

		program, compileErr := c.Compile(t.Context(), src)
		analysis, analyzeErr := c.Analyze(src)
		var formatted bytes.Buffer
		formatErr := f.Format(&formatted, src)
		plan, engineErr := engine.Compile(t.Context(), src)
		if plan != nil {
			_ = plan.Close()
		}

		portableSource := api.NewSource(src.Name(), tc.query)
		portablePlan, portableErr := portableRuntime.Compile(t.Context(), portableSource)
		if portablePlan != nil {
			_ = portablePlan.Close()
		}

		var portable apidiagnostics.Diagnostics
		if portableErr != nil && !errors.As(portableErr, &portable) {
			t.Fatalf("%q: portable error %v", tc.query, portableErr)
		}

		results := map[string][]string{
			"Compile":  diagnosticMessages(collectNative(compileErr)),
			"Analyze":  diagnosticMessages(collectNative(analyzeErr)),
			"Analysis": diagnosticMessages(analysis.Diagnostics()),
			"Format":   diagnosticMessages(collectNative(formatErr)),
			"Engine":   diagnosticMessages(collectNative(engineErr)),
		}
		for _, d := range portable {
			results["UAPI"] = append(results["UAPI"], d.Message)
		}

		for operation, got := range results {
			if !slices.Equal(got, tc.want) {
				t.Errorf("%q: %s reported %q, want %q", tc.query, operation, got, tc.want)
			}
		}

		if tc.query == reportLikeQuery {
			const token = "\"stringliteral\""
			start := strings.Index(tc.query, token)
			for _, ds := range [][]*diagnostics.Diagnostic{collectNative(compileErr), analysis.Diagnostics(), collectNative(formatErr)} {
				if len(ds) != 1 || ds[0].Source.ID() != src.ID() || len(ds[0].Spans) != 1 {
					t.Fatalf("native diagnostic source or spans: %+v", ds)
				}

				span := ds[0].Spans[0].Span
				if span.Start != start || span.End != start+len(token) {
					t.Errorf("native diagnostic range = %+v, want the extra token at %d", span, start)
				}
			}
			if len(portable) != 1 || portable[0].Source != portableSource || len(portable[0].Annotations) != 1 ||
				portable[0].Annotations[0].Range.Span != (api.Span{Start: start, End: start + len(token)}) {
				t.Errorf("portable diagnostic source or range: %+v", portable)
			}
		}

		if len(tc.want) > 0 && (program != nil || plan != nil || portablePlan != nil || formatted.Len() != 0) {
			t.Errorf("%q: malformed input produced a program, plan or formatted output", tc.query)
		}
	}
}

func collectNative(err error) []*diagnostics.Diagnostic {
	var set *diagnostics.DiagnosticSet
	if errors.As(err, &set) {
		var ds []*diagnostics.Diagnostic
		for _, d := range set.Errors() {
			ds = append(ds, d)
		}

		return ds
	}

	var one *diagnostics.Diagnostic
	if errors.As(err, &one) {
		return []*diagnostics.Diagnostic{one}
	}

	return nil
}

func diagnosticMessages(ds []*diagnostics.Diagnostic) []string {
	var messages []string
	for _, d := range ds {
		messages = append(messages, d.Message)
	}

	return messages
}
