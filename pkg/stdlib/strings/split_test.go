package strings_test

import (
	"context"
	"testing"

	. "github.com/smartystreets/goconvey/convey"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/stdlib/strings"
)

func TestSplit(t *testing.T) {
	callCtx := runtime.NewDirectCallContext(context.Background())
	Convey("When args are not passed", t, func() {
		Convey("It should return an error", func() {
			var err error
			_, err = strings.Split(callCtx)

			So(err, ShouldBeError)

			_, err = strings.Split(callCtx, runtime.NewString("foo"))

			So(err, ShouldBeError)
		})
	})

	Convey("Split('foo-bar-baz', '-' ) should return an array", t, func() {
		out, err := strings.Split(
			callCtx,
			runtime.NewString("foo-bar-baz"),
			runtime.NewString("-"),
		)

		So(err, ShouldBeNil)

		So(out.String(), ShouldEqual, `["foo","bar","baz"]`)
	})

	Convey("Split('foo-bar-baz', '-', 2) should return an array", t, func() {
		out, err := strings.Split(
			callCtx,
			runtime.NewString("foo-bar-baz"),
			runtime.NewString("-"),
			runtime.NewInt(2),
		)

		So(err, ShouldBeNil)

		So(out.String(), ShouldEqual, `["foo","bar-baz"]`)
	})
}
