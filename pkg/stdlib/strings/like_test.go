package strings_test

import (
	"context"
	"testing"

	. "github.com/smartystreets/goconvey/convey"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/stdlib/strings"
)

func TestLike(t *testing.T) {
	callCtx := runtime.NewDirectCallContext(context.Background())
	Convey("When args are not passed", t, func() {
		Convey("It should return an error", func() {
			var err error
			_, err = strings.Like(callCtx)

			So(err, ShouldBeError)

			_, err = strings.Like(callCtx, runtime.NewString(""))

			So(err, ShouldBeError)
		})
	})

	Convey("Should return true when matches with ? pattern", t, func() {
		out, _ := strings.Like(
			callCtx,
			runtime.NewString("cart"),
			runtime.NewString("ca?t"),
		)

		So(out, ShouldEqual, runtime.True)
	})

	Convey("Should return true when matches with * pattern", t, func() {
		out, _ := strings.Like(
			callCtx,
			runtime.NewString("foo bar baz"),
			runtime.NewString("*bar*"),
		)

		So(out, ShouldEqual, runtime.True)
	})

	Convey("Should return false when matches with no caseInsensitive parameter", t, func() {
		out, _ := strings.Like(
			callCtx,
			runtime.NewString("FoO bAr BaZ"),
			runtime.NewString("fOo*bAz"),
		)

		So(out, ShouldEqual, runtime.False)
	})

	Convey("Should return true when matches with caseInsensitive parameter", t, func() {
		out, _ := strings.Like(
			callCtx,
			runtime.NewString("FoO bAr BaZ"),
			runtime.NewString("fOo*bAz"),
			runtime.True,
		)

		So(out, ShouldEqual, runtime.True)
	})
}
