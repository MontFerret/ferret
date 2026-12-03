package assert

import (
	"fmt"
	"reflect"
	"testing"
)

var (
	ShouldBeNil              = NewUnaryAssertion(Nil)
	ShouldNotBeNil           = NewUnaryAssertion(NotNil)
	ShouldMatchError         = NewBinaryAssertion(ErrorIs)
	ShouldHaveErrorMessage   = NewBinaryAssertion(ErrorMessage)
	ShouldBeDiagnosticError  = NewBinaryAssertion(DiagnosticError)
	ShouldBeDiagnosticErrors = NewBinaryAssertion(DiagnosticErrors)
	ShouldEqual              = NewBinaryAssertion(Equal)
	ShouldHaveSameItems      = NewBinaryAssertion(HaveSameItems)
	ShouldEqualJSON          = NewBinaryAssertion(EqualJSON)
	ShouldNotReach           = func(t *testing.T, _ any, _ ...any) {
		t.Helper()

		t.Fatal("this assertion should not be reached")
	}
)

// ShouldBeError checks presence. Reject a supplied expectation instead of
// accidentally formatting an identity or message as an assertion description.
func ShouldBeError(t *testing.T, actual any, other ...any) {
	t.Helper()
	if len(other) != 0 && !(len(other) == 1 && other[0] == nil) {
		t.Fatal("error presence assertion takes no expected value")
	}
	ExpectThat(t, Error, actual)
}

func IsSameAssertion(a, b Assertion) bool {
	if a == nil || b == nil {
		return false
	}

	v1 := reflect.ValueOf(a)
	v2 := reflect.ValueOf(b)
	if v1.Kind() == reflect.Func && v2.Kind() == reflect.Func {
		return v1.Pointer() == v2.Pointer()
	}

	p1 := fmt.Sprintf("%T", a)
	p2 := fmt.Sprintf("%T", b)

	return p1 == p2
}
