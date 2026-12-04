package math_test

import (
	"context"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/stdlib/math"

	. "github.com/smartystreets/goconvey/convey"
)

func TestExp2(t *testing.T) {
	callCtx := runtime.NewDirectCallContext(context.Background())
	Convey("Should return a value", t, func() {
		out, err := math.Exp2(callCtx, runtime.NewFloat(16))

		So(err, ShouldBeNil)
		So(out, ShouldEqual, 65536)

		_, err = math.Exp(callCtx, runtime.NewFloat(1))

		So(err, ShouldBeNil)
		//So(out.Compare(runtime.NewFloat(2)) == 1, ShouldBeTrue)

		out, err = math.Exp(callCtx, runtime.NewFloat(0))

		So(err, ShouldBeNil)
		So(out, ShouldEqual, 1)
	})
}
