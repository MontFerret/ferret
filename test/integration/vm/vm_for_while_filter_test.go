package vm_test

import (
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/vm"
	spec "github.com/MontFerret/ferret/v2/test/spec"
	. "github.com/MontFerret/ferret/v2/test/spec/exec"
)

func TestForWhileFilter(t *testing.T) {
	RunSpecs(t, []spec.Spec{
		Array(
			`
			RETURN FOR i WHILE UNTIL(5)
				FILTER i > 2
				RETURN i
		`,
			[]any{3, 4},
		),
		Array(
			`
			RETURN FOR i WHILE UNTIL(5)
				FILTER i > 1 AND i < 4
				RETURN i
		`,
			[]any{2, 3},
		),
		Array(
			`
			LET users = [
				{
					age: 31,
					gender: "m",
					name: "Josh"
				},
				{
					age: 29,
					gender: "f",
					name: "Mary"
				},
				{
					age: 36,
					gender: "m",
					name: "Peter"
				}
			]
			RETURN FOR i WHILE UNTIL(LENGTH(users))
				FILTER users[i].name =~ "r"
				RETURN users[i]
		`,
			[]any{map[string]any{"age": 29, "gender": "f", "name": "Mary"}, map[string]any{"age": 36, "gender": "m", "name": "Peter"}},
		),
		Array(
			`
					LET users = [
						{
							active: true,
							age: 31,
							gender: "m"
						},
						{
							active: true,
							age: 29,
							gender: "f"
						},
						{
							active: true,
							age: 36,
							gender: "m"
						}
					]
					RETURN FOR i WHILE UNTIL(LENGTH(users))
						LET u = users[i]
						FILTER u.active == true
						FILTER u.age < 35
						RETURN u
				`,
			[]any{map[string]any{"active": true, "gender": "m", "age": 31}, map[string]any{"active": true, "gender": "f", "age": 29}},
		),
		Array(
			`
			LET users = [
				{
					active: true,
					age: 31,
					gender: "m"
				},
				{
					active: true,
					age: 29,
					gender: "f"
				},
				{
					active: true,
					age: 36,
					gender: "m"
				},
				{
					active: false,
					age: 69,
					gender: "m"
				}
			]
			RETURN FOR i WHILE UNTIL(LENGTH(users))
				LET u = users[i]
				FILTER u.active
				RETURN u
				`,
			[]any{map[string]any{"active": true, "gender": "m", "age": 31}, map[string]any{"active": true, "gender": "f", "age": 29}, map[string]any{"active": true, "gender": "m", "age": 36}},
			"Should compile query with left side expression",
		),
		Array(
			`
			LET users = [
				{
					active: true,
					age: 31,
					gender: "m"
				},
				{
					active: true,
					age: 29,
					gender: "f"
				},
				{
					active: true,
					age: 36,
					gender: "m"
				},
				{
					active: false,
					age: 69,
					gender: "m"
				}
			]
			RETURN FOR i WHILE UNTIL(LENGTH(users))
				LET u = users[i]
				FILTER u.active == true
				LIMIT 2
				FILTER u.gender == "m"
				RETURN u
		`,
			[]any{map[string]any{"active": true, "gender": "m", "age": 31}},
			"Should compile query with multiple FILTER statements",
		),
		Array(`
			LET users = [
				{
					active: true,
					married: true,
					age: 31,
					gender: "m"
				},
				{
					active: true,
					married: false,
					age: 25,
					gender: "f"
				},
				{
					active: true,
					married: false,
					age: 36,
					gender: "m"
				},
				{
					active: false,
					married: true,
					age: 69,
					gender: "m"
				},
				{
					active: true,
					married: true,
					age: 45,
					gender: "f"
				}
			]
			RETURN FOR i WHILE UNTIL(LENGTH(users))
				LET u = users[i]
				FILTER u.active AND u.married
				RETURN u
`, []any{map[string]any{"active": true, "age": 31, "gender": "m", "married": true}, map[string]any{"active": true, "age": 45, "gender": "f", "married": true}},
			"Should compile query with multiple left side expression"),
		Array(`
LET users = [
				{
					active: true,
					married: true,
					age: 31,
					gender: "m"
				},
				{
					active: true,
					married: false,
					age: 25,
					gender: "f"
				},
				{
					active: true,
					married: false,
					age: 36,
					gender: "m"
				},
				{
					active: false,
					married: true,
					age: 69,
					gender: "m"
				},
				{
					active: true,
					married: true,
					age: 45,
					gender: "f"
				}
			]
			RETURN FOR i WHILE UNTIL(LENGTH(users))
				LET u = users[i]
				FILTER !u.active AND u.married
				RETURN u
`, []any{map[string]any{"active": false, "age": 69, "gender": "m", "married": true}},
			"Should compile query with multiple left side expression and with binary operator"),
		Array(`
		LET users = [
				{
					active: true,
					married: true,
					age: 31,
					gender: "m"
				},
				{
					active: true,
					married: false,
					age: 25,
					gender: "f"
				},
				{
					active: true,
					married: false,
					age: 36,
					gender: "m"
				},
				{
					active: false,
					married: true,
					age: 69,
					gender: "m"
				},
				{
					active: true,
					married: true,
					age: 45,
					gender: "f"
				}
			]
			RETURN FOR i WHILE UNTIL(LENGTH(users))
				LET u = users[i]
				FILTER !u.active AND !u.married
				RETURN u
`, []any{},
			"Should compile query with multiple left side expression and with binary operator 2"),
	}, vm.WithFunctionsRegistrar(spec.RegisterForWhileHelpers))
}
