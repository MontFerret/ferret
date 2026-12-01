package compiler_test

import (
	"fmt"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/source"
)

// Each open program ends in a template whose last character is a backslash,
// the only input the lexer cannot tokenize. A source can contain at most one
// such failure. Its valid counterpart closes the escape and every delimiter.
func BenchmarkLexicalDiagnostic(b *testing.B) {
	c := mustNewCompiler(b)
	for _, test := range []struct {
		name, open, valid string
	}{
		{"escape", "RETURN `abc\\", "RETURN `abc\\\\`"},
		{"independent", "LET a = [1 2]\nRETURN `x\\", "LET a = [1, 2]\nRETURN `x\\\\`"},
	} {
		for _, variant := range []struct{ name, query string }{{"open", test.open}, {"valid", test.valid}} {
			b.Run(test.name+"/"+variant.name, func(b *testing.B) {
				benchmarkCompileDiagnostics(b, c, source.NewAnonymous(variant.query), variant.name == "open")
			})
		}
	}

	for _, test := range []struct {
		entry        func(int) string
		name, prefix string
		open, valid  string
	}{
		{func(i int) string { return fmt.Sprintf("`a${%d}b`, 'c\\'d', ", i) }, "literals", "RETURN [", "`x\\", "`x\\\\`]"},
		{func(int) string { return "x" }, "template", "RETURN `", "\\", "\\\\`"},
	} {
		for _, kib := range []int{1, 16, 64} {
			body := sizedSource(test.prefix, test.entry, kib<<10)
			for _, variant := range []struct{ name, end string }{{"open", test.open}, {"valid", test.valid}} {
				b.Run(fmt.Sprintf("%s/%dKiB/%s", test.name, kib, variant.name), func(b *testing.B) {
					benchmarkCompileDiagnostics(b, c, source.NewAnonymous(body+variant.end), variant.name == "open")
				})
			}
		}
	}
}

// Both dialects are invalid identifiers. The complete and broken templates
// exercise the same speculative span inspection with and without recovery.
func BenchmarkQueryDialectTemplateInspection(b *testing.B) {
	c := mustNewCompiler(b)
	for _, tc := range []struct{ name, dialect string }{
		{"complete", "`css${1}`"}, {"escape", "`css\\"},
	} {
		b.Run(tc.name, func(b *testing.B) {
			src := source.NewAnonymous("RETURN QUERY `.x` IN @doc USING " + tc.dialect)
			benchmarkCompileDiagnostics(b, c, src, true)
		})
	}
}
