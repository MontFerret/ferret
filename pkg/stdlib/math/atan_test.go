package math_test

import (
	"context"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/stdlib/math"

	. "github.com/smartystreets/goconvey/convey"
)

func TestAtan(t *testing.T) {
	callCtx := runtime.NewDirectCallContext(context.Background())
	Convey("Should return arctangent value", t, func() {
		out, err := math.Atan(callCtx, runtime.NewInt(-1))

		So(err, ShouldBeNil)
		So(out, ShouldEqual, -0.7853981633974483)

		out, err = math.Atan(callCtx, runtime.NewInt(0))

		So(err, ShouldBeNil)
		So(out, ShouldEqual, 0)

		out, err = math.Atan(callCtx, runtime.NewInt(10))

		So(err, ShouldBeNil)
		So(out, ShouldEqual, 1.4711276743037345)
	})
}
