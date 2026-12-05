package http_test

import (
	"encoding/json"
	"fmt"
	"io"
	h "net/http"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/runtime"

	"github.com/jarcoal/httpmock"

	. "github.com/smartystreets/goconvey/convey"

	"github.com/MontFerret/ferret/v2/pkg/stdlib/io/net/http"
)

func TestPOST(t *testing.T) {
	url := "https://api.montferret.io/users"

	type User struct {
		FirstName string `json:"first_name"`
		LastName  string `json:"last_name"`
	}

	Convey("Should successfully make request", t, func() {
		httpmock.Activate()
		defer httpmock.DeactivateAndReset()

		httpmock.RegisterResponder("POST", url,
			func(req *h.Request) (*h.Response, error) {
				data, err := io.ReadAll(req.Body)

				if err != nil {
					return nil, err
				}

				user := User{}

				err = json.Unmarshal(data, &user)

				if err != nil {
					return nil, err
				}

				if user.FirstName != "Rob" {
					return nil, fmt.Errorf("Expected FirstName to be Rob, but got %s", user.FirstName)
				}

				if user.LastName != "Pike" {
					return nil, fmt.Errorf("Expected LastName to be Pike, but got %s", user.LastName)
				}

				return httpmock.NewStringResponse(200, "OK"), nil
			})

		ctx := testNetworkContext(t)

		b, err := json.Marshal(User{
			FirstName: "Rob",
			LastName:  "Pike",
		})

		So(err, ShouldBeNil)

		out, err := http.POST(runtime.NewDirectCallContext(ctx), runtime.NewObjectWith(
			map[string]runtime.Value{
				"url":  runtime.NewString(url),
				"body": runtime.NewBinary(b),
			},
		))

		So(err, ShouldBeNil)
		//So(out.Type().ID(), ShouldEqual, types.Binary.ID())
		So(out.String(), ShouldEqual, "OK")
	})

	Convey("Should successfully make request with auto-marshalling to JSON", t, func() {
		httpmock.Activate()
		defer httpmock.DeactivateAndReset()

		httpmock.RegisterResponder("POST", url,
			func(req *h.Request) (*h.Response, error) {
				data, err := io.ReadAll(req.Body)

				if err != nil {
					return nil, err
				}

				user := User{}

				err = json.Unmarshal(data, &user)

				if err != nil {
					return nil, err
				}

				if user.FirstName != "Rob" {
					return nil, fmt.Errorf("Expected FirstName to be Rob, but got %s", user.FirstName)
				}

				if user.LastName != "Pike" {
					return nil, fmt.Errorf("Expected LastName to be Pike, but got %s", user.LastName)
				}

				return httpmock.NewStringResponse(200, "OK"), nil
			})

		ctx := testNetworkContext(t)

		j := runtime.NewObjectWith(
			map[string]runtime.Value{
				"first_name": runtime.NewString("Rob"),
				"last_name":  runtime.NewString("Pike"),
			},
		)

		out, err := http.POST(runtime.NewDirectCallContext(ctx), runtime.NewObjectWith(
			map[string]runtime.Value{
				"url":  runtime.NewString(url),
				"body": j,
			},
		))

		So(err, ShouldBeNil)
		//So(out.Type().ID(), ShouldEqual, types.Binary.ID())
		So(out.String(), ShouldEqual, "OK")
	})
}
