package main

import (
	"strings"
	"testing"
)

func TestSameCountAndGenericChange(t *testing.T) {
	a := map[string]string{"shared": "int", "lost": "int", "same": "ok", "f": "func[T any](T)"}
	b := map[string]string{"shared": "int", "new": "int", "same": "ok", "f": "func[T comparable](T)"}
	var w strings.Builder
	if d := compare(&w, a, b); d != (delta{Added: 1, Removed: 1, Changed: 1, Same: 2}) {
		t.Fatal(d)
	}
	if !strings.Contains(w.String(), "remove\tlost\tint\t\n") || !strings.Contains(w.String(), "change\tf\tfunc[T any](T)\tfunc[T comparable](T)") {
		t.Fatal(w.String())
	}
}
