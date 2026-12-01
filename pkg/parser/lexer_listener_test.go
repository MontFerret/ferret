package parser

import (
	"bytes"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	antlr "github.com/antlr4-go/antlr/v4"

	parserd "github.com/MontFerret/ferret/v2/pkg/parser/diagnostics"
	"github.com/MontFerret/ferret/v2/pkg/parser/fql"
	"github.com/MontFerret/ferret/v2/pkg/source"
)

type (
	lexicalEvent struct {
		start, index int
	}

	listenerRecorder struct {
		*antlr.DefaultErrorListener
		lexical []lexicalEvent
		syntax  int
	}
)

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
	recorder := &listenerRecorder{DefaultErrorListener: antlr.NewDefaultErrorListener()}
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

	recorder := &listenerRecorder{DefaultErrorListener: antlr.NewDefaultErrorListener()}
	p.RemoveErrorListeners()
	p.AddErrorListener(recorder)
	p.Program()

	if len(recorder.lexical) != 1 || recorder.lexical[0] != (lexicalEvent{start: 11, index: 12}) || recorder.syntax != 1 {
		t.Fatalf("lexical %+v, syntax %d", recorder.lexical, recorder.syntax)
	}
}

// The lexical diagnostic wording depends on template mode being the only mode
// in which the lexer can fail. Revisit lexical_error.go if this changes.
func TestOnlyTemplateModeCanFailToLex(t *testing.T) {
	types, failures := lexWithListener(`\`)
	if modes := fql.FqlLexerLexerStaticData.ModeNames; !slices.Equal(modes, []string{"DEFAULT_MODE", "TEMPLATE"}) {
		t.Fatalf("lexer modes changed: %v", modes)
	}

	if !slices.Equal(types, []string{"UnknownIdentifier", "EOF"}) || len(failures) != 0 {
		t.Fatalf("default-mode backslash: %v %v", types, failures)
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

const lexicalOutputChild = "FERRET_PARSER_LEXICAL_OUTPUT_CHILD"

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
		cmd := exec.Command(os.Args[0], "-test.run=^TestRemoveErrorListenersSilencesLexer$", "-test.count=1")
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
			if len(failures) != 0 || types[len(types)-1] != "EOF" {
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
	src := source.NewAnonymous("LET a = [1 2] RETURN `x\\")
	for _, fill := range []bool{false, true} {
		for _, tc := range []struct {
			want  []string
			limit int
		}{
			{limit: 1, want: []string{escape, "Too many errors"}},
			{limit: 2, want: []string{comma, escape, "Too many errors"}},
			{limit: 3, want: []string{comma, escape}},
		} {
			handler := parserd.NewErrorHandler(src, tc.limit)
			history := parserd.NewTokenHistory(64)
			listener := parserd.NewErrorListener(src, handler, history)
			var tokens *antlr.CommonTokenStream
			p := New(src.Content(), func(stream antlr.TokenStream) antlr.TokenStream {
				tokens = stream.(*antlr.CommonTokenStream)
				return parserd.NewTrackingTokenStream(stream, history)
			})
			p.RemoveErrorListeners()
			p.AddErrorListener(listener)
			if fill {
				tokens.Fill()
			}
			p.Program()

			var messages []string
			for _, d := range handler.Errors().Errors() {
				messages = append(messages, d.Message)
			}
			if !slices.Equal(messages, tc.want) {
				t.Errorf("fill %v, limit %d: %v, want %v", fill, tc.limit, messages, tc.want)
			}
		}
	}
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
		if len(events) != 1 || events[0] != (lexicalEvent{end - 1, end}) || !strings.HasSuffix(query, "\\") || types[len(types)-1] != "EOF" {
			t.Fatalf("%.100q: unexpected lexical failure %v", query, events)
		}
	})
}
