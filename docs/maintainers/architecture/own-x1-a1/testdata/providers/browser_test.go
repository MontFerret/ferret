package providers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/MontFerret/contrib/modules/web/html/drivers"
	"github.com/MontFerret/contrib/modules/web/html/drivers/cdp"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

// Launch a separate profile. Never attach to the default endpoint.
func browser(t *testing.T) (string, string) {
	t.Helper()
	executable := os.Getenv("XA1_BROWSER")
	if executable == "" {
		t.Skip("set XA1_BROWSER to an absolute Chromium-family executable path")
	}
	if !filepath.IsAbs(executable) {
		t.Fatal("expected absolute browser path")
	}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprint(w, "<!doctype html><html><body><div><span>inside</span></div></body></html>")
	}))
	t.Cleanup(server.Close)

	dir := t.TempDir()
	ctx, cancel := context.WithTimeout(t.Context(), 60*time.Second)
	cmd := exec.CommandContext(ctx, executable, "--headless=new", "--no-first-run", "--no-default-browser-check",
		"--disable-background-networking", "--disable-component-update", "--disable-sync", "--disable-extensions",
		"--remote-debugging-address=127.0.0.1", "--remote-debugging-port=0", "--user-data-dir="+dir, "about:blank")
	cmd.Cancel = func() error { return cmd.Process.Signal(os.Interrupt) }
	cmd.WaitDelay = 5 * time.Second
	if err := cmd.Start(); err != nil {
		cancel()
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cancel()
		_ = cmd.Wait()
	})

	for range 300 {
		raw, err := os.ReadFile(filepath.Join(dir, "DevToolsActivePort"))
		if err == nil {
			port, _, ok := strings.Cut(string(raw), "\n")
			if _, err := strconv.ParseUint(port, 10, 16); ok && err == nil {
				addr := "http://127.0.0.1:" + port
				var version struct{ Browser string }
				fetchJSON(t, addr+"/json/version", &version)
				t.Logf("browser=%s %s", filepath.Base(executable), version.Browser)
				return addr, server.URL
			}
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("browser startup timed out")
	return "", ""
}

func fetchJSON(t *testing.T, url string, dest any) {
	t.Helper()
	c := http.Client{Timeout: 3 * time.Second}
	response, err := c.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if err = json.NewDecoder(response.Body).Decode(dest); err != nil {
		t.Fatal(err)
	}
}

// Count fixture targets only. The profile starts with an unrelated blank tab.
func targets(t *testing.T, addr, origin string, want int) {
	t.Helper()
	n := 0
	for range 60 {
		var pages []struct{ URL, Type string }
		fetchJSON(t, addr+"/json/list", &pages)
		n = 0
		for _, page := range pages {
			if page.Type == "page" && strings.HasPrefix(page.URL, origin+"/") {
				n++
			}
		}
		if n == want {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("fixture targets=%d want %d", n, want)
}

func checkElement(t *testing.T, el drivers.HTMLElement, live bool) {
	t.Helper()
	body, err := el.MarshalJSON()
	if live && (err != nil || string(body) != `"inside"`) {
		t.Fatalf("live element body=%q err=%v", body, err)
	}
	if !live && !errors.Is(err, drivers.ErrDetached) {
		t.Fatalf("expected detached element, got body=%q err=%v", body, err)
	}
}

func TestProviderCDP(t *testing.T) {
	addr, origin := browser(t)
	for _, managed := range []bool{false, true} {
		t.Run(fmt.Sprintf("driver_cleanup=%v", managed), func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
			defer cancel()
			opts := []cdp.Option{cdp.WithAddress(addr)}
			if managed {
				opts = append(opts, cdp.WithAllowedOrigins(origin), cdp.WithManagedPageCleanup())
			}
			driver := cdp.New(opts...)
			defer driver.Close()
			page, err := driver.Open(ctx, drivers.Params{URL: origin + "/one"})
			if err != nil {
				t.Fatal(err)
			}
			defer page.Close()
			targets(t, addr, origin, 1)
			selectSpan := func() drivers.HTMLElement {
				node, err := page.GetMainFrame().QuerySelector(ctx, drivers.NewCSSSelector("span"))
				if err != nil {
					t.Fatal(err)
				}
				return node.(drivers.HTMLElement)
			}
			old := selectSpan()
			checkElement(t, old, true)
			stream, err := old.(runtime.Observable).Subscribe(ctx, runtime.Subscription{EventName: "click", Options: runtime.NewObject()})
			if err != nil {
				t.Fatal(err)
			}
			if err = stream.Close(); err != nil {
				t.Fatal(err)
			}
			if err = old.Close(); err != nil {
				t.Fatal(err)
			}
			checkElement(t, old, true)
			if err = page.(drivers.PageNavigationTarget).Navigate(ctx, runtime.String(origin+"/two")); err != nil {
				t.Fatal(err)
			}
			checkElement(t, old, false)
			next := selectSpan()
			checkElement(t, next, true)
			if err = page.Close(); err != nil {
				t.Fatal(err)
			}
			pending := 0
			if managed {
				pending = 1
			}
			targets(t, addr, origin, pending)
			if err = driver.Close(); err != nil {
				t.Fatal(err)
			}
			targets(t, addr, origin, 0)
			checkElement(t, next, false)
			t.Logf("element.Close retained usability, navigation invalidated old generation, DOM stream.Close succeeded, fixture targets open/page.Close/driver.Close=1/%d/0", pending)
		})
	}
}
