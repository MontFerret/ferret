package math_test

import (
	"context"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/stdlib/math"

	. "github.com/smartystreets/goconvey/convey"
)

func TestLog(t *testing.T) {
	callCtx := runtime.NewDirectCallContext(context.Background())
	Convey("Should return a value", t, func() {
		out, err := math.Log(callCtx, runtime.NewFloat(2.718281828459045))

		So(err, ShouldBeNil)
		So(out, ShouldEqual, 1)

		out, err = math.Log(callCtx, runtime.NewFloat(10))

		So(err, ShouldBeNil)
		So(out, ShouldEqual, 2.302585092994046)

		out, err = math.Log(callCtx, runtime.NewFloat(0))

		So(err, ShouldBeNil)
		So(runtime.Unwrap(runtime.IsInf(out.(runtime.Float), -1)), ShouldBeTrue)
	})
}
