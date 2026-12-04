package math_test

import (
	"context"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/stdlib/math"

	. "github.com/smartystreets/goconvey/convey"
)

func TestDegrees(t *testing.T) {
	callCtx := runtime.NewDirectCallContext(context.Background())
	Convey("Should return a value", t, func() {
		out, err := math.Degrees(callCtx, runtime.NewFloat(0.7853981633974483))

		So(err, ShouldBeNil)
		So(out, ShouldEqual, 45)

		out, err = math.Degrees(callCtx, runtime.NewFloat(3.141592653589793))

		So(err, ShouldBeNil)
		So(out, ShouldEqual, 180)
	})
}
