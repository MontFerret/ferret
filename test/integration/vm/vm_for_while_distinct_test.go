package vm_test

import (
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/vm"
	spec "github.com/MontFerret/ferret/v2/test/spec"
	. "github.com/MontFerret/ferret/v2/test/spec/exec"
)

func TestForWhileDistinct(t *testing.T) {
	RunSpecs(t, []spec.Spec{
		Array(
			`LET arr = [ 1, 2, 3, 4, 1, 3 ]
			 RETURN FOR i WHILE UNTIL(LENGTH(arr))
				RETURN DISTINCT arr[i]
		`,
			[]any{1, 2, 3, 4},
		),
		Array(
			`LET arr = ["foo", "bar", "qaz", "foo", "abc", "bar"]
			 RETURN FOR i WHILE UNTIL(LENGTH(arr))
				RETURN DISTINCT arr[i]
		`,
			[]any{"foo", "bar", "qaz", "abc"},
		),
		Array(
			`LET arr = [["foo"], ["bar"], ["qaz"], ["foo"], ["abc"], ["bar"]]
			 RETURN FOR i WHILE UNTIL(LENGTH(arr))
				RETURN DISTINCT arr[i]
		`,
			[]any{[]any{"foo"}, []any{"bar"}, []any{"qaz"}, []any{"abc"}},
		),
		Array(`
			LET strs = ["foo", "bar", "qaz", "foo", "abc", "bar"]

			RETURN FOR i WHILE UNTIL(LENGTH(strs))
				SORT strs[i]
				RETURN DISTINCT strs[i]
`, []any{"abc", "bar", "foo", "qaz"}, "Should sort and respect DISTINCT keyword"),
		Array(
			`
			LET arr = [ 1, 1, 2, 3, 4, 1, 3 ]
			RETURN FOR i WHILE UNTIL(LENGTH(arr))
				LIMIT 2
				RETURN DISTINCT arr[i]
		`,
			[]any{1}),
		Array(
			`
			LET arr = [ 1, 1, 1, 3, 4, 1, 3 ]
			RETURN FOR i WHILE UNTIL(LENGTH(arr))
				LIMIT 1, 2
				RETURN DISTINCT arr[i]
		`,
			[]any{1}),
		Array(
			`
			LET arr = [ 1, 2, 3, 4, 1, 3, 3, 4 ]
			RETURN FOR i WHILE UNTIL(LENGTH(arr))
				FILTER arr[i] > 2
				RETURN DISTINCT arr[i]
		`,
			[]any{3, 4},
		),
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
				RETURN DISTINCT {gender}
		`, []any{
				map[string]any{"gender": "f"},
				map[string]any{"gender": "m"},
			}),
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
				RETURN DISTINCT genders[0]
		`, []any{
				map[string]any{"active": true},
			}),
		Array(`
			LET users = [
				{
					active: true,
					age: 39,
					gender: "f",
					married: false
				},
				{
					active: true,
					age: 45,
					gender: "f",
					married: true
				},
				{
					active: true,
					age: 39,
					gender: "m",
					married: false
				},
				{
					active: false,
					age: 45,
					gender: "m",
					married: true
				}
			]
			RETURN FOR i WHILE UNTIL(LENGTH(users))
			  LET u = users[i]
			  COLLECT genderGroup = u.gender
			   AGGREGATE minAge = MIN(u.age), maxAge = MAX(u.age)

			  RETURN DISTINCT {
				minAge,
				maxAge
			  }
`, []any{
			map[string]any{"maxAge": 45, "minAge": 39},
		}, "Should collect and aggregate values by a single key").Skip(),
		// Test DISTINCT with null values
		Array(`
			LET users = [
				{
					active: true,
					age: null,
					gender: "m"
				},
				{
					active: true,
					age: 25,
					gender: "f"
				},
				{
					active: true,
					age: null,
					gender: "m"
				},
				{
					active: false,
					age: 45,
					gender: "m"
				}
			]
			RETURN FOR i WHILE UNTIL(LENGTH(users))
				RETURN DISTINCT users[i].age
		`, []any{nil, 25, 45}, "Should handle null values with DISTINCT"),

		// Test DISTINCT with nested FOR loops
		Array(`
			LET departments = ["IT", "Marketing", "HR"]
			LET genders = ["m", "f"]

			RETURN FOR i WHILE UNTIL(LENGTH(departments))
				FOR j WHILE UNTIL(LENGTH(genders))
					LET dept = departments[i]
					LET gender = genders[j]
					RETURN DISTINCT { department: dept, gender }
		`, []any{
			map[string]any{"department": "IT", "gender": "m"},
			map[string]any{"department": "IT", "gender": "f"},
			map[string]any{"department": "Marketing", "gender": "m"},
			map[string]any{"department": "Marketing", "gender": "f"},
			map[string]any{"department": "HR", "gender": "m"},
			map[string]any{"department": "HR", "gender": "f"},
		}, "Should handle DISTINCT with nested FOR loops").Skip(),

		// Test DISTINCT with complex objects and nested properties
		Array(`
			LET users = [
				{
					name: "John",
					department: {
						name: "IT",
						location: "Building A"
					}
				},
				{
					name: "Jane",
					department: {
						name: "Marketing",
						location: "Building B"
					}
				},
				{
					name: "Bob",
					department: {
						name: "IT",
						location: "Building A"
					}
				},
				{
					name: "Alice",
					department: {
						name: "HR",
						location: "Building B"
					}
				}
			]
			RETURN FOR i WHILE UNTIL(LENGTH(users))
				RETURN DISTINCT users[i].department
		`, []any{
			map[string]any{"name": "IT", "location": "Building A"},
			map[string]any{"name": "Marketing", "location": "Building B"},
			map[string]any{"name": "HR", "location": "Building B"},
		}, "Should handle DISTINCT with complex objects and nested properties"),

		// Test DISTINCT with calculated values
		Array(`
			LET users = [
				{ age: 25 },
				{ age: 32 },
				{ age: 45 },
				{ age: 26 },
				{ age: 31 }
			]
			RETURN FOR i WHILE UNTIL(LENGTH(users))
				RETURN DISTINCT FLOOR(users[i].age / 10) * 10
		`, []any{20, 30, 40}, "Should handle DISTINCT with calculated values"),

		// Test DISTINCT with empty arrays
		Array(`
			LET emptyArray = []
			RETURN FOR i WHILE UNTIL(LENGTH(emptyArray))
				RETURN DISTINCT emptyArray[i]
		`, []any{}, "Should handle DISTINCT with empty arrays"),

		// Test DISTINCT with SORT BY multiple fields
		Array(`
			LET users = [
				{ name: "John", age: 30, gender: "m" },
				{ name: "Jane", age: 25, gender: "f" },
				{ name: "Bob", age: 30, gender: "m" },
				{ name: "Alice", age: 35, gender: "f" },
				{ name: "Mike", age: 25, gender: "m" }
			]
			RETURN FOR i WHILE UNTIL(LENGTH(users))
				LET u = users[i]
				SORT u.age DESC, u.gender
				RETURN DISTINCT users[i].age
		`, []any{35, 30, 25}, "Should handle DISTINCT with SORT BY multiple fields"),

		// Test DISTINCT with multiple levels of nesting
		Array(`
			LET departments = ["IT", "Marketing", "HR"]
			LET genders = ["m", "f"]
			LET statuses = ["active", "inactive"]

			RETURN FOR i WHILE UNTIL(LENGTH(departments))
				LET dept = departments[i]
				FOR j WHILE UNTIL(LENGTH(genders))
					LET gender = genders[j]
					FOR k WHILE UNTIL(LENGTH(statuses))
						RETURN DISTINCT {
							department: dept,
							gender: gender
						}
		`, []any{
			map[string]any{"department": "IT", "gender": "m"},
			map[string]any{"department": "IT", "gender": "f"},
			map[string]any{"department": "Marketing", "gender": "m"},
			map[string]any{"department": "Marketing", "gender": "f"},
			map[string]any{"department": "HR", "gender": "m"},
			map[string]any{"department": "HR", "gender": "f"},
		}, "Should handle DISTINCT with multiple levels of nesting").Skip(),

		// Test DISTINCT with multiple levels of nesting
		Array(`
			LET departments = ["IT", "Marketing", "HR"]
			LET genders = ["m", "f"]
			LET statuses = ["active", "inactive"]

			RETURN FOR i WHILE UNTIL(LENGTH(departments))
				LET dept = departments[i]
				SORT dept
				FOR j WHILE UNTIL(LENGTH(genders))
					LET gender = genders[j]
					SORT gender
					FOR k WHILE UNTIL(LENGTH(statuses))
						LET status = statuses[k]
						SORT status
						RETURN DISTINCT {
							department: dept,
							gender: gender
						}
		`, []any{
			map[string]any{"department": "HR", "gender": "f"},
			map[string]any{"department": "HR", "gender": "m"},
			map[string]any{"department": "IT", "gender": "f"},
			map[string]any{"department": "IT", "gender": "m"},
			map[string]any{"department": "Marketing", "gender": "f"},
			map[string]any{"department": "Marketing", "gender": "m"},
		}, "Should handle DISTINCT with multiple levels of nesting with SORT").Skip(),

		// Test DISTINCT with a combination of COLLECT, AGGREGATE, and DISTINCT
		Array(`
			LET users = [
				{ name: "John", department: "IT", age: 30 },
				{ name: "Jane", department: "Marketing", age: 25 },
				{ name: "Bob", department: "IT", age: 40 },
				{ name: "Alice", department: "HR", age: 35 },
				{ name: "Mike", department: "Marketing", age: 45 }
			]

			RETURN FOR i WHILE UNTIL(LENGTH(users))
				LET u = users[i]
				COLLECT dept = users[i].department
				AGGREGATE avgAge = AVERAGE(u.age)
				RETURN DISTINCT {
					department: dept,
					ageCategory: avgAge > 35 ? "Senior" : "Junior"
				}
		`, []any{
			map[string]any{"department": "HR", "ageCategory": "Junior"},
			map[string]any{"department": "IT", "ageCategory": "Junior"},
			map[string]any{"department": "Marketing", "ageCategory": "Junior"},
		}, "Should handle DISTINCT with a combination of COLLECT, AGGREGATE, and DISTINCT"),

		// Test DISTINCT with array comparison and sorting
		Array(`
			LET users = [
				{ name: "John", skills: ["JavaScript", "Python"] },
				{ name: "Jane", skills: ["Java", "C++"] },
				{ name: "Bob", skills: ["JavaScript", "Python"] },
				{ name: "Alice", skills: ["Python", "JavaScript"] }
			]

			RETURN FOR i WHILE UNTIL(LENGTH(users))
				SORT users[i].name
				RETURN DISTINCT SORTED(users[i].skills)
		`, []any{
			[]any{"JavaScript", "Python"},
			[]any{"C++", "Java"},
		}, "Should handle DISTINCT with array comparison and sorting"),
	}, vm.WithFunctionsRegistrar(spec.RegisterForWhileHelpers))
}
