package exec

import (
	"github.com/MontFerret/ferret/v2/test/spec"
	"github.com/MontFerret/ferret/v2/test/spec/assert"
)

func S(expression string, expected any, desc ...string) spec.Spec {
	return spec.NewSpec(expression, desc...).Expect().Exec(assert.ShouldEqual, expected)
}

// Native matches an open execution result against a typed Go literal.
func Native(expression string, expected any, desc ...string) spec.Spec {
	return spec.NewSpec(expression, desc...).Expect().ExecNative(expected)
}

func Nil(expression string, desc ...string) spec.Spec {
	return spec.NewSpec(expression, desc...).Expect().Exec(assert.ShouldBeNil)
}

func NotNil(expression string, desc ...string) spec.Spec {
	return spec.NewSpec(expression, desc...).Expect().Exec(assert.ShouldNotBeNil)
}

func Error(expression string, desc ...string) spec.Spec {
	return spec.NewSpec(expression, desc...).Expect().ExecError(assert.ShouldBeError)
}

func ErrorAs(expression string, expected error, desc ...string) spec.Spec {
	return spec.NewSpec(expression, desc...).Expect().ExecError(assert.ShouldMatchError, expected)
}

func ErrorStr(expression string, expected string, desc ...string) spec.Spec {
	return spec.NewSpec(expression, desc...).Expect().ExecError(assert.ShouldHaveErrorMessage, expected)
}

func Object(expression string, expected map[string]any, desc ...string) spec.Spec {
	s := spec.NewSpec(expression, desc...).Expect().Exec(shouldEqualEncodedJSON, expected)
	s.Exec.RawOutput = true
	return s
}

func Array(expression string, expected []any, desc ...string) spec.Spec {
	s := spec.NewSpec(expression, desc...).Expect().Exec(shouldEqualEncodedJSON, expected)
	s.Exec.RawOutput = true
	return s
}

func Items(expression string, expected ...any) spec.Spec {
	return spec.NewSpec(expression).Expect().Exec(assert.ShouldHaveSameItems, expected)
}

func Fn(expression string, assertion assert.Unary, desc ...string) spec.Spec {
	return spec.NewSpec(expression, desc...).Expect().Exec(assert.NewUnaryAssertion(assertion))
}

func JSON(expression string, expected string, desc ...string) spec.Spec {
	s := spec.NewSpec(expression, desc...).Expect().Exec(shouldEqualEncodedJSON, expected)
	s.Exec.RawOutput = true
	return s
}
