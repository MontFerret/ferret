package math_test

import (
	"context"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/stdlib/math"

	. "github.com/smartystreets/goconvey/convey"
)

func TestTan(t *testing.T) {
	callCtx := runtime.NewDirectCallContext(context.Background())
	Convey("Should return tan value", t, func() {
		out, err := math.Tan(callCtx, runtime.NewFloat(10))

		So(err, ShouldBeNil)
		So(out, ShouldEqual, 0.6483608274590867)

		out, err = math.Tan(callCtx, runtime.NewInt(5))

		So(err, ShouldBeNil)
		So(out, ShouldEqual, -3.3805150062465854)

		out, err = math.Tan(callCtx, runtime.NewInt(0))

		So(err, ShouldBeNil)
		So(out, ShouldEqual, 0)
	})
}
