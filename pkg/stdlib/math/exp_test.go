package math_test

import (
	"context"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/stdlib/math"

	. "github.com/smartystreets/goconvey/convey"
)

func TestExp(t *testing.T) {
	callCtx := runtime.NewDirectCallContext(context.Background())
	Convey("Should return a value", t, func() {
		out, err := math.Exp(callCtx, runtime.NewFloat(1))

		So(err, ShouldBeNil)
		So(out, ShouldEqual, 2.718281828459045)

		_, err = math.Exp(callCtx, runtime.NewFloat(10))

		So(err, ShouldBeNil)
		//So(out.Compare(runtime.NewFloat(22026.46579480671)) == 1, ShouldBeTrue)

		out, err = math.Exp(callCtx, runtime.NewFloat(0))

		So(err, ShouldBeNil)
		So(out, ShouldEqual, 1)
	})
}
