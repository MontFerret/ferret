package math_test

import (
	"context"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/stdlib/math"

	. "github.com/smartystreets/goconvey/convey"
)

func TestSin(t *testing.T) {
	callCtx := runtime.NewDirectCallContext(context.Background())
	Convey("Should return sin value", t, func() {
		out, err := math.Sin(callCtx, runtime.NewFloat(3.141592653589783/2))

		So(err, ShouldBeNil)
		So(out, ShouldEqual, 1)

		out, err = math.Sin(callCtx, runtime.NewInt(0))

		So(err, ShouldBeNil)
		So(out, ShouldEqual, 0)

		out, err = math.Sin(callCtx, runtime.NewFloat(-3.141592653589783/2))

		So(err, ShouldBeNil)
		So(out, ShouldEqual, -1)

		v, _ := math.Radians(callCtx, runtime.NewInt(270))

		out, err = math.Sin(callCtx, v)

		So(err, ShouldBeNil)
		So(out, ShouldEqual, -1)
	})
}
