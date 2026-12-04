package math_test

import (
	"context"
	m "math"
	"testing"

	. "github.com/smartystreets/goconvey/convey"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/stdlib/math"
)

func TestPi(t *testing.T) {
	Convey("Should return Pi value", t, func() {
		out, err := math.Pi(runtime.NewDirectCallContext(context.Background()))

		So(err, ShouldBeNil)
		So(out, ShouldEqual, m.Pi)
	})
}
