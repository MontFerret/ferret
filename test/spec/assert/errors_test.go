package assert_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/diagnostics"
	"github.com/MontFerret/ferret/v2/pkg/source"
	"github.com/MontFerret/ferret/v2/test/spec/assert"
)

func TestErrorMatchers(t *testing.T) {
	target := errors.New("fault")
	wrapped := fmt.Errorf("host: %w", target)
	for _, tc := range []struct {
		actual   any
		expected any
		check    assert.Binary
		name     string
		match    bool
	}{
		{name: "identity", check: assert.ErrorIs, actual: target, expected: target, match: true},
		{name: "wrapped identity", check: assert.ErrorIs, actual: wrapped, expected: target, match: true},
		{name: "same wording", check: assert.ErrorIs, actual: wrapped, expected: errors.New("fault"), match: false},
		{name: "nil target", check: assert.ErrorIs, actual: wrapped, expected: nil, match: false},
		{name: "exact", check: assert.ErrorMessage, actual: wrapped, expected: "host: fault", match: true},
		{name: "substring", check: assert.ErrorMessage, actual: wrapped, expected: "fault", match: false},
		{name: "empty exact", check: assert.ErrorMessage, actual: errors.New(""), expected: "", match: true},
		{name: "empty mismatch", check: assert.ErrorMessage, actual: target, expected: "", match: false},
		{name: "no error", check: assert.ErrorMessage, actual: nil, expected: "", match: false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := tc.check(tc.actual, tc.expected); (err == nil) != tc.match {
				t.Fatalf("matcher returned %v; want match %t", err, tc.match)
			}
		})
	}
}

func TestDiagnosticExpectationControls(t *testing.T) {
	span := source.Span{Start: 7, End: 10}
	want := assert.ExpectedError{Kind: "NameError", Message: "missing binding", PrimarySpan: &span}
	first := &diagnostics.Diagnostic{Kind: "NameError", Message: "missing binding", Spans: []diagnostics.ErrorSpan{
		diagnostics.NewSecondaryErrorSpan(source.Span{Start: 1, End: 2}, "context"),
		diagnostics.NewMainErrorSpan(source.Span{Start: 7, End: 10}, "offending binding"),
	}}
	second := &diagnostics.Diagnostic{Kind: "TypeError", Message: "invalid value"}
	ordered := assert.ExpectedMultiError{Number: 2, Errors: []*assert.ExpectedError{&want, {Kind: "TypeError", Message: "invalid value"}}}
	prefix := assert.ExpectedMultiError{Errors: ordered.Errors}
	set := func(issues ...*diagnostics.Diagnostic) *diagnostics.DiagnosticSet {
		return diagnostics.NewDiagnosticsOf(issues)
	}
	wrongSpan := *first
	wrongSpan.Spans = []diagnostics.ErrorSpan{diagnostics.NewMainErrorSpan(source.Span{Start: 7, End: 11}, "off by one")}
	noPrimary := *first
	noPrimary.Spans = first.Spans[:1]
	for _, tc := range []struct {
		actual any
		want   any
		check  assert.Binary
		name   string
		err    string
	}{
		{first, want, assert.DiagnosticError, "span_and_kind", ""},
		{&wrongSpan, want, assert.DiagnosticError, "wrong_span", "expected primary span"},
		{&noPrimary, want, assert.DiagnosticError, "missing_primary", "got 0 primary spans"},
		{second, want, assert.DiagnosticError, "wrong_kind", "expected error kind NameError"},
		{set(first, second), ordered, assert.DiagnosticErrors, "ordered_pair", ""},
		{set(first, second, first), prefix, assert.DiagnosticErrors, "complete_prefix", ""},
		{set(first), prefix, assert.DiagnosticErrors, "truncated_prefix", "expected at least 2 errors, got 1"},
		{set(second, first), ordered, assert.DiagnosticErrors, "wrong_order", "expected error kind NameError"},
		{set(first), ordered, assert.DiagnosticErrors, "missing_second", "expected 2 errors, got 1"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.check(tc.actual, tc.want)
			if tc.err == "" {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.err) {
				t.Fatalf("got %v, want error containing %q", err, tc.err)
			}
		})
	}
}
