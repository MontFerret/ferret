package vm_test

import (
	"testing"

	spec "github.com/MontFerret/ferret/v2/test/spec"
	. "github.com/MontFerret/ferret/v2/test/spec/exec"
)

func TestParam(t *testing.T) {
	RunSpecs(t, []spec.Spec{
		ErrorStr(`RETURN @foo`, "missing parameter"),
		ErrorStr(`
FUNC read() => @foo
RETURN read()
`, "missing parameter"),
		S(`RETURN @str`, "bar", "Should return a value of a parameter"),
		S(`RETURN @int + @int`, 2, "Should return a sum of two parameters"),
		S(`RETURN @obj.str1 + @obj.str2`, "foobar", "Should return a concatenated string of two parameter properties"),
		Array(`RETURN FOR i IN @values1 RETURN i`, []any{1, 2, 3, 4}, "Should iterate over an array parameter"),
		Array(`RETURN FOR i IN @values2 SORT i RETURN i`, []any{"a", "b", "c", "d"}, "Should iterate over an object parameter"),
		Array(`RETURN FOR i IN @start..@end RETURN i`, []any{1, 2, 3, 4, 5}, "Should iterate over a range parameter"),
		S(`RETURN @obj.str1`, "foo", "Should be possible to use in member expression"),
	},
		spec.WithParam("str", "bar"),
		spec.WithParam("int", 1),
		spec.WithParam("bool", true),
		spec.WithParam("obj", map[string]interface{}{"str1": "foo", "str2": "bar"}),
		spec.WithParam("values1", []int{1, 2, 3, 4}),
		spec.WithParam("values2", map[string]interface{}{"a": "a", "b": "b", "c": "c", "d": "d"}),
		spec.WithParam("start", 1),
		spec.WithParam("end", 5),
	)
}

func TestParamAsPropertyName(t *testing.T) {
	for _, key := range []string{"a", "b"} {
		t.Run(key, func(t *testing.T) {
			param := spec.WithParam("key", key)
			want := map[string]any{key: 2}

			RunSpecsLevels(t, []spec.Spec{
				Array(`RETURN FOR x IN [{}] { x.@key = 2 RETURN x }`, []any{want}).Env(param),
				Array(`RETURN FOR x IN [{}] { x[@key] = 2 RETURN x }`, []any{want}).Env(param),
				Object(`RETURN { @key: 2 }`, want).Env(param),
				S(`LET x = { a: "a!", b: "b!" } RETURN x.@key`, key+"!").Env(param),
			}, spec.AllOptimizationLevels()...)
		})
	}

	RunSpecsLevels(t, []spec.Spec{
		ErrorStr(`RETURN FOR x IN [{}] { x.@key = 2 RETURN x }`, "missing parameter"),
	}, spec.AllOptimizationLevels()...)
}

func TestParamInNestedUdf(t *testing.T) {
	expr := `
FUNC outer() {
  FUNC middle() {
    FUNC inner() => @foo
    RETURN inner()
  }
  RETURN middle()
}
RETURN outer()
`

	RunSpecs(t, []spec.Spec{
		ErrorStr(expr, "missing parameter", "Should report missing parameter used only in nested UDF path"),
		S(expr, "bar", "Should resolve parameter in nested UDF path when provided").Env(spec.WithParam("foo", "bar")),
	},
	)
}

func TestParamUdfSlotAlignment(t *testing.T) {
	expr1 := `
LET x = @alpha
FUNC f() => @beta
RETURN x + f()
`

	RunSpecs(t, []spec.Spec{
		S(expr1, 30, "Should keep UDF @param slots aligned with program param ordering"),
	},
		spec.WithParam("alpha", 10),
		spec.WithParam("beta", 20),
	)

	expr2 := `
LET x = @alpha
FUNC f() => @beta
RETURN [x, f()]
`

	RunSpecs(t, []spec.Spec{
		Array(expr2, []any{1, 2}, "Should resolve different parameters in main body and UDF body"),
	},
		spec.WithParam("alpha", 1),
		spec.WithParam("beta", 2),
	)
}
