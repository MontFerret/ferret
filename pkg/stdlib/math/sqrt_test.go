package math_test

import (
	"context"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/stdlib/math"

	. "github.com/smartystreets/goconvey/convey"
)

func TestSqrt(t *testing.T) {
	callCtx := runtime.NewDirectCallContext(context.Background())
	Convey("Should return square value", t, func() {
		out, err := math.Sqrt(callCtx, runtime.NewFloat(9))

		So(err, ShouldBeNil)
		So(out, ShouldEqual, 3)

		out, err = math.Sqrt(callCtx, runtime.NewInt(2))

		So(err, ShouldBeNil)
		So(out, ShouldEqual, 1.4142135623730951)

		out, err = math.Sqrt(callCtx, runtime.NewInt(0))

		So(err, ShouldBeNil)
		So(out, ShouldEqual, 0)

		// Test negative numbers
		out, err = math.Sqrt(callCtx, runtime.NewFloat(-4))

		So(err, ShouldBeNil)
		So(runtime.Unwrap(runtime.IsNaN(out.(runtime.Float))), ShouldBeTrue)
	})

	Convey("Should return error when value is not numeric", t, func() {
		out, err := math.Sqrt(callCtx, runtime.NewString("invalid"))

		So(err, ShouldNotBeNil)
		So(out, ShouldEqual, runtime.None)

		out, err = math.Sqrt(callCtx, runtime.None)

		So(err, ShouldNotBeNil)
		So(out, ShouldEqual, runtime.None)
	})
}
