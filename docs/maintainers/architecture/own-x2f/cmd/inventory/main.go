// Command inventory accounts for the whole declared run including parents,
// nonexecuted children, inherited skips and package terminals.
package main

import (
	"bufio"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"os"
	"slices"
	"strings"
)

type event struct{ Action, Package, Test string }
type run struct {
	tests    map[string]string
	parents  map[string]bool
	packages map[string]string
}

func must(e error) {
	if e != nil {
		panic(e)
	}
}
func load(id string) run {
	path := "evidence/" + id + ".jsonl"
	f, e := os.Open(path)
	compressed := os.IsNotExist(e)
	if compressed {
		f, e = os.Open(path + ".gz")
	}
	must(e)
	defer f.Close()
	var input io.Reader = f
	if compressed {
		z, e := gzip.NewReader(f)
		must(e)
		defer z.Close()
		input = z
	}
	s := bufio.NewScanner(input)
	s.Buffer(nil, 16<<20)
	r := run{map[string]string{}, map[string]bool{}, map[string]string{}}
	for s.Scan() {
		var v event
		must(json.Unmarshal(s.Bytes(), &v))
		p := strings.TrimPrefix(v.Package, "github.com/MontFerret/ferret/v2/")
		key := p + " " + v.Test
		switch v.Action {
		case "start":
			r.packages[p] = "incomplete"
		case "run":
			r.tests[key] = "incomplete"
		case "build-fail":
			panic(string(s.Bytes()))
		case "pass", "fail", "skip":
			if v.Test == "" {
				r.packages[p] = v.Action
				continue
			}
			r.tests[key] = v.Action
			for i := strings.LastIndex(v.Test, "/"); i >= 0; i = strings.LastIndex(v.Test[:i], "/") {
				r.parents[p+" "+v.Test[:i]] = true
			}
		}
	}
	must(s.Err())
	if len(r.tests) == 0 {
		panic("empty " + id)
	}
	for k, v := range r.tests {
		if v == "incomplete" {
			panic(k)
		}
	}
	return r
}
func (r run) summary(id string) {
	count := map[string]int{}
	for _, p := range slices.Sorted(maps.Keys(r.packages)) {
		if r.packages[p] == "incomplete" {
			panic(p)
		}
		fmt.Println(id, p, r.packages[p])
		for k, a := range r.tests {
			pkg, t, _ := strings.Cut(k, " ")
			if pkg != p {
				continue
			}
			if !strings.Contains(t, "/") {
				count["top "+a]++
			}
			if !r.parents[k] {
				count["leaf "+a]++
			}
		}
	}
	for _, k := range []string{"top", "leaf"} {
		fmt.Printf("%s %s pass=%d fail=%d skip=%d\n", id, k, count[k+" pass"], count[k+" fail"], count[k+" skip"])
	}
}
func cause(k string, m run) string {
	p, t, _ := strings.Cut(k, " ")
	top, _, _ := strings.Cut(t, "/")
	if m.tests[k] == "pass" || m.tests[p+" "+top] == "pass" {
		return "producer migration (M passed)"
	}
	switch {
	case strings.Contains(top, "Debug") || strings.Contains(top, "RetainedCleanup"):
		return "outside: retained debugger"
	case strings.Contains(top, "Stream") || strings.Contains(top, "WaitforEvent"):
		return "outside: stream/subscription"
	case strings.Contains(top, "ImmutableMerge"):
		return "outside: object merge"
	case top == "TestIteratorCreationOwnsCancellation":
		return "outside: hand-written ITER with no CLOSE"
	case strings.HasPrefix(top, "TestPool") || strings.HasPrefix(top, "TestVMCloseCloses"):
		return "changed: manually seeded legacy tracker"
	case strings.Contains(top, "TailCallElimination") || strings.Contains(top, "TailCallUdf") || strings.Contains(top, "ReturnToCaller") || strings.Contains(top, "UnwindToProtected"):
		return "changed: frame/register ownership assertions"
	case strings.HasPrefix(top, "TestOpClose") || strings.Contains(top, "ExplicitClose"):
		return "outside: hand-written non-traversal CLOSE"
	case strings.HasPrefix(top, "TestLifecycle_"):
		return "changed: legacy register or cell custody"
	case p == "pkg/engine" && (strings.Contains(strings.ToLower(top), "msgpack") || strings.Contains(top, "Codec") || strings.Contains(top, "Adopt")):
		return "outside: codec adoption/discovery"
	case p == "pkg/engine" || top == "TestDiscardedAndReturnlessForCloseReturnedResources" || top == "TestCollectScopeSortHiddenResources" || top == "TestFailedRunClosesDiscardedDeferredClosers":
		return "producer migration: undeclared registration"
	case top == "TestCollectionContextStates" || top == "TestLayeredScanCancellationPreservesCauses":
		return "producer migration: unmanaged scan fixture"
	}
	panic("unclassified: " + k)
}
func main() {
	base, x, m := load("B0"), load("X"), load("M")
	base.summary("B0")
	x.summary("X")
	m.summary("M")
	fmt.Println("case\tlevel\tB0\tX\tM\tdisposition")
	all := maps.Clone(base.tests)
	maps.Copy(all, x.tests)
	maps.Copy(all, m.tests)
	for _, k := range slices.Sorted(maps.Keys(all)) {
		_, t, _ := strings.Cut(k, " ")
		level := "child"
		if !strings.Contains(t, "/") {
			level = "top"
		}
		if !base.parents[k] && !x.parents[k] && !m.parents[k] {
			level += "+leaf"
		}
		var note string
		switch {
		case x.tests[k] == "fail":
			note = cause(k, m)
		case x.tests[k] == "":
			note = "not reached: failed parent"
			if base.tests[k] == "" {
				note = "additional migration control"
			}
		case x.tests[k] == "skip" || m.tests[k] == "skip":
			note = "skip"
		case base.tests[k] == "":
			note = "additional X case"
		case m.tests[k] != "":
			note = "exercised again"
		default:
			continue
		}
		fmt.Printf("%s\t%s\t%s\t%s\t%s\t%s\n", k, level, base.tests[k], x.tests[k], m.tests[k], note)
	}
}
