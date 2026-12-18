package vm_test

import (
	"testing"

	parserd "github.com/MontFerret/ferret/v2/pkg/parser/diagnostics"
	"github.com/MontFerret/ferret/v2/test/spec"
	"github.com/MontFerret/ferret/v2/test/spec/assert"
	"github.com/MontFerret/ferret/v2/test/spec/compile"
	. "github.com/MontFerret/ferret/v2/test/spec/exec"
)

func TestNestedCollectWithConditionalSource(t *testing.T) {
	RunSpecsLevels(t, []spec.Spec{
		Array(`
			RETURN FOR x IN [1]
				FOR s IN [2] ?? []
					COLLECT k = s
					RETURN k
		`, []any{2}, "group a coalesced source"),
		Array(`
			RETURN FOR x IN [{w: [2, 2]}, {}, {w: [2]}]
				LET src = x.w ?? []
				FOR s IN src
					COLLECT k = s WITH COUNT INTO n
					RETURN n
		`, []any{2, 1}, "count each defaulted source independently"),
		Array(`
			RETURN FOR x IN [true, false]
				FOR s IN (x ? [2, 2] : [3])
					COLLECT k = s AGGREGATE total = SUM(s)
					RETURN total
		`, []any{4, 3}, "aggregate both branches of a ternary source"),
		Array(`
			RETURN FOR x IN [1]
				FOR u IN [{g: 1, a: 3}, {g: 1, a: 2}, {g: 2, a: 5}] ?? []
					COLLECT g = u.g AGGREGATE mn = MIN(u.a) INTO grp
					RETURN [g, mn, LENGTH(grp)]
		`, []any{[]any{1, 2, 2}, []any{2, 5, 1}}, "aggregate into groups over a coalesced source"),
	}, spec.AllOptimizationLevels()...)
}

func TestCollectAfterJumpToLoopStart(t *testing.T) {
	RunSpecsLevels(t, []spec.Spec{
		Array(`
			RETURN FOR u IN [3, 1, 2] ?? []
				COLLECT AGGREGATE mx = MAX(u) INTO grp
				RETURN [mx, LENGTH(grp)]
		`, []any{[]any{3, 3}}, "aggregate into a group in a single loop over a coalesced source"),
		Array(`
			LET src = [2, 1, 2]
			RETURN FOR i DO WHILE i < 2
				FOR s IN src
					COLLECT k = s
					RETURN [i, k]
		`, []any{[]any{0, 1}, []any{0, 2}, []any{1, 1}, []any{1, 2}}, "group at the start of a DO WHILE body"),
	}, spec.AllOptimizationLevels()...)
}

func TestForCollect(t *testing.T) {
	runSpecsAtAllLevels(t, []spec.Spec{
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
			RETURN FOR i IN users
				COLLECT gender = i.gender
				RETURN CONCAT(gender, "0")
`, []any{"f0", "m0"}),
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
			RETURN FOR i IN users
				COLLECT gender = i.gender
				RETURN {
					user: i,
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
			RETURN FOR i IN users
				LET x = "foo"
				COLLECT gender = i.gender
				RETURN {x, gender}
		`, assert.ExpectedError{Kind: parserd.NameError, Message: "Variable 'x' is not defined"}, "Should not have access to variables defined before COLLECT"),
		Array(`
			LET users = []
			RETURN FOR i IN users
				COLLECT gender = i.gender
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
			RETURN FOR i IN users
				COLLECT gender = i.gender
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
			RETURN FOR i IN users
				COLLECT ageGroup = FLOOR(i.age / 5)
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
			LET grouped = (FOR i IN users
				COLLECT gender = i.gender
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
			RETURN FOR i IN users
				COLLECT gender = i.gender, age = i.age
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
			RETURN FOR i IN users
				COLLECT gender = i.gender INTO values
				RETURN {
					gender,
					values
				}
`, []any{
			map[string]any{
				"gender": "f",
				"values": []any{
					map[string]any{
						"i": map[string]any{
							"active":  true,
							"age":     25,
							"gender":  "f",
							"married": false,
						},
					},
					map[string]any{
						"i": map[string]any{
							"active":  true,
							"age":     45,
							"gender":  "f",
							"married": true,
						},
					},
				},
			},
			map[string]any{
				"gender": "m",
				"values": []any{
					map[string]any{
						"i": map[string]any{
							"active":  true,
							"age":     31,
							"gender":  "m",
							"married": true,
						},
					},
					map[string]any{
						"i": map[string]any{
							"active":  true,
							"age":     36,
							"gender":  "m",
							"married": false,
						},
					},
					map[string]any{
						"i": map[string]any{
							"active":  false,
							"age":     69,
							"gender":  "m",
							"married": true,
						},
					},
				},
			},
		}, "Should create default projection"),
		Array(`
			LET users = [
				{ name: "a", age: 10 },
				{ name: "b", age: 20 }
			]
			RETURN FOR u IN users
				COLLECT group = "only" INTO values
				RETURN {
					group,
					values
				}
`, []any{
			map[string]any{
				"group": "only",
				"values": []any{
					map[string]any{
						"u": map[string]any{
							"name": "a",
							"age":  10,
						},
					},
					map[string]any{
						"u": map[string]any{
							"name": "b",
							"age":  20,
						},
					},
				},
			},
		}, "Should collect into a single group when key is constant"),
		Array(`
			LET users = []
			RETURN FOR i IN users
				COLLECT gender = i.gender INTO genders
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
			RETURN FOR i IN users
				COLLECT gender = i.gender INTO genders = { active: i.active }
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
			RETURN FOR i IN users
				COLLECT gender = i.gender, age = i.age INTO genders = { active: i.active }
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
			RETURN FOR i IN users
				LET married = i.married
				COLLECT gender = i.gender INTO genders KEEP married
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
			RETURN FOR i IN users
				LET married = i.married
				COLLECT gender = i.gender INTO genders KEEP married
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
			RETURN FOR i IN users
				LET married = i.married
				LET age = i.age
				COLLECT gender = i.gender INTO values KEEP married, age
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
			RETURN FOR i IN users
				LET married = "foo"
				COLLECT gender = i.gender INTO values KEEP married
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
			RETURN FOR i IN users
				LET married = "foo"
				LET age = "bar"
				COLLECT gender = i.gender INTO values KEEP married, age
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
			RETURN FOR i IN users
				LET bar = "foo"
				COLLECT gender = i.gender INTO values KEEP bar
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
			RETURN FOR i IN users
				LET bar = "foo"
				LET baz = "bar"
				COLLECT gender = i.gender INTO values KEEP bar, baz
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
			RETURN FOR i IN users
				COLLECT gender = i.gender WITH COUNT INTO numberOfUsers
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
			RETURN FOR i IN users
				COLLECT gender = i.gender WITH COUNT INTO numberOfUsers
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
			RETURN FOR i IN users
				COLLECT WITH COUNT INTO numberOfUsers
				RETURN numberOfUsers
		`, []any{
				5,
			}, "Should just count the number of items in the source"),
		Array(
			`LET users = []
			RETURN FOR i IN users
				COLLECT WITH COUNT INTO numberOfUsers
				RETURN numberOfUsers
		`, []any{
				0,
			}, "Should return 0 when there are no items in the source"),
	})
}

func TestFilterBeforeCollect(t *testing.T) {
	// Reject only the second visit so a restarted iterator produces extra rows instead of hanging.
	RunSpecsLevels(t, []spec.Spec{
		Array(`
			VAR visits = 0
			RETURN FOR a IN [1]
				FOR b IN [3, 2, 1]
					visits += 1
					FILTER visits != 2
					COLLECT k = b
					RETURN k
		`, []any{1, 3}, "rejected rows advance the inner iterator"),
		Array(`
			VAR visits = 0
			RETURN FOR b IN [3, 2, 1]
				visits += 1
				FILTER visits != 2
				COLLECT k = b AGGREGATE total = SUM(b)
				RETURN [k, total]
		`, []any{[]any{1, 1}, []any{3, 3}}, "rejected rows advance a single loop with a grouped aggregate"),
	}, spec.AllOptimizationLevels()...)
}
