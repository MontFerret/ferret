package parser_test

import (
	"fmt"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/parser/fql"
)

func TestUnbracedForAcceptsParamAssignment(t *testing.T) {
	targets := []string{
		`x.@key`,
		`x?.@key`,
		`x.@FILTER`,
		`x.a.@key`,
		`x.@key.b`,
		`x.@key.@other`,
		`x?.@key?.@other`,
		`x[0].@key[1]`,
		`x?.[@key].@other`,
	}

	for _, target := range targets {
		for _, operator := range []string{"=", "+=", "-=", "*=", "/="} {
			for _, separator := range []string{" ", "\n"} {
				input := fmt.Sprintf(`RETURN FOR x IN [{}]%s%s %s 2 RETURN x`, separator, target, operator)

				t.Run(input, func(t *testing.T) {
					program, errors := parseQueryPayloadProgram(input)
					if errors.HasErrors() {
						t.Fatalf("unexpected parse errors:\n%s", errors.Errors().Format())
					}

					assignment := mustFindFirst[*fql.AssignmentStatementContext](t, program)
					if got := assignment.AssignmentTarget().GetText(); got != target {
						t.Fatalf("assignment target = %q, want %q", got, target)
					}

					if got := assignment.AssignmentOperator().GetText(); got != operator {
						t.Fatalf("assignment operator = %q, want %q", got, operator)
					}
				})
			}
		}
	}
}

func TestMalformedParamAssignmentDiagnostics(t *testing.T) {
	const loop = "RETURN FOR x IN [{}]\n"

	tests := []struct {
		target  string
		message string
		offset  int
	}{
		{target: `x.@`, message: "Unexpected token 'x'", offset: 0},
		{target: `x?.@`, message: "Unexpected token 'x'", offset: 0},
		{target: `x.@1`, message: "Unexpected token '.'", offset: 1},
		{target: `x.@"key"`, message: "Unexpected token '.'", offset: 1},
		{target: `x.@@key`, message: "Unexpected token '.'", offset: 1},
		{target: `x.@.b`, message: "Unexpected token 'x'", offset: 0},
		{target: `x.@key.`, message: "Unexpected token '.'", offset: 6},
		{target: `x.@key.@`, message: "Unexpected token 'x'", offset: 0},
	}

	for _, test := range tests {
		t.Run(test.target, func(t *testing.T) {
			_, errors := parseQueryPayloadProgram(loop + test.target + " = 2 RETURN x")
			if !errors.HasErrors() {
				t.Fatal("expected parse errors")
			}

			issue := errors.Errors().First()
			if issue.Message != test.message {
				t.Fatalf("message = %q, want %q", issue.Message, test.message)
			}

			if got, want := issue.Spans[0].Span.Start, len(loop)+test.offset; got != want {
				t.Fatalf("error start = %d, want %d", got, want)
			}
		})
	}
}
