package providers

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	ferretnet "github.com/MontFerret/ferret/v2/pkg/net"
	ferrethttp "github.com/MontFerret/ferret/v2/pkg/net/http"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	httplib "github.com/MontFerret/ferret/v2/pkg/stdlib/io/net/http"
	"github.com/MontFerret/ferret/v2/pkg/vm"
)

func TestHTTP(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "body")
	}))
	defer server.Close()
	for _, limit := range []int64{4, 3} {
		counted := &countTransport{transport: server.Client().Transport}
		network, err := ferretnet.New(ferretnet.WithHTTPTransport(counted, ferrethttp.WithAllowLocalhost(true), ferrethttp.WithMaxResponseSize(limit)))
		if err != nil {
			t.Fatal(err)
		}
		ctx := ferretnet.WithNetwork(t.Context(), network)
		seen := false
		machine, env := fql(t, "RETURN observe(http::get(@url))", vm.WithParam("url", runtime.String(server.URL)), vm.WithFunctionsRegistrar(func(defs runtime.FunctionDefs) {
			defs.A1().Add("http::get", httplib.GET)
			defs.A1().Add("observe", func(_ runtime.CallContext, v runtime.Value) (runtime.Value, error) {
				seen = true
				if counted.closes.Load() != 1 {
					return nil, errors.New("response body still live in subsequent callback")
				}
				return v, nil
			})
		}))
		result, err := machine.Run(ctx, env)
		if limit == 4 {
			if err != nil || !seen {
				t.Fatalf("GET failed %v", err)
			}
			b := result.Root().(runtime.Binary)
			if err = result.Close(); err != nil {
				t.Fatal(err)
			}
			if string(b) != "body" {
				t.Fatalf("expected detached binary, got %q", b)
			}
		} else {
			var tooLarge *ferrethttp.ResponseBodyLimitError
			if seen || result != nil || !errors.As(err, &tooLarge) || tooLarge.Size != 4 || tooLarge.Limit != 3 {
				t.Fatalf("wrong overflow: %v", err)
			}
		}
		if counted.closes.Load() != 1 {
			t.Fatalf("body closes=%d", counted.closes.Load())
		}
		t.Logf("%s GET limit=%d response bytes=4 observed_by_next_callback=%t closes=1", mode, limit, seen)
	}
}
