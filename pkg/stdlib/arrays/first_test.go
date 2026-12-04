package arrays_test

import (
	"context"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/runtime"

	. "github.com/smartystreets/goconvey/convey"

	"github.com/MontFerret/ferret/v2/pkg/stdlib/arrays"
)

func TestFirst(t *testing.T) {
	callCtx := runtime.NewDirectCallContext(context.Background())
	Convey("Should return a first element form a given array", t, func() {
		arr := runtime.NewArrayWith(
			runtime.NewInt(1),
			runtime.NewInt(2),
			runtime.NewInt(3),
			runtime.NewInt(4),
			runtime.NewInt(5),
		)

		out, err := arrays.First(callCtx, arr)

		So(err, ShouldBeNil)
		So(out, ShouldEqual, 1)
	})

	Convey("Should return NONE if a given array is empty", t, func() {
		arr := runtime.NewArray(0)

		out, err := arrays.First(callCtx, arr)

		So(err, ShouldBeNil)
		So(out, ShouldEqual, runtime.None)
	})
}
