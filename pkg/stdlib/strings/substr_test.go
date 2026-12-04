package strings_test

import (
	"context"
	"testing"

	. "github.com/smartystreets/goconvey/convey"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/stdlib/strings"
)

func TestSubstring(t *testing.T) {
	callCtx := runtime.NewDirectCallContext(context.Background())
	Convey("Substring('foobar', 3) should return 'bar'", t, func() {
		out, err := strings.Substring(
			callCtx,
			runtime.NewString("foobar"),
			runtime.NewInt(3),
		)

		So(err, ShouldBeNil)
		So(out.String(), ShouldEqual, "bar")
	})

	Convey("Substring('foobar', 3, 2) should return 'ba'", t, func() {
		out, err := strings.Substring(
			callCtx,
			runtime.NewString("foobar"),
			runtime.NewInt(3),
			runtime.NewInt(2),
		)

		So(err, ShouldBeNil)
		So(out.String(), ShouldEqual, "ba")
	})

	Convey("Substring('foobar', 3, 5) should return 'bar'", t, func() {
		out, err := strings.Substring(
			callCtx,
			runtime.NewString("foobar"),
			runtime.NewInt(3),
			runtime.NewInt(5),
		)

		So(err, ShouldBeNil)
		So(out.String(), ShouldEqual, "bar")
	})

	Convey("Edge cases", t, func() {
		Convey("Substring with negative offset", func() {
			out, err := strings.Substring(
				callCtx,
				runtime.NewString("foobar"),
				runtime.NewInt(-1),
			)

			So(err, ShouldBeNil)
			So(out.String(), ShouldEqual, "")
		})

		Convey("Substring with offset beyond string length", func() {
			out, err := strings.Substring(
				callCtx,
				runtime.NewString("foo"),
				runtime.NewInt(10),
			)

			So(err, ShouldBeNil)
			So(out.String(), ShouldEqual, "")
		})

		Convey("Substring with zero length", func() {
			out, err := strings.Substring(
				callCtx,
				runtime.NewString("foobar"),
				runtime.NewInt(2),
				runtime.NewInt(0),
			)

			So(err, ShouldBeNil)
			So(out.String(), ShouldEqual, "")
		})
	})
}

func TestLeft(t *testing.T) {
	callCtx := runtime.NewDirectCallContext(context.Background())
	Convey("Left('foobarfoobar', 3) should return 'foo'", t, func() {
		out, _ := strings.Left(
			callCtx,
			runtime.NewString("foobarfoobar"),
			runtime.NewInt(3),
		)

		So(out.String(), ShouldEqual, "foo")
	})

	Convey("Left('foobar', 10) should return 'foobar'", t, func() {
		out, _ := strings.Left(
			callCtx,
			runtime.NewString("foobar"),
			runtime.NewInt(10),
		)

		So(out.String(), ShouldEqual, "foobar")
	})
}

func TestRight(t *testing.T) {
	callCtx := runtime.NewDirectCallContext(context.Background())
	Convey("Right('foobarfoobar', 3) should return 'bar'", t, func() {
		out, _ := strings.Right(
			callCtx,
			runtime.NewString("foobarfoobar"),
			runtime.NewInt(3),
		)

		So(out.String(), ShouldEqual, "bar")
	})

	Convey("Right('foobar', 10) should return 'foobar'", t, func() {
		out, _ := strings.Right(
			callCtx,
			runtime.NewString("foobar"),
			runtime.NewInt(10),
		)

		So(out.String(), ShouldEqual, "foobar")
	})
}
