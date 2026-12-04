package math_test

import (
	"context"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/stdlib/math"

	. "github.com/smartystreets/goconvey/convey"
)

func TestCos(t *testing.T) {
	callCtx := runtime.NewDirectCallContext(context.Background())
	Convey("Should return a value", t, func() {
		out, err := math.Cos(callCtx, runtime.NewFloat(1))

		So(err, ShouldBeNil)
		So(out, ShouldEqual, 0.5403023058681398)

		out, err = math.Cos(callCtx, runtime.NewFloat(0))

		So(err, ShouldBeNil)
		So(out, ShouldEqual, 1)

		out, err = math.Cos(callCtx, runtime.NewFloat(-3.141592653589783))

		So(err, ShouldBeNil)
		So(out, ShouldEqual, -1)
	})
}
