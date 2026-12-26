package parser

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"

	antlr "github.com/antlr4-go/antlr/v4"

	"github.com/MontFerret/ferret/v2/pkg/diagnostics"
	parserd "github.com/MontFerret/ferret/v2/pkg/parser/diagnostics"
	"github.com/MontFerret/ferret/v2/pkg/parser/fql"
	"github.com/MontFerret/ferret/v2/pkg/source"
)

const lexicalOutputChild = "FERRET_PARSER_LEXICAL_OUTPUT_CHILD"

type (
	lexicalEvent struct {
		start, index int
	}

	listenerRecorder struct {
		antlr.DefaultErrorListener
		lexical []lexicalEvent
		syntax  int
	}
)

// A lazy transformer leaves tokenization under the caller's control.
func TestNewReadsNoTokens(t *testing.T) {
	var tokens *antlr.CommonTokenStream
	p := New("RETURN `abc\\", func(stream antlr.TokenStream) antlr.TokenStream {
		tokens = stream.(*antlr.CommonTokenStream)

		return stream
	})
	if tokens.Size() != 0 {
		t.Fatalf("New buffered %d tokens", tokens.Size())
	}

	recorder := &listenerRecorder{}
	p.RemoveErrorListeners()
	p.AddErrorListener(recorder)
	p.Program()

	if len(recorder.lexical) != 1 || recorder.lexical[0] != (lexicalEvent{start: 11, index: 12}) || recorder.syntax != 1 {
		t.Fatalf("lexical %+v, syntax %d", recorder.lexical, recorder.syntax)
	}
}

// The lexical diagnostic wording depends on template mode being the only mode
// in which the lexer can fail. Revisit lexical_error.go if this changes.
// Parameter name mode cannot fail: it is entered only before a letter, and its
// single rule matches any letter.
func TestOnlyTemplateModeCanFailToLex(t *testing.T) {
	types, failures := lexWithListener(`\`)
	if modes := fql.FqlLexerLexerStaticData.ModeNames; !slices.Equal(modes, []string{"DEFAULT_MODE", "TEMPLATE", "PARAM_NAME"}) {
		t.Fatalf("lexer modes changed: %v", modes)
	}

	if !slices.Equal(types, []string{"UnknownIdentifier", "EOF"}) || len(failures) != 0 {
		t.Fatalf("default-mode backslash: %v %v", types, failures)
	}

	for next := rune(0); next <= unicode.MaxLatin1; next++ {
		if _, failures := lexWithListener("@" + string(next)); len(failures) != 0 {
			t.Fatalf("parameter name starting with %q: %v", next, failures)
		}
	}
}

// Lexical failures are limited to an incomplete template escape. Everything
// else the grammar cannot use reaches the parser as a token.
func TestLexerRecognition(t *testing.T) {
	open, chars, close := "BacktickOpen", "TemplateChars", "BacktickClose"
	for _, tc := range []struct {
		query    string
		types    []string
		failures []lexicalEvent
	}{
		{`'a\'b'`, []string{"StringLiteral", "EOF"}, nil},
		{`"a\\" 'b\''`, []string{"StringLiteral", "StringLiteral", "EOF"}, nil},
		{`'abc`, []string{"UnknownIdentifier", "Identifier", "EOF"}, nil},
		{`'abc\`, []string{"UnknownIdentifier", "Identifier", "UnknownIdentifier", "EOF"}, nil},
		{"§ ` /* x", []string{"UnknownIdentifier", open, chars, "EOF"}, nil},
		{"`abc`", []string{open, chars, close, "EOF"}, nil},
		{"`a${1}b`", []string{open, chars, "TemplateExprStart", "IntegerLiteral", "TemplateExprEnd", chars, close, "EOF"}, nil},
		{"`a${`b${{c: 1}}`}`", []string{open, chars, "TemplateExprStart", open, chars, "TemplateExprStart", "OpenBrace", "Identifier", "Colon", "IntegerLiteral", "CloseBrace", "TemplateExprEnd", close, "TemplateExprEnd", close, "EOF"}, nil},
		{"`a\\``", []string{open, chars, close, "EOF"}, nil},
		{"`a\\\\`", []string{open, chars, close, "EOF"}, nil},
		{"`a\\\n$`", []string{open, chars, close, "EOF"}, nil},
		{"`abc", []string{open, chars, "EOF"}, nil},
		{"`a${", []string{open, chars, "TemplateExprStart", "EOF"}, nil},
		{"`a${1\\", []string{open, chars, "TemplateExprStart", "IntegerLiteral", "UnknownIdentifier", "EOF"}, nil},
		{"`\\", []string{open, "EOF"}, []lexicalEvent{{1, 2}}},
		{"`abc\\", []string{open, chars, "EOF"}, []lexicalEvent{{4, 5}}},
		{"`é😀\\", []string{open, chars, "EOF"}, []lexicalEvent{{3, 4}}},
		{"`a${`b\\", []string{open, chars, "TemplateExprStart", open, chars, "EOF"}, []lexicalEvent{{6, 7}}},
	} {
		t.Run(tc.query, func(t *testing.T) {
			types, failures := lexWithListener(tc.query)
			if !slices.Equal(types, tc.types) || !slices.Equal(failures, tc.failures) {
				t.Fatalf("got %v %v, want %v %v", types, failures, tc.types, tc.failures)
			}
		})
	}
}

// Removing listeners also removes ANTLR's console listener from the lexer.
// Leaving them in place keeps ANTLR's output, which shows the check can see it.
func TestRemoveErrorListenersSilencesLexer(t *testing.T) {
	if mode := os.Getenv(lexicalOutputChild); mode != "" {
		const query = "RETURN `abc\\"
		var transforms []TokenStreamTransformer
		if mode == "replace" || mode == "set-source" || mode == "opaque" {
			transforms = append(transforms, func(stream antlr.TokenStream) antlr.TokenStream {
				if mode == "opaque" {
					stream.SetTokenSource(struct{ antlr.TokenSource }{stream.GetTokenSource()})

					return stream
				}

				replacement := fql.NewFqlLexer(antlr.NewInputStream(query))
				if mode == "replace" {
					return antlr.NewCommonTokenStream(replacement, antlr.TokenDefaultChannel)
				}

				stream.SetTokenSource(replacement)

				return stream
			})
		}

		p := New(query, transforms...)
		recorder := &listenerRecorder{}
		if mode != "default" {
			p.RemoveErrorListeners()
			p.AddErrorListener(recorder)
		}

		p.Program()
		if mode != "default" && (len(recorder.lexical) != 1 || recorder.syntax != 1) {
			t.Fatalf("%s: lexical %+v, syntax %d", mode, recorder.lexical, recorder.syntax)
		}

		return
	}

	for _, tc := range []struct {
		mode, stderr string
	}{
		{"remove", ""},
		{"replace", ""},
		{"set-source", ""},
		{"opaque", ""},
		{"default", "line 1:11 token recognition error at: '\\'\n"},
	} {
		cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestRemoveErrorListenersSilencesLexer$", "-test.count=1")
		cmd.Env = append(os.Environ(), lexicalOutputChild+"="+tc.mode, "GOCOVERDIR="+t.TempDir())
		var stdout, stderr bytes.Buffer
		cmd.Stdout, cmd.Stderr = &stdout, &stderr
		if err := cmd.Run(); err != nil {
			t.Fatalf("%s: %v\n%s%s", tc.mode, err, stdout.String(), stderr.String())
		}

		got := stderr.String()
		if tc.mode == "default" {
			// The parser's own console listener reports the unclosed template too.
			got, _, _ = strings.Cut(got, "line 1:12")
		}

		if got != tc.stderr {
			t.Fatalf("%s: stderr %q", tc.mode, stderr.String())
		}
	}
}

func TestEagerTransformerListenerOwnership(t *testing.T) {
	first, later := &listenerRecorder{}, &listenerRecorder{}
	p := New("RETURN ] `abc\\", func(stream antlr.TokenStream) antlr.TokenStream {
		lexer := stream.GetTokenSource().(antlr.Lexer)
		lexer.RemoveErrorListeners()
		lexer.AddErrorListener(first)

		return stream
	}, func(stream antlr.TokenStream) antlr.TokenStream {
		stream.(*antlr.CommonTokenStream).Fill()

		return stream
	})

	if len(first.lexical) != 1 || first.syntax != 0 {
		t.Fatalf("during New: %+v", first)
	}

	p.RemoveErrorListeners()
	p.AddErrorListener(later)
	p.Program()
	if len(first.lexical) != 1 || first.syntax != 0 || len(later.lexical) != 0 || later.syntax == 0 {
		t.Fatalf("after parsing: early %+v, later %+v", first, later)
	}
}

func TestAtEOFCanBeFirstTokenRead(t *testing.T) {
	var stream antlr.TokenStream
	p := New("RETURN 1", func(s antlr.TokenStream) antlr.TokenStream {
		stream = s

		return s
	})
	if stream.Size() != 0 || p.AtEOF() || stream.Size() == 0 {
		t.Fatalf("AtEOF did not buffer the first token")
	}
}

func TestTemplateEscapeWithFollowingRuneAlwaysTokenizes(t *testing.T) {
	for _, ch := range []rune{'a', '\n', '\r', 0, '\u2028', '😀', '`', '$', '{', '}', '\\'} {
		for _, prefix := range []string{"`", "`a${`b"} {
			query := prefix + "\\" + string(ch)
			types, failures := lexWithListener(query)
			if len(failures) != 0 || len(types) == 0 || types[len(types)-1] != "EOF" {
				t.Errorf("%q: %v, failures %v", query, types, failures)
			}
		}
	}
}

// With an unfilled stream, classification of the first parser error can read
// ahead to the escape. With Fill, the same failure precedes every parser callback.
func TestLexicalLookaheadAndErrorLimit(t *testing.T) {
	const escape = "Incomplete escape sequence in template literal"
	const comma = "Expected ',' between array items"
	const plus = "Expected right-hand expression after '+'"
	const summary = "Too many errors"
	for _, fill := range []bool{false, true} {
		for _, tc := range []struct {
			query string
			want  []string
			spans []source.Span
			limit int
		}{
			{"LET a = [1 2]\nRETURN `x\\", []string{comma, summary}, []source.Span{{Start: 10, End: 10}}, 1},
			{"LET a = [1 2]\nRETURN `x\\", []string{comma, escape}, []source.Span{{Start: 10, End: 10}, {Start: 23, End: 24}}, 2},
			{"LET a = [1 2]\nRETURN `x\\", []string{comma, escape}, []source.Span{{Start: 10, End: 10}, {Start: 23, End: 24}}, 3},
			{"LET a = [1 2, 3 4]\nRETURN `x\\", []string{comma, comma, summary}, []source.Span{{Start: 10, End: 10}, {Start: 15, End: 15}}, 2},
			{"LET a = {a: 1 +, b: 2 +}\nRETURN `x\\", []string{plus, plus, escape}, []source.Span{{Start: 15, End: 15}, {Start: 23, End: 23}, {Start: 34, End: 35}}, 3},
			{"RETURN WAITFOR EVENT 'ready' IN `x\\", []string{escape}, []source.Span{{Start: 34, End: 35}}, 1},
		} {
			src := source.New("lookahead.fql", tc.query)
			issues := parseBudgetedDiagnostics(t, src, tc.limit, fill)
			if issues.Size() != len(tc.want) {
				t.Fatalf("%q with fill %v and limit %d: got %d diagnostics, want %d", tc.query, fill, tc.limit, issues.Size(), len(tc.want))
			}

			for i, want := range tc.want {
				issue := issues.Get(i)
				if issue.Message != want || issue.Kind != parserd.SyntaxError || issue.Source.ID() != src.ID() {
					t.Fatalf("%q with fill %v and limit %d: diagnostic %d = %+v, want %q", tc.query, fill, tc.limit, i, *issue, want)
				}
				if i < len(tc.spans) {
					if len(issue.Spans) != 1 || !issue.Spans[0].Main || issue.Spans[0].Span != tc.spans[i] {
						t.Fatalf("%q, diagnostic %d: spans %v, want %v", tc.query, i, issue.Spans, tc.spans[i])
					}
				} else if len(issue.Spans) != 0 || issue.Hint != "Additional diagnostics were omitted." {
					t.Fatalf("%q: overflow notice = %+v", tc.query, *issue)
				}
			}
		}
	}
}

func TestParserDiagnosticBudgets(t *testing.T) {
	for _, limit := range []int{0, 1, 2, 3, 10} {
		budget := limit
		if limit == 0 {
			budget = 10
		}

		counts := []int{0, budget, budget + 1, budget + 40}
		if budget > 1 {
			counts = append(counts, budget-1)
		}
		for _, count := range counts {
			for _, fill := range []bool{false, true} {
				t.Run(fmt.Sprintf("limit_%d/errors_%d/fill_%v", limit, count, fill), func(t *testing.T) {
					var query strings.Builder
					var starts []int
					for i := range count {
						fmt.Fprintf(&query, "LET x%d =", i)
						starts = append(starts, query.Len())
						query.WriteByte('\n')
					}
					query.WriteString("RETURN 1")
					src := source.New("limits.fql", query.String())
					ds := parseBudgetedDiagnostics(t, src, limit, fill)
					wantCount := min(count, budget)
					if count > budget {
						wantCount++
					}
					if ds.Size() != wantCount {
						t.Fatalf("published %d diagnostics, want %d", ds.Size(), wantCount)
					}
					for i := range min(count, budget) {
						issue := ds.Get(i)
						want := fmt.Sprintf("Expected expression after '=' for variable 'x%d'", i)
						span := diagnostics.NewMainErrorSpan(source.Span{Start: starts[i], End: starts[i]}, "missing value")
						if issue.Message != want || issue.Kind != parserd.SyntaxError || issue.Source.ID() != src.ID() || !slices.Equal(issue.Spans, []diagnostics.ErrorSpan{span}) {
							t.Fatalf("diagnostic %d = %+v", i, *issue)
						}
					}
					if count > budget {
						last := ds.Last()
						if last.Message != "Too many errors" || last.Kind != parserd.SyntaxError || last.Source.ID() != src.ID() || len(last.Spans) != 0 {
							t.Fatalf("overflow notice = %+v", *last)
						}
					}
				})
			}
		}
	}
}

func TestDiagnosticBudgetAllowsRecoveryBeforeTerminalEscape(t *testing.T) {
	var query strings.Builder
	var starts []int
	for i := range 9 {
		fmt.Fprintf(&query, "FUNC f%d() { LET y = ", i)
		starts = append(starts, query.Len())
		query.WriteString("] RETURN FOR x IN [1] RETURN x }\n")
	}
	query.WriteString("RETURN `end\\")
	src := source.New("limits.fql", query.String())
	escape := diagnostics.NewMainErrorSpan(source.Span{Start: query.Len() - 1, End: query.Len()}, "incomplete escape sequence")
	for _, fill := range []bool{false, true} {
		ds := parseBudgetedDiagnostics(t, src, 10, fill)
		if ds.Size() != 10 {
			t.Fatalf("fill %v: got %d diagnostics, want 10", fill, ds.Size())
		}
		for i, start := range starts {
			issue := ds.Get(i)
			want := diagnostics.NewMainErrorSpan(source.Span{Start: start, End: start + 1}, "unexpected token")
			if issue.Message != "Unexpected token ']'" || !slices.Equal(issue.Spans, []diagnostics.ErrorSpan{want}) {
				t.Fatalf("fill %v, diagnostic %d = %+v", fill, i, *issue)
			}
		}
		if last := ds.Last(); last.Message != "Incomplete escape sequence in template literal" || last.Kind != parserd.SyntaxError || last.Source.ID() != src.ID() || !slices.Equal(last.Spans, []diagnostics.ErrorSpan{escape}) {
			t.Fatalf("fill %v, terminal escape = %+v", fill, *last)
		}
	}
}

func parseBudgetedDiagnostics(t *testing.T, src source.Source, limit int, fill bool) *diagnostics.DiagnosticSet {
	t.Helper()
	handler := parserd.NewErrorHandler(src, limit)
	collection := handler.Errors()
	history := parserd.NewTokenHistory(64)
	var tokens *antlr.CommonTokenStream
	p := New(src.Content(), func(stream antlr.TokenStream) antlr.TokenStream {
		tokens = stream.(*antlr.CommonTokenStream)

		return parserd.NewTrackingTokenStream(stream, history)
	})
	p.RemoveErrorListeners()
	p.AddErrorListener(parserd.NewErrorListener(src, handler, history))
	if fill {
		tokens.Fill()
	}
	p.Program()
	if handler.Errors() != collection || handler.HasErrors() != (collection.Size() > 0) {
		t.Fatal("collection identity or error state changed")
	}

	return collection
}

// The terminal-only failure makes prefix inspection and constant-size ANTLR
// report construction possible. Revisit those contracts if this fuzz test fails.
func FuzzLexerRecognitionBoundary(f *testing.F) {
	for _, seed := range []string{"\\", "`a\\", "`x${`😀\\", "`x${1\\", "`a\\\n`", "\x00ÿ", "'unclosed"} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, query string) {
		types, events := lexWithListener(query)
		if len(events) == 0 {
			return
		}

		end := utf8.RuneCountInString(query)
		if len(events) != 1 || events[0] != (lexicalEvent{end - 1, end}) || !strings.HasSuffix(query, "\\") || len(types) == 0 || types[len(types)-1] != "EOF" {
			t.Fatalf("%.100q: unexpected lexical failure %v", query, events)
		}
	})
}

func (r *listenerRecorder) SyntaxError(recognizer antlr.Recognizer, offender any, _, _ int, _ string, _ antlr.RecognitionException) {
	if lexer, ok := recognizer.(*antlr.BaseLexer); ok {
		if offender != nil {
			panic("a lexer report carries an offending symbol")
		}

		r.lexical = append(r.lexical, lexicalEvent{start: lexer.TokenStartCharIndex, index: lexer.GetCharIndex()})

		return
	}

	if _, ok := recognizer.(antlr.Parser); !ok {
		panic("unexpected syntax recognizer")
	}

	if _, ok := offender.(antlr.Token); !ok {
		panic("missing parser offending token")
	}

	r.syntax++
}

// lexWithListener lexes query through New's lexer and returns its default-channel
// token types and lexical failures.
func lexWithListener(query string) ([]string, []lexicalEvent) {
	var tokens *antlr.CommonTokenStream
	p := New(query, func(stream antlr.TokenStream) antlr.TokenStream {
		tokens = stream.(*antlr.CommonTokenStream)

		return stream
	})
	recorder := &listenerRecorder{}
	p.RemoveErrorListeners()
	p.AddErrorListener(recorder)
	tokens.Fill()

	var types []string
	for _, token := range tokens.GetAllTokens() {
		if token.GetChannel() != antlr.TokenDefaultChannel {
			continue
		}

		if token.GetTokenType() == antlr.TokenEOF {
			types = append(types, "EOF")
		} else {
			types = append(types, fql.FqlLexerLexerStaticData.SymbolicNames[token.GetTokenType()])
		}
	}

	return types, recorder.lexical
}
