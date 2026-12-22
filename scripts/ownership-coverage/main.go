// Command ownership-coverage replays the OWN.X3 tests and their strict UDF overlay.
package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
)

type (
	testEvent struct {
		Package, Test, Action, Output, ImportPath string
	}

	observation struct {
		result, route, duty, events string
		runs, records               int
		invalid                     bool
	}
)

func main() {
	race := flag.Bool("race", false, "run the same tests under the race detector")
	flag.Parse()
	cases := corpus()
	if err := validateCorpus(cases); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	var names []string
	seen := make(map[string]bool)
	for _, c := range cases {
		root, _, _ := strings.Cut(c.key.name, "/")
		if !seen[root] {
			seen[root] = true
			names = append(names, root)
		}
	}

	args := []string{"test", "-json", "-count=1", "-cpu=", "-p=2", "-overlay=pkg/vm/testdata/ownership/overlay.json",
		"-run", "^(" + strings.Join(names, "|") + ")$"}
	if *race {
		args = append(args, "-race")
	}

	cmd := exec.Command("go", append(args, "./pkg/vm", "./test/integration/vm")...)
	cmd.Stderr = os.Stderr
	output, err := cmd.Output()
	if err != nil {
		fmt.Fprintln(os.Stderr, "go test:", err)
	}

	out := bufio.NewWriter(os.Stdout)
	ok := report(out, os.Stderr, cases, output, err == nil)
	if err := out.Flush(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	if !ok {
		os.Exit(1)
	}
}

func report(w, log io.Writer, cases []expectation, output []byte, commandOK bool) bool {
	seen := make(map[testKey]observation)
	ok := commandOK
	for line := range bytes.Lines(output) {
		var e testEvent
		if json.Unmarshal(line, &e) != nil || e.Action == "" {
			fmt.Fprintf(log, "unrecognized go test output: %s", line)
			ok = false

			continue
		}

		if e.Package == "" {
			e.Package = e.ImportPath
		}

		key := testKey{e.Package, e.Test}
		obs := seen[key]
		switch e.Action {
		case "run":
			obs.runs++
		case "pass", "fail", "skip", "build-fail":
			if obs.result != "" {
				obs.invalid = true
			}

			if e.Action != "pass" || obs.invalid {
				fmt.Fprintln(log, e.Action, e.Package, e.Test)
				ok = false
			}

			obs.result = e.Action
		case "build-output":
			fmt.Fprint(log, e.Output)
		case "output":
			if _, record, found := strings.Cut(e.Output, ": OWN.X3 "); found {
				obs.records++
				obs.route, record, _ = strings.Cut(record, " ")
				obs.duty, obs.events, _ = strings.Cut(strings.TrimSpace(record), " ")
				if obs.runs != 1 || obs.result != "" {
					obs.invalid = true
				}
			} else if !commandOK && !strings.HasPrefix(e.Output, "===") && !strings.HasPrefix(e.Output, "---") {
				fmt.Fprint(log, e.Output)
			}
		}

		seen[key] = obs
	}

	failed := make(map[string]bool)
	counts := make(map[string]int)
	runs, passed, intentional := 0, 0, 0
	fmt.Fprintln(w, "case\tvariant\texpected\tobserved\texpected-duty\tduty\toutcome\tevents")
	for _, c := range cases {
		obs := seen[c.key]
		delete(seen, c.key)
		runs += obs.runs
		outcome := "fail"
		switch {
		case obs.runs == 0:
			obs.route, outcome = "unexecuted", "missing"
		case obs.result == "skip":
			obs.route, outcome = "unexecuted", "skipped"
		case obs.invalid || obs.runs != 1 || obs.records != 1 || obs.events == "" || (obs.route != "managed" && obs.route != "legacy"):
			obs.route = "unknown"
		case obs.result == "pass" && obs.route == c.route && obs.duty == c.duty:
			passed++
			outcome = "pass"
		}

		if c.route == "legacy" && obs.route == c.route {
			intentional++
		}

		failed[c.id] = failed[c.id] || outcome != "pass"
		counts[obs.route]++
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\n", c.id, c.variant, c.route, obs.route, c.duty, obs.duty, outcome, obs.events)
	}

	for key, obs := range seen {
		if obs.records != 0 {
			fmt.Fprintln(log, "unexpected ownership record", key.pkg, key.name)
			ok = false
		}
	}

	complete := 0
	for _, failure := range failed {
		if !failure {
			complete++
		}
	}

	ok = ok && passed == len(cases) && len(cases) > 0

	fmt.Fprintf(w, "cases=%d complete=%d variants=%d runs=%d managed=%d legacy=%d intentional=%d unknown=%d unexecuted=%d passed=%d failed=%d go-ok=%t qualified=%t\n",
		len(failed), complete, len(cases), runs, counts["managed"], counts["legacy"], intentional,
		counts["unknown"], counts["unexecuted"], passed, len(cases)-passed, commandOK, ok)

	return ok
}
