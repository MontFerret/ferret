package main

import (
	"strings"
	"testing"
)

func TestParentAndMissing(t *testing.T) {
	raw := `{"Action":"start","Package":"p"}
{"Action":"run","Package":"p","Test":"A"}
{"Action":"run","Package":"p","Test":"A/foo/bar"}
{"Action":"pass","Package":"p","Test":"A/foo/bar"}
{"Action":"output","Package":"p","Test":"A","OutputType":"error","Output":"x.go:2: leaked"}
{"Action":"fail","Package":"p","Test":"A"}
{"Action":"fail","Package":"p"}`
	a, err := decode("a", strings.NewReader(raw))
	if err != nil || role(a, "p A") != "own-parent" || role(a, "p A/foo/bar") != "-" {
		t.Fatal(a, err)
	}
	b, err := decode("b", strings.NewReader(`{"Action":"start","Package":"p"}
{"Action":"run","Package":"p","Test":"A"}
{"Action":"pass","Package":"p","Test":"A"}
{"Action":"pass","Package":"p"}`))
	if err != nil || delta(a, b, "p A/foo/bar") != "missing-pass" || delta(b, a, "p A/foo/bar") != "new-pass" {
		t.Fatal(b, err)
	}
}

func TestIncompleteAndDuplicate(t *testing.T) {
	for _, s := range []string{``, `{"Action":"build-fail"}`, `{"Action":"start","Package":"p"}{"Action":"run","Package":"p","Test":"TestX"}{"Action":"fail","Package":"p"}`, `{"Action":"start","Package":"p"}{"Action":"start","Package":"p"}`} {
		if _, err := decode("case", strings.NewReader(s)); err == nil {
			t.Fatal(s)
		}
	}
}

func TestFailingChild(t *testing.T) {
	a, err := decode("a", strings.NewReader(`{"Action":"start","Package":"p"}
{"Action":"run","Package":"p","Test":"A"}
{"Action":"run","Package":"p","Test":"A/B"}
{"Action":"output","Package":"p","Test":"A","Output":"--- FAIL: A","OutputType":"frame"}
{"Action":"fail","Package":"p","Test":"A/B"}
{"Action":"fail","Package":"p","Test":"A"}
{"Action":"fail","Package":"p"}`))
	if err != nil || role(a, "p A") != "propagated" || role(a, "p A/B") != "leaf" {
		t.Fatal(a, err)
	}
}
