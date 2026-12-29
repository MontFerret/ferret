package main

import (
	"fmt"
	"io"
	"strings"
	"testing"
)

type result struct{ test, outcome, output string }

func stream(results ...result) run {
	var b strings.Builder
	for _, r := range results {
		fmt.Fprintf(&b, `{"Action":"run","Package":"p","Test":%q}`+"\n", r.test)
		fmt.Fprintf(&b, `{"Action":"output","Package":"p","Test":%q,"Output":%q}`+"\n", r.test, r.output)
		fmt.Fprintf(&b, `{"Action":%q,"Package":"p","Test":%q}`+"\n", r.outcome, r.test)
	}
	return load(strings.NewReader(b.String()))
}

// Equal totals must not hide a different failing case or a different cause.
func TestCompareByIdentityAndCause(t *testing.T) {
	base := []result{{"TestA", "pass", ""}, {"TestB", "fail", "want 1 got 2 (0.01s) at 0xc000012345\n"}}
	for name, tc := range map[string]struct {
		cand  []result
		same  bool
		added bool
	}{
		"identical":      {cand: base, same: true},
		"added pass":     {cand: append(base[:2:2], result{"TestC", "pass", ""}), same: true, added: true},
		"added failure":  {cand: append(base[:2:2], result{"TestC", "fail", ""}), added: true},
		"added, missing": {cand: []result{base[0], {"TestC", "pass", ""}}, added: true},
		"noise only":     {cand: []result{base[0], {"TestB", "fail", "want 1 got 2 (0.37s) at 0xc000fedcba\n"}}, same: true},
		"swapped":        {cand: []result{{"TestA", "fail", "x"}, {"TestB", "pass", ""}}},
		"other cause":    {cand: []result{base[0], {"TestB", "fail", "want 1 got 3 (0.01s)\n"}}},
		"missing case":   {cand: base[:1]},
		"extra case":     {cand: append(base[:2:2], result{"TestC", "pass", ""})},
		"renamed leaf":   {cand: []result{base[0], {"TestB/x", "fail", base[1].output}}},
		"skipped not ok": {cand: []result{{"TestA", "skip", ""}, base[1]}},
	} {
		if got := compare(io.Discard, stream(base...), stream(tc.cand...), tc.added); got != tc.same {
			t.Errorf("%s: same=%v, want %v", name, got, tc.same)
		}
	}
}

func TestBuildFailureIsNeverEqual(t *testing.T) {
	broken := load(strings.NewReader("# p [build failed]\n"))
	if compare(io.Discard, broken, broken, true) {
		t.Fatal("two runs that did not build compared equal")
	}
}
