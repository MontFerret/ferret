package math_test

import (
	"context"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/stdlib/math"

	. "github.com/smartystreets/goconvey/convey"
)

func TestAcos(t *testing.T) {
	callCtx := runtime.NewDirectCallContext(context.Background())
	Convey("Should return arccosine", t, func() {
		out, err := math.Acos(callCtx, runtime.NewInt(-1))

		So(err, ShouldBeNil)
		So(out, ShouldEqual, 3.141592653589793)

		out, err = math.Acos(callCtx, runtime.NewInt(0))

		So(err, ShouldBeNil)
		So(out, ShouldEqual, 1.5707963267948966)
	})
}
