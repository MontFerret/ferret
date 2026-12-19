package main

import (
	"compress/gzip"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"regexp"
	"strings"
)

type (
	event struct{ Action, Package, Test, Output, OutputType string }
	run   struct {
		id                        string
		tests, packages, failures map[string]string
		parents, failingChild     map[string]bool
	}
)

func load(id, path string) run {
	f, err := os.Open(path)
	must(err)
	defer f.Close()
	z, err := gzip.NewReader(f)
	must(err)
	defer z.Close()
	r, err := decode(id, z)
	must(err)
	return r
}

func decode(id string, in io.Reader) (run, error) {
	r := run{id, map[string]string{}, map[string]string{}, map[string]string{}, map[string]bool{}, map[string]bool{}}
	dec := json.NewDecoder(in)
	for {
		var ev event
		err := dec.Decode(&ev)
		if err == io.EOF {
			break
		}
		if err != nil {
			return r, err
		}
		p := strings.TrimPrefix(ev.Package, "github.com/MontFerret/ferret/v2/")
		k := p + " " + ev.Test
		target := r.tests
		if ev.Test == "" {
			target = r.packages
			k = p
		}
		switch ev.Action {
		case "build-fail":
			return r, fmt.Errorf("build failed in %s", p)
		case "start", "run":
			if target[k] != "" {
				return r, fmt.Errorf("repeated start %q", k)
			}
			target[k] = "incomplete"
		case "pass", "fail", "skip":
			if target[k] != "incomplete" {
				return r, fmt.Errorf("%s unmatched terminal %q", id, k)
			}
			target[k] = ev.Action
			if ev.Test != "" {
				for i := strings.LastIndex(ev.Test, "/"); i >= 0; i = strings.LastIndex(ev.Test[:i], "/") {
					parent := p + " " + ev.Test[:i]
					r.parents[parent] = true
					if ev.Action == "fail" {
						r.failingChild[parent] = true
					}
				}
			}
		case "output":
			if ev.Test != "" && ev.OutputType != "frame" {
				r.failures[k] += ev.Output
			}
		}
	}
	if len(r.packages) == 0 || len(r.tests) == 0 {
		return r, fmt.Errorf("empty selection %s", id)
	}
	for _, out := range []map[string]string{r.tests, r.packages} {
		for k, v := range out {
			if v == "incomplete" {
				return r, fmt.Errorf("%s incomplete %s", id, k)
			}
		}
	}
	for k, t := range r.failures {
		if r.tests[k] == "fail" {
			r.failures[k] = normalize(t)
		} else {
			delete(r.failures, k)
		}
	}
	return r, nil
}

var noise = regexp.MustCompile(`0x[0-9a-f]+|goroutine [0-9]+|\([0-9.]+s\)|\S*/(G|MG|J|X|M|B0)/(pkg|test)/`)
var location = regexp.MustCompile(`(\.go):[0-9]+:`)

func normalize(s string) string {
	s = noise.ReplaceAllString(s, "~")
	return strings.Join(strings.Fields(s), " ")
}

func role(r run, k string) string {
	if r.tests[k] != "fail" {
		return "-"
	}
	if !r.parents[k] {
		return "leaf"
	}
	if r.failures[k] != "" {
		if r.failingChild[k] {
			return "parent-output+failed-child"
		}
		return "own-parent"
	}
	if r.failingChild[k] {
		return "propagated"
	}
	return "unverified-parent"
}

func delta(a, b run, k string) string {
	x, y := a.tests[k], b.tests[k]
	switch {
	case x == "" && y == "":
		return "both-absent"
	case y == "":
		return "missing-" + x
	case x == "":
		return "new-" + y
	case x != y:
		return x + "-to-" + y
	case y != "fail":
		return "same-" + y
	case role(a, k) != role(b, k):
		return "fail-role-change"
	case a.failures[k] == b.failures[k]:
		return "same-fail"
	case location.ReplaceAllString(a.failures[k], "$1:") == location.ReplaceAllString(b.failures[k], "$1:"):
		return "fail-line-shift"
	default:
		return "fail-text-change"
	}
}
