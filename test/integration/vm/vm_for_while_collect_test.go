package vm_test

import (
	"testing"

	parserd "github.com/MontFerret/ferret/v2/pkg/parser/diagnostics"
	"github.com/MontFerret/ferret/v2/pkg/vm"
	spec "github.com/MontFerret/ferret/v2/test/spec"
	"github.com/MontFerret/ferret/v2/test/spec/assert"
	"github.com/MontFerret/ferret/v2/test/spec/compile"
	. "github.com/MontFerret/ferret/v2/test/spec/exec"
)

func TestForWhileCollect(t *testing.T) {
	runSpecsAtAllLevels(t, []spec.Spec{
		compile.Failure(`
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
				COLLECT gender = users[i].gender
				RETURN {
					user: users[i],
					gender: gender
				}
		`, assert.ExpectedError{Kind: parserd.NameError, Message: "Variable 'i' is not defined"}, "Should not have access to initial variables"),
		compile.Failure(`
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
				LET x = "foo"
				COLLECT gender = users[i].gender
				RETURN {x, gender}
		`, assert.ExpectedError{Kind: parserd.NameError, Message: "Variable 'x' is not defined"}, "Should not have access to variables defined before COLLECT"),
		Array(`
			LET users = []
			RETURN FOR i WHILE UNTIL(LENGTH(users))
				COLLECT gender = users[i].gender
				RETURN gender
		`,
			[]any{},
			"Should handle empty arrays gracefully"),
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
				COLLECT gender = users[i].gender
				RETURN gender
`, []any{"f", "m"}, "Should group result by a single key"),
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
				COLLECT ageGroup = FLOOR(users[i].age / 5)
				RETURN { ageGroup }
`, []any{
			map[string]int{"ageGroup": 5},
			map[string]int{"ageGroup": 6},
			map[string]int{"ageGroup": 7},
			map[string]int{"ageGroup": 9},
			map[string]int{"ageGroup": 13},
		}, "Should group result by a single key expression"),
		S(`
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
			LET grouped = (FOR i WHILE UNTIL(LENGTH(users))
				COLLECT gender = users[i].gender
				RETURN gender)
			RETURN grouped[0]
`, "f", "Should return correct group key by an index"),
		Array(
			`LET users = [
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
				COLLECT gender = users[i].gender, age = users[i].age
				RETURN {age, gender}
		`, []any{
				map[string]any{"age": 25, "gender": "f"},
				map[string]any{"age": 45, "gender": "f"},
				map[string]any{"age": 31, "gender": "m"},
				map[string]any{"age": 36, "gender": "m"},
				map[string]any{"age": 69, "gender": "m"},
			}, "Should group result by multiple keys"),
		Array(`
			LET users = [
				{
					active: true,
					age: 31,
					gender: "m",
					married: true
				},
				{
					active: true,
					age: 25,
					gender: "f",
					married: false
				},
				{
					active: true,
					age: 36,
					gender: "m",
					married: false
				},
				{
					active: false,
					age: 69,
					gender: "m",
					married: true
				},
				{
					active: true,
					age: 45,
					gender: "f",
					married: true
				}
			]
			RETURN FOR i WHILE UNTIL(LENGTH(users))
				COLLECT gender = users[i].gender INTO genders
				RETURN {
					gender,
					values: genders
				}
`, []any{
			map[string]any{
				"gender": "f",
				"values": []any{
					map[string]any{
						"i": 1,
					},
					map[string]any{
						"i": 4,
					},
				},
			},
			map[string]any{
				"gender": "m",
				"values": []any{
					map[string]any{
						"i": 0,
					},
					map[string]any{
						"i": 2,
					},
					map[string]any{
						"i": 3,
					},
				},
			},
		}, "Should create default projection"),
		Array(`
			LET users = []
			RETURN FOR i WHILE UNTIL(LENGTH(users))
				COLLECT gender = users[i].gender INTO genders
				RETURN {
					gender,
					values: genders
				}
`, []any{}, "COLLECT gender = i.gender INTO genders: should return an empty array when source is empty"),
		Array(
			`LET users = [
				{
					active: true,
					age: 31,
					gender: "m",
					married: true
				},
				{
					active: true,
					age: 25,
					gender: "f",
					married: false
				},
				{
					active: true,
					age: 36,
					gender: "m",
					married: false
				},
				{
					active: false,
					age: 69,
					gender: "m",
					married: true
				},
				{
					active: true,
					age: 45,
					gender: "f",
					married: true
				}
			]
			RETURN FOR i WHILE UNTIL(LENGTH(users))
				COLLECT gender = users[i].gender INTO genders = { active: users[i].active }
				RETURN {
					gender,
					values: genders
				}
		`, []any{
				map[string]any{
					"gender": "f",
					"values": []any{
						map[string]any{"active": true},
						map[string]any{"active": true},
					},
				},
				map[string]any{
					"gender": "m",
					"values": []any{
						map[string]any{"active": true},
						map[string]any{"active": true},
						map[string]any{"active": false},
					},
				},
			}, "Should create custom projection"),
		Array(
			`LET users = [
				{
					active: true,
					age: 31,
					gender: "m",
					married: true
				},
				{
					active: true,
					age: 25,
					gender: "f",
					married: false
				},
				{
					active: true,
					age: 36,
					gender: "m",
					married: false
				},
				{
					active: false,
					age: 69,
					gender: "m",
					married: true
				},
				{
					active: true,
					age: 45,
					gender: "f",
					married: true
				}
			]
			RETURN FOR i WHILE UNTIL(LENGTH(users))
				COLLECT gender = users[i].gender, age = users[i].age INTO genders = { active: users[i].active }
				RETURN {
					age,
					gender,
					values: genders
				}
		`, []any{
				map[string]any{
					"age":    25,
					"gender": "f",
					"values": []any{
						map[string]any{"active": true},
					},
				},
				map[string]any{
					"age":    45,
					"gender": "f",
					"values": []any{
						map[string]any{"active": true},
					},
				},
				map[string]any{
					"age":    31,
					"gender": "m",
					"values": []any{
						map[string]any{"active": true},
					},
				},
				map[string]any{
					"age":    36,
					"gender": "m",
					"values": []any{
						map[string]any{"active": true},
					},
				},
				map[string]any{
					"age":    69,
					"gender": "m",
					"values": []any{
						map[string]any{"active": false},
					},
				},
			}, "Should create custom projection grouped by multiple keys"),
		Array(`
LET users = [
				{
					active: true,
					age: 31,
					gender: "m",
					married: true
				},
				{
					active: true,
					age: 25,
					gender: "f",
					married: false
				},
				{
					active: true,
					age: 36,
					gender: "m",
					married: false
				},
				{
					active: false,
					age: 69,
					gender: "m",
					married: true
				},
				{
					active: true,
					age: 45,
					gender: "f",
					married: true
				}
			]
			RETURN FOR i WHILE UNTIL(LENGTH(users))
				LET married = users[i].married
				COLLECT gender = users[i].gender INTO genders KEEP married
				RETURN {
					gender,
					values: genders
				}
`, []any{
			map[string]any{
				"gender": "f",
				"values": []any{
					map[string]any{"married": false},
					map[string]any{"married": true},
				},
			},
			map[string]any{
				"gender": "m",
				"values": []any{
					map[string]any{"married": true},
					map[string]any{"married": false},
					map[string]any{"married": true},
				},
			},
		}, "Should create default projection with default KEEP"),
		Array(`
			LET users = []
			RETURN FOR i WHILE UNTIL(LENGTH(users))
				LET married = users[i].married
				COLLECT gender = users[i].gender INTO genders KEEP married
				RETURN {
					gender,
					values: genders
				}
`, []any{}, "COLLECT gender = i.gender INTO genders KEEP married: Should return an empty array when source is empty"),
		Array(`
LET users = [
				{
					active: true,
					age: 31,
					gender: "m",
					married: true
				},
				{
					active: true,
					age: 25,
					gender: "f",
					married: false
				},
				{
					active: true,
					age: 36,
					gender: "m",
					married: false
				},
				{
					active: false,
					age: 69,
					gender: "m",
					married: true
				},
				{
					active: true,
					age: 45,
					gender: "f",
					married: true
				}
			]
			RETURN FOR i WHILE UNTIL(LENGTH(users))
				LET married = users[i].married
				LET age = users[i].age
				COLLECT gender = users[i].gender INTO values KEEP married, age
				RETURN {
					gender,
					values
				}
`, []any{
			map[string]any{
				"gender": "f",
				"values": []any{
					map[string]any{
						"married": false,
						"age":     25,
					},
					map[string]any{
						"married": true,
						"age":     45,
					},
				},
			},
			map[string]any{
				"gender": "m",
				"values": []any{
					map[string]any{
						"married": true,
						"age":     31,
					},
					map[string]any{
						"married": false,
						"age":     36,
					},
					map[string]any{
						"married": true,
						"age":     69,
					},
				},
			},
		}, "Should create default projection with default KEEP using multiple keys"),
		Array(`
LET users = [
				{
					active: true,
					age: 31,
					gender: "m",
					married: true
				},
				{
					active: true,
					age: 25,
					gender: "f",
					married: false
				},
				{
					active: true,
					age: 36,
					gender: "m",
					married: false
				},
				{
					active: false,
					age: 69,
					gender: "m",
					married: true
				},
				{
					active: true,
					age: 45,
					gender: "f",
					married: true
				}
			]
			RETURN FOR i WHILE UNTIL(LENGTH(users))
				LET married = "foo"
				COLLECT gender = users[i].gender INTO values KEEP married
				RETURN {
					gender,
					values
				}
`, []any{
			map[string]any{
				"gender": "f",
				"values": []any{
					map[string]any{"married": "foo"},
					map[string]any{"married": "foo"},
				},
			},
			map[string]any{
				"gender": "m",
				"values": []any{
					map[string]any{"married": "foo"},
					map[string]any{"married": "foo"},
					map[string]any{"married": "foo"},
				},
			},
		}, "Should create default projection with custom KEEP"),
		Array(`
LET users = [
				{
					active: true,
					age: 31,
					gender: "m",
					married: true
				},
				{
					active: true,
					age: 25,
					gender: "f",
					married: false
				},
				{
					active: true,
					age: 36,
					gender: "m",
					married: false
				},
				{
					active: false,
					age: 69,
					gender: "m",
					married: true
				},
				{
					active: true,
					age: 45,
					gender: "f",
					married: true
				}
			]
			RETURN FOR i WHILE UNTIL(LENGTH(users))
				LET married = "foo"
				LET age = "bar"
				COLLECT gender = users[i].gender INTO values KEEP married, age
				RETURN {
					gender,
					values
				}
`, []any{
			map[string]any{
				"gender": "f",
				"values": []any{
					map[string]any{
						"married": "foo",
						"age":     "bar",
					},
					map[string]any{
						"married": "foo",
						"age":     "bar",
					},
				},
			},
			map[string]any{
				"gender": "m",
				"values": []any{
					map[string]any{
						"married": "foo",
						"age":     "bar",
					},
					map[string]any{
						"married": "foo",
						"age":     "bar",
					},
					map[string]any{
						"married": "foo",
						"age":     "bar",
					},
				},
			},
		}, "Should create default projection with custom KEEP using multiple keys"),
		Array(`
LET users = [
				{
					active: true,
					age: 31,
					gender: "m",
					married: true
				},
				{
					active: true,
					age: 25,
					gender: "f",
					married: false
				},
				{
					active: true,
					age: 36,
					gender: "m",
					married: false
				},
				{
					active: false,
					age: 69,
					gender: "m",
					married: true
				},
				{
					active: true,
					age: 45,
					gender: "f",
					married: true
				}
			]
			RETURN FOR i WHILE UNTIL(LENGTH(users))
				LET bar = "foo"
				COLLECT gender = users[i].gender INTO values KEEP bar
				RETURN {
					gender,
					values
				}
`, []any{
			map[string]any{
				"gender": "f",
				"values": []any{
					map[string]any{"bar": "foo"},
					map[string]any{"bar": "foo"},
				},
			},
			map[string]any{
				"gender": "m",
				"values": []any{
					map[string]any{"bar": "foo"},
					map[string]any{"bar": "foo"},
					map[string]any{"bar": "foo"},
				},
			},
		}, "Should create default projection with custom KEEP with custom name"),
		Array(`
LET users = [
				{
					active: true,
					age: 31,
					gender: "m",
					married: true
				},
				{
					active: true,
					age: 25,
					gender: "f",
					married: false
				},
				{
					active: true,
					age: 36,
					gender: "m",
					married: false
				},
				{
					active: false,
					age: 69,
					gender: "m",
					married: true
				},
				{
					active: true,
					age: 45,
					gender: "f",
					married: true
				}
			]
			RETURN FOR i WHILE UNTIL(LENGTH(users))
				LET bar = "foo"
				LET baz = "bar"
				COLLECT gender = users[i].gender INTO values KEEP bar, baz
				RETURN {
					gender,
					values
				}
`, []any{
			map[string]any{
				"gender": "f",
				"values": []any{
					map[string]any{"bar": "foo", "baz": "bar"},
					map[string]any{"bar": "foo", "baz": "bar"},
				},
			},
			map[string]any{
				"gender": "m",
				"values": []any{
					map[string]any{"bar": "foo", "baz": "bar"},
					map[string]any{"bar": "foo", "baz": "bar"},
					map[string]any{"bar": "foo", "baz": "bar"},
				},
			},
		}, "Should create default projection with custom KEEP with multiple custom names"),
		Array(
			`LET users = [
				{
					active: true,
					age: 31,
					gender: "m",
					married: true
				},
				{
					active: true,
					age: 25,
					gender: "f",
					married: false
				},
				{
					active: true,
					age: 36,
					gender: "m",
					married: false
				},
				{
					active: false,
					age: 69,
					gender: "m",
					married: true
				},
				{
					active: true,
					age: 45,
					gender: "f",
					married: true
				}
			]
			RETURN FOR i WHILE UNTIL(LENGTH(users))
				COLLECT gender = users[i].gender WITH COUNT INTO numberOfUsers
				RETURN {
					gender,
					values: numberOfUsers
				}
		`, []any{
				map[string]any{
					"gender": "f",
					"values": 2,
				},
				map[string]any{
					"gender": "m",
					"values": 3,
				},
			}, "Should group and count result by a single key"),

		Array(
			`
			LET users = []
			RETURN FOR i WHILE UNTIL(LENGTH(users))
				COLLECT gender = users[i].gender WITH COUNT INTO numberOfUsers
				RETURN {
					gender,
					values: numberOfUsers
				}
		`, []any{}, "COLLECT gender = i.gender WITH COUNT INTO numberOfUsers: Should return empty array when source is empty"),
		Array(
			`LET users = [
				{
					active: true,
					age: 31,
					gender: "m",
					married: true
				},
				{
					active: true,
					age: 25,
					gender: "f",
					married: false
				},
				{
					active: true,
					age: 36,
					gender: "m",
					married: false
				},
				{
					active: false,
					age: 69,
					gender: "m",
					married: true
				},
				{
					active: true,
					age: 45,
					gender: "f",
					married: true
				}
			]
			RETURN FOR i WHILE UNTIL(LENGTH(users))
				COLLECT WITH COUNT INTO numberOfUsers
				RETURN numberOfUsers
		`, []any{
				5,
			}, "Should just count the number of items in the source"),
		Array(
			`
			LET users = []
			RETURN FOR i WHILE UNTIL(LENGTH(users))
				COLLECT WITH COUNT INTO numberOfUsers
				RETURN numberOfUsers
		`, []any{
				0,
			}, "Should return 0 when there are no items in the source"),
	}, vm.WithFunctionsRegistrar(spec.RegisterForWhileHelpers))
}
