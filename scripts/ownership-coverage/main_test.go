package main

import (
	"bytes"
	"io"
	"strings"
	"testing"
)

func TestOwnershipCorpus(t *testing.T) {
	cases := corpus()
	if err := validateCorpus(cases); err != nil {
		t.Fatal(err)
	}

	if validateCorpus(cases[1:]) == nil {
		t.Error("accepted a shorter corpus")
	}

	for _, mutate := range []func(*expectation){
		func(c *expectation) { c.key = cases[1].key },
		func(c *expectation) { c.id, c.variant = cases[1].id, cases[1].variant },
		func(c *expectation) { c.route = "legacy" },
	} {
		original := cases[0]
		mutate(&cases[0])
		if validateCorpus(cases) == nil {
			t.Errorf("accepted %+v", cases[0])
		}

		cases[0] = original
	}
}

func TestOwnershipReport(t *testing.T) {
	cases := []expectation{{testKey{"pkg", "TestMarker/source"}, "source", "direct", "managed", "borrowed"}}
	const (
		run      = `{"Action":"run","Package":"pkg","Test":"TestMarker/source"}` + "\n"
		proof    = `{"Action":"output","Package":"pkg","Test":"TestMarker/source","Output":"file.go:7: OWN.X3 managed borrowed rows=10,20 closes=0"}` + "\n"
		pass     = `{"Action":"pass","Package":"pkg","Test":"TestMarker/source"}` + "\n"
		complete = run + proof + pass
	)

	for _, tc := range []struct {
		name, stream, want string
		commandOK, qualify bool
	}{
		{"complete", complete, "passed=1", true, true},
		{"same rows wrong route", strings.NewReplacer("managed borrowed", "legacy iterator", "closes=0", "closes=1").Replace(complete), "legacy=1", true, false},
		{"wrong duty", strings.Replace(complete, "borrowed", "published", 1), "failed=1", true, false},
		{"missing", "", "unexecuted=1", true, false},
		{"other package", strings.ReplaceAll(complete, "pkg", "other"), "unexecuted=1", true, false},
		{"parent only", strings.ReplaceAll(complete, "TestMarker/source", "TestMarker"), "unexecuted=1", true, false},
		{"skipped", run + strings.Replace(pass, "pass", "skip", 1), "skipped", true, false},
		{"no events", run + pass, "unknown=1", true, false},
		{"before start", proof + run + pass, "unknown=1", true, false},
		{"after finish", run + pass + proof, "unknown=1", true, false},
		{"unexpected", complete + strings.ReplaceAll(complete, "pkg", "extra"), "qualified=false", true, false},
		{"duplicate", run + proof + proof + pass, "unknown=1", true, false},
		{"changed result", run + proof + strings.Replace(pass, "pass", "fail", 1) + pass, "passed=0", true, false},
		{"duplicate pass", complete + pass, "complete=0", true, false},
		{"repeated", complete + complete, "runs=2", true, false},
		{"interrupted", run + proof, "failed=1", true, false},
		{"named failure", run + proof + strings.Replace(pass, "pass", "fail", 1), "failed=1", true, false},
		{"command failure", complete, "qualified=false", false, false},
		{"build failed", `{"Action":"build-fail","Package":"pkg"}`, "unexecuted=1", false, false},
		{"malformed", complete + "not json", "qualified=false", true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out bytes.Buffer
			ok := report(&out, io.Discard, cases, []byte(tc.stream), tc.commandOK)
			if ok != tc.qualify || !strings.Contains(out.String(), tc.want) {
				t.Fatalf("qualified=%t want %t and %q in %s", ok, tc.qualify, tc.want, out.String())
			}
		})
	}
}
