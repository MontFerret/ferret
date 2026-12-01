package parser

import (
	"bytes"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"

	antlr "github.com/antlr4-go/antlr/v4"

	"github.com/MontFerret/ferret/v2/pkg/parser/fql"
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

// Callers install listeners after New, so New must not read tokens.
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
	if modes := fql.FqlLexerLexerStaticData.ModeNames; !slices.Equal(modes, []string{"DEFAULT_MODE", "TEMPLATE"}) {
		t.Fatalf("lexer modes changed: %v", modes)
	}

	if types, failures := lexWithListener(`\`); !slices.Equal(types, []string{"UnknownIdentifier", "EOF"}) || len(failures) != 0 {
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
		p := New("RETURN `abc\\")
		if mode == "remove" {
			p.RemoveErrorListeners()
		}

		p.Program()

		return
	}

	for _, tc := range []struct {
		mode, stderr string
	}{
		{"remove", ""},
		{"default", "line 1:11 token recognition error at: '\\'\n"},
	} {
		cmd := exec.Command(os.Args[0], "-test.run=^TestRemoveErrorListenersSilencesLexer$", "-test.count=1")
		cmd.Env = append(os.Environ(), lexicalOutputChild+"="+tc.mode, "GOCOVERDIR="+t.TempDir())
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		if err := cmd.Run(); err != nil {
			t.Fatalf("%s: %v\n%s", tc.mode, err, stderr.String())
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
