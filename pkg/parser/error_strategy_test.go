package parser

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"
	"testing"
	"unicode"

	antlr "github.com/antlr4-go/antlr/v4"
)

type (
	recognitionEvent struct {
		exception    string
		message      string
		line, column int
		offender     int
	}

	recognitionRecorder struct {
		*antlr.DefaultErrorListener
		events []recognitionEvent
	}

	recognition struct {
		tree   string
		events []recognitionEvent
	}
)

func (r *recognitionRecorder) SyntaxError(_ antlr.Recognizer, offender any, line, column int, msg string, e antlr.RecognitionException) {
	index := -1
	if token, ok := offender.(antlr.Token); ok {
		index = token.GetTokenIndex()
	}

	r.events = append(r.events, recognitionEvent{exception: fmt.Sprintf("%T", e), message: msg, line: line, column: column, offender: index})
}

func recognize(query string, strategy antlr.ErrorStrategy) recognition {
	p := New(query)
	if strategy != nil {
		p.tree.SetErrorHandler(strategy)
	}

	recorder := &recognitionRecorder{DefaultErrorListener: antlr.NewDefaultErrorListener()}
	p.RemoveErrorListeners()
	p.AddErrorListener(recorder)
	tree := p.Program().ToStringTree(nil, p.tree)

	return recognition{tree: tree, events: recorder.events}
}

// The installed strategy reports the same recognition errors and recovers into
// the same parse tree as ANTLR's default strategy. A failed prediction quotes
// ANTLR's input, or its two ends when that input is long.
func TestErrorStrategyPreservesRecognition(t *testing.T) {
	const prediction = "no viable alternative at input '"
	predictions, bounded := 0, 0
	for _, query := range recognitionInputs(t) {
		want, got := recognize(query, antlr.NewDefaultErrorStrategy()), recognize(query, nil)
		if got.tree != want.tree || len(got.events) != len(want.events) {
			t.Fatalf("%.80q: recognition differs\ngot  %v\nwant %v", query, got.events, want.events)
		}

		for i, event := range got.events {
			expected := want.events[i]
			if expected.exception == "*antlr.NoViableAltException" {
				predictions++
				if event.message != expected.message {
					bounded++
					head, tail, elided := strings.Cut(strings.TrimPrefix(event.message, prediction), "…")
					if !elided || !strings.HasPrefix(expected.message, prediction+head) || !strings.HasSuffix(expected.message, tail) || len(event.message) > 512 {
						t.Fatalf("%.80q: prediction report %q does not bound %.200q", query, event.message, expected.message)
					}

					expected.message = event.message
				}
			}

			if event != expected {
				t.Fatalf("%.80q: event %d\ngot  %+v\nwant %+v", query, i, event, expected)
			}
		}
	}

	if predictions == 0 || bounded == 0 {
		t.Fatalf("compared %d failed predictions, %d of them bounded", predictions, bounded)
	}
}

// recognitionInputs returns the parser diagnostics review corpus, the edits
// generated from its valid programs, and large malformed programs.
func recognitionInputs(t *testing.T) []string {
	data, err := os.ReadFile("../../test/integration/compiler/testdata/parser_diagnostics_review.json")
	if err != nil {
		t.Fatal(err)
	}

	var cases []struct{ ID, Q string }
	if err := json.Unmarshal(data, &cases); err != nil {
		t.Fatal(err)
	}

	seen := map[string]bool{}
	var inputs []string
	add := func(q string) {
		if !seen[q] {
			seen[q] = true
			inputs = append(inputs, q)
		}
	}

	// TestParserDiagnosticReviewEdits generates the same edits and checks the
	// same counts.
	if len(cases) != 116 {
		t.Fatalf("review corpus has %d named cases", len(cases))
	}

	edits := map[string]bool{}
	for _, tc := range cases {
		add(tc.Q)
		switch tc.ID {
		case "complex-ok", "minimal-ok", "loopctl", "callok", "templok", "nestedok":
			for i := 0; i <= len(tc.Q); i++ {
				edits[tc.Q[:i]] = true
				if i < len(tc.Q) && !unicode.IsSpace(rune(tc.Q[i])) {
					edits[tc.Q[:i]+tc.Q[i+1:]] = true
				}
			}
		}
	}

	if len(edits) != 727 {
		t.Fatalf("review generator produced %d unique edits", len(edits))
	}

	for _, q := range slices.Sorted(maps.Keys(edits)) {
		add(q)
	}

	entries := strings.Repeat("k: 1, ", 1<<10)
	text := strings.Repeat("x", 1<<14)
	for _, q := range []string{
		"return {" + entries + "b: 2 3}",
		"return {" + entries + "tail: FAIL() on error return 0",
		"return [" + strings.Repeat("1, ", 1<<10) + "1 2",
		"return {a: \"" + text + "\" b: 1}",
		"return 1 \"" + text + "\"",
		"LET a = ]\nLET b = (1 @ 2)\nRETURN {" + entries + "b: 2 3}",
	} {
		add(q)
	}

	return inputs
}
