package path_test

import (
	"context"
	"testing"

	. "github.com/smartystreets/goconvey/convey"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/stdlib/path"
)

func TestIsAbs(t *testing.T) {
	callCtx := runtime.NewDirectCallContext(context.Background())
	Convey("Wrong argument", t, func() {
		var err error
		_, err = path.IsAbs(callCtx, runtime.NewInt(0))

		So(err, ShouldBeError)
	})

	Convey("IsAbs('/ferret/bin/ferret') should return true", t, func() {
		out, _ := path.IsAbs(
			callCtx,
			runtime.NewString("/ferret/bin/ferret"),
		)

		So(out, ShouldEqual, runtime.True)
	})

	Convey("IsAbs('..') should return false", t, func() {
		out, _ := path.IsAbs(
			callCtx,
			runtime.NewString(".."),
		)

		So(out, ShouldEqual, runtime.False)
	})

	Convey("IsAbs('') should return false", t, func() {
		out, _ := path.IsAbs(
			callCtx,
			runtime.NewString(""),
		)

		So(out, ShouldEqual, runtime.False)
	})

	Convey("IsAbs('.') should return false", t, func() {
		out, _ := path.IsAbs(
			callCtx,
			runtime.NewString("."),
		)

		So(out, ShouldEqual, runtime.False)
	})

	Convey("IsAbs('./path') should return false", t, func() {
		out, _ := path.IsAbs(
			callCtx,
			runtime.NewString("./path"),
		)

		So(out, ShouldEqual, runtime.False)
	})

	Convey("IsAbs('/home/user') should return true", t, func() {
		out, _ := path.IsAbs(
			callCtx,
			runtime.NewString("/home/user"),
		)

		So(out, ShouldEqual, runtime.True)
	})
}
