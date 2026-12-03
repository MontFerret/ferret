package diagnostics

import (
	"slices"
	"strings"
	"testing"

	"github.com/antlr4-go/antlr/v4"

	"github.com/MontFerret/ferret/v2/pkg/parser/fql"
	"github.com/MontFerret/ferret/v2/pkg/source"
)

func TestWaitForEmptyGroupInSource(t *testing.T) {
	tests := []struct {
		query           string
		mode            string
		synchronization string
	}{
		{query: "RETURN WAITFOR ANY {}", synchronization: "ANY"},
		{query: "RETURN WAITFOR VALUE ALL {}", mode: "VALUE ", synchronization: "ALL"},
		{query: "RETURN WAITFOR EVENT ANY {}", mode: "EVENT ", synchronization: "ANY"},
	}

	for _, test := range tests {
		t.Run(test.query, func(t *testing.T) {
			offending := waitForTestTokenAt(t, test.query, strings.Index(test.query, "}"))
			mode, synchronization, span, ok := waitForEmptyGroup(lexDefaultTokens(test.query), offending)
			if !ok {
				t.Fatal("expected empty WAITFOR group")
			}

			if mode != test.mode || synchronization != test.synchronization {
				t.Fatalf("unexpected group: mode %q, synchronization %q", mode, synchronization)
			}

			if got := test.query[span.Start:span.End]; got != "{}" {
				t.Fatalf("unexpected empty group span %q", got)
			}
		})
	}
}

func TestWaitForEmptyGroupInSourceIgnoresUnrelatedError(t *testing.T) {
	query := "RETURN [1,,2]\nRETURN WAITFOR ANY {}"
	offending := waitForTestTokenAt(t, query, strings.Index(query, ",,"))
	if _, _, _, ok := waitForEmptyGroup(lexDefaultTokens(query), offending); ok {
		t.Fatal("unrelated syntax error matched later empty WAITFOR group")
	}
}

func TestWaitForEmptyGroupInSourceSelectsOffendingGroup(t *testing.T) {
	query := "LET first = WAITFOR ANY {}\nRETURN WAITFOR VALUE ALL {}"
	secondOpen := strings.LastIndex(query, "{}")
	offending := waitForTestTokenAt(t, query, secondOpen+1)
	mode, synchronization, span, ok := waitForEmptyGroup(lexDefaultTokens(query), offending)
	if !ok {
		t.Fatal("expected localized empty WAITFOR group")
	}

	if mode != "VALUE " || synchronization != "ALL" {
		t.Fatalf("unexpected group: mode %q, synchronization %q", mode, synchronization)
	}

	if span.Start != secondOpen || span.End != secondOpen+2 {
		t.Fatalf("expected second empty group span [%d:%d], got [%d:%d]", secondOpen, secondOpen+2, span.Start, span.End)
	}
}

func TestWaitForEventOperandError(t *testing.T) {
	tests := []struct {
		name    string
		query   string
		message string
		span    string
	}{
		{
			name:    "event expression",
			query:   "RETURN WAITFOR EVENT IN @source",
			message: "Expected event expression after 'EVENT' in WAITFOR",
			span:    "EVENT",
		},
		{
			name:    "IN delimiter",
			query:   `RETURN WAITFOR EVENT "message" @source`,
			message: "Expected 'IN' after event expression in WAITFOR EVENT",
			span:    "@",
		},
		{
			name:    "source expression",
			query:   `RETURN WAITFOR EVENT "message" IN`,
			message: "Expected source expression after 'IN' in WAITFOR EVENT",
			span:    "IN",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			eventOffset := strings.Index(test.query, "EVENT")
			offending := waitForTestTokenAt(t, test.query, eventOffset)
			issue, ok := inspectEventOperand(test.query, offending)
			if !ok {
				t.Fatal("expected WAITFOR EVENT operand error")
			}

			if issue.message != test.message {
				t.Fatalf("message = %q, want %q", issue.message, test.message)
			}

			if got := test.query[issue.span.Start:issue.span.End]; got != test.span {
				t.Fatalf("span = %q, want %q", got, test.span)
			}
		})
	}
}

func TestWaitForEventOperandErrorAllowsSafeReservedOperands(t *testing.T) {
	query := "RETURN WAITFOR EVENT TIMEOUT IN OPTIONS WHEN"
	offending := waitForTestTokenAt(t, query, strings.Index(query, "WHEN"))
	if _, ok := inspectEventOperand(query, offending); ok {
		t.Fatal("safe reserved event operands were reported as missing")
	}
}

func waitForTestTokenAt(t *testing.T, query string, offset int) antlr.Token {
	t.Helper()
	lexer := fql.NewFqlLexer(antlr.NewInputStream(query))
	for {
		token := lexer.NextToken()
		if token == nil || token.GetTokenType() == antlr.TokenEOF {
			t.Fatalf("no token found at offset %d", offset)
		}

		if token.GetStart() <= offset && token.GetStop() >= offset {
			return token
		}
	}
}

func inspectEventOperand(query string, offending antlr.Token) (waitForEventOperandIssue, bool) {
	stream, tokens := waitForInspectionTokens(query, nil)

	return waitForEventOperandError(source.NewAnonymous(query), tokens, stream, offending)
}

func TestWaitForInspectionUsesRealExpressionBoundary(t *testing.T) {
	for _, tc := range []struct{ tail, want string }{
		{"`é😀` @source `x\\", "@"},
		{"(`é😀` ] @source", "EVENT"},
		{"`bad\\", "EVENT"},
		{"`a${1 IN [1]}` @source", "@"},
	} {
		const prefix = "RETURN WAITFOR EVENT "
		q := prefix + tc.tail
		event := waitForTestTokenAt(t, q, strings.Index(q, "EVENT"))
		issue, ok := inspectEventOperand(q, event)
		if !ok || issue.label != "missing IN" || string([]rune(q)[issue.span.Start:issue.span.End]) != tc.want {
			t.Errorf("%q: %+v, want missing IN at %q", q, issue, tc.want)
		}
	}
}

func TestWaitForClauseBoundaryKeepsAuthoritativeTokenIndices(t *testing.T) {
	for _, tc := range []struct {
		query string
		want  string
	}{
		{"RETURN WAITFOR VALUE [1] WHEN .count > /* EVERY */ tImEoUt 20ms", "Expected right-hand expression after '>'"},
		{"RETURN WAITFOR VALUE [1] WHEN .count > tImEoUt", ""},
		{"LET x = WAITFOR VALUE true TIMEOUT 20ms\nRETURN tImEoUt 1ms", ""},
		{"RETURN WAITFOR VALUE true EVERY 2ms tImEoUt 20ms", ""},
		{"RETURN WAITFOR VALUE [1] WHEN .count > 0 tImEoUt", "Expected value after 'TIMEOUT' in WAITFOR clause"},
	} {
		t.Run(tc.query, func(t *testing.T) {
			stream, tokens := waitForInspectionTokens(tc.query, nil)
			at := slices.IndexFunc(tokens, func(token antlr.Token) bool { return token.GetText() == "tImEoUt" })
			if at < 0 {
				t.Fatal("missing test clause token")
			}

			index := stream.Index()
			indices := make([]int, len(tokens))
			for i, token := range tokens {
				indices[i] = token.GetTokenIndex()
			}

			history := &TokenNode{token: tokens[at]}
			problem, _ := (&syntaxAnalysis{tokens: stream, defaultView: tokens}).waitForClauseBoundary(history, newRecognition(nil, nil, history.Token(), ""))
			if problem.message != tc.want {
				t.Errorf("diagnostic = %q, want %q", problem.message, tc.want)
			}

			for i, token := range tokens {
				if token.GetTokenIndex() != indices[i] {
					t.Errorf("token %d changed index from %d to %d", i, indices[i], token.GetTokenIndex())
				}
			}

			if stream.Index() != index {
				t.Errorf("stream index = %d, want %d", stream.Index(), index)
			}
		})
	}
}

func TestWaitForClauseBoundaryBoundsIdentifierReads(t *testing.T) {
	query := "RETURN WAITFOR VALUE [1] WHEN " + strings.Repeat("X", 65536) + " > TIMEOUT 20ms"
	stream, chars := lexedTokens(query)
	tokens := bufferedDefaultTokens(stream)
	operator := tokens[len(tokens)-3]
	node := &TokenNode{token: operator}
	problem, _ := (&syntaxAnalysis{tokens: stream, defaultView: tokens}).waitForClauseBoundary(node, newRecognition(nil, nil, operator, ""))
	if problem.message != "Expected right-hand expression after '>'" || chars.longest > predictionExcerptHead+predictionExcerptTail {
		t.Fatalf("diagnostic %q, longest source read %d", problem.message, chars.longest)
	}
}

func TestWaitForEveryInspectionPreservesTemplateMode(t *testing.T) {
	for _, tc := range []struct {
		tail string
		want bool
	}{
		{"`EVERY`", false},
		{"`a${EVERY}b`", false},
		{"`a${`EVERY`}b` EVERY 1s", true},
	} {
		q := "RETURN WAITFOR EVENT 'x' IN " + tc.tail
		_, tokens := waitForInspectionTokens(q, nil)
		opener := slices.IndexFunc(tokens, func(tok antlr.Token) bool { return tok.GetTokenType() == fql.FqlLexerBacktickOpen })
		if opener < 0 {
			t.Fatalf("%q: expected a template opening token", q)
		}

		span, ok := waitForEventEveryClause(tokens, tokens[opener])
		if ok != tc.want || ok && span.Start != strings.LastIndex(q, "EVERY") {
			t.Errorf("%q: span %+v, present %v", q, span, ok)
		}
	}
}

// The enclosing interpolation ends the inner WAITFOR. A later keyword in
// the outer expression cannot supply its missing delimiter.
func TestWaitForOperandStopsAtEnclosingInterpolation(t *testing.T) {
	q := "RETURN [`a${WAITFOR EVENT 'x'}` IN @outer]"
	event := waitForTestTokenAt(t, q, strings.Index(q, "EVENT"))
	issue, ok := inspectEventOperand(q, event)
	if !ok || issue.label != "missing IN" {
		t.Fatalf("outer IN accepted as inner delimiter: %+v", issue)
	}
}

func TestWaitForEventOperandEventIndexRespectsGroups(t *testing.T) {
	for _, tc := range []struct {
		name, query, offender string
		event                 int
	}{
		{"completed parentheses", "RETURN WAITFOR EVENT (WAITFOR VALUE true) @outer", "@outer", 0},
		{"completed array", "RETURN WAITFOR EVENT [WAITFOR VALUE true] @outer", "@outer", 0},
		{"completed object", "RETURN WAITFOR EVENT {x: WAITFOR VALUE true} @outer", "@outer", 0},
		{"completed inner event", "RETURN WAITFOR EVENT (WAITFOR EVENT 'inner' IN @s) @outer", "@outer", 0},
		{"mixed nesting", "RETURN WAITFOR EVENT `a${({x: [WAITFOR VALUE true]})}` @outer", "@outer", 0},
		{"inner parenthesis closer", "RETURN WAITFOR EVENT (WAITFOR EVENT IN) IN @s", ")", 1},
		{"inner array closer", "RETURN WAITFOR EVENT [WAITFOR EVENT IN] IN @s", "]", 1},
		{"inner object closer", "RETURN WAITFOR EVENT {x: WAITFOR EVENT IN} IN @s", "}", 1},
		{"inner interpolation closer", "RETURN WAITFOR EVENT `a${WAITFOR EVENT IN}` IN @s", "}", 1},
		{"active predicate wait", "RETURN WAITFOR EVENT (WAITFOR VALUE @bad) IN @s", "@bad", -1},
		{"unmatched enclosing opener", "RETURN WAITFOR EVENT (@bad) IN @s", "@bad", -1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, tokens := waitForInspectionTokens(tc.query, nil)
			offending := waitForTestTokenAt(t, tc.query, strings.Index(tc.query, tc.offender))
			want := -1
			event := 0
			for idx, token := range tokens {
				if token.GetTokenType() == fql.FqlLexerEvent {
					if event == tc.event {
						want = idx
					}

					event++
				}
			}

			if got := waitForEventOperandEventIndex(tokens, offending); got != want {
				t.Fatalf("event index = %d, want %d", got, want)
			}
		})
	}
}
