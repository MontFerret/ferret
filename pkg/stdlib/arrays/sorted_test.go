package arrays_test

import (
	"context"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/runtime"

	. "github.com/smartystreets/goconvey/convey"

	"github.com/MontFerret/ferret/v2/pkg/stdlib/arrays"
)

func TestSorted(t *testing.T) {
	callCtx := runtime.NewDirectCallContext(context.Background())
	Convey("Should sort numbers", t, func() {
		arr := runtime.NewArrayWith(
			runtime.NewInt(3),
			runtime.NewInt(1),
			runtime.NewInt(6),
			runtime.NewInt(2),
			runtime.NewInt(5),
			runtime.NewInt(4),
		)

		out, err := arrays.Sorted(callCtx, arr)

		So(err, ShouldBeNil)
		So(out.String(), ShouldEqual, "[1,2,3,4,5,6]")
	})

	Convey("Should sort strings", t, func() {
		arr := runtime.NewArrayWith(
			runtime.NewString("b"),
			runtime.NewString("c"),
			runtime.NewString("a"),
			runtime.NewString("d"),
			runtime.NewString("e"),
			runtime.NewString("f"),
		)

		out, err := arrays.Sorted(callCtx, arr)

		So(err, ShouldBeNil)
		So(out.String(), ShouldEqual, `["a","b","c","d","e","f"]`)
	})

	Convey("Should return empty array", t, func() {
		arr := runtime.NewArrayWith()

		out, err := arrays.Sorted(callCtx, arr)

		So(err, ShouldBeNil)
		So(out.String(), ShouldEqual, `[]`)
	})
}
