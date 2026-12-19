// Command mutate checks that the witnesses notice a broken transition. It
// applies one deliberate defect at a time to a scratch copy of the final
// candidate, runs the focused suite and prints what failed. A panic aborts
// the rest of its package, so a block lists the failures seen before that.
//
// Usage: go run ./cmd/mutate WORK-DIRECTORY
package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
)

const lifetime = "pkg/internal/lifetime/"

var mutations = []struct{ name, file, old, new string }{
	{"admission does not engage the root", lifetime + "boundary.go",
		"\tst := r.state.Load()\n\treturn st == active || st == idle && r.state.CompareAndSwap(idle, active)",
		"\treturn r.live()"},
	{"a resumed account starts idle", lifetime + "boundary.go",
		"\t\tr.n = &p.book.root\n\t\tr.state.Store(active)",
		"\t\tr.n = &p.book.root"},
	{"a lost engagement is ignored", lifetime + "acquire.go",
		"\tif !r.engage() {\n\t\treturn nil, ErrExpired\n\t}",
		"\tr.engage()"},
	{"Stop seals an engaged root without the lock", lifetime + "boundary.go",
		"\tif r.state.CompareAndSwap(idle, sealed) {\n\t\treturn\n\t}\n\tr.stop()",
		"\tr.state.Store(sealed)"},
	{"an empty Detach always hands off the limit", lifetime + "boundary.go",
		"\tif r.empty() {\n\t\treturn Policy{Limit: r.limit}, nil\n\t}\n\treturn r.detach()",
		"\tif r.empty() || r.state.Load() == ended {\n\t\treturn Policy{Limit: r.limit}, nil\n\t}\n\treturn r.detach()"},
	{"a scope claims any private record", lifetime + "acquire.go",
		"\t\tif d.local != h.s {\n\t\t\tr.mu.Unlock()\n\t\t\treturn ErrClaim\n\t\t}\n\t\tn = h.s.n",
		"\t\tn = h.s.n"},
	{"a middle sibling's unlink drops the tail", lifetime + "boundary.go",
		"\t\t\tn.prev.n.next = n.next\n\t\t}",
		"\t\t\tn.prev.n.next = nil\n\t\t}"},
	{"Enter ignores the enclosing scope", lifetime + "boundary.go",
		"\tif enclosing != nil {\n\t\tp = handle{enclosing.r, enclosing}\n\t}",
		""},
	{"the guard passes no enclosing scope", "pkg/vm/guard.go",
		"\t\t\tenclosing = s.guards[n-1].it.scope()",
		"\t\t\t_ = n"},
	{"unentered storage is not guarded in End", lifetime + "boundary.go",
		"\tif r == nil {\n\t\t// Storage that was never entered has nothing to drain.\n\t\treturn nil\n\t}",
		""},
}

func must(e error) {
	if e != nil {
		panic(e)
	}
}

func main() {
	root, e := filepath.Abs(os.Args[1])
	must(e)
	dir := filepath.Join(root, "mutant")
	keep := regexp.MustCompile(`^(--- FAIL|ok|FAIL|panic:)`)
	fmt.Println("# One defect at a time in a scratch copy of G, focused suite.")
	for _, m := range mutations {
		must(os.RemoveAll(dir))
		must(exec.Command("cp", "-a", filepath.Join(root, "G"), dir).Run())
		path := filepath.Join(dir, m.file)
		b, e := os.ReadFile(path)
		must(e)
		if strings.Count(string(b), m.old) != 1 {
			panic("anchor for: " + m.name)
		}
		must(os.WriteFile(path, []byte(strings.Replace(string(b), m.old, m.new, 1)), 0644))
		c := exec.Command("go", "test", "-count=1", "-timeout=120s", "./pkg/internal/lifetime", "./pkg/review", "./pkg/xqualification")
		c.Dir = dir
		out, _ := c.CombinedOutput()
		fmt.Println("\n## " + m.name)
		for _, line := range strings.Split(string(out), "\n") {
			if keep.MatchString(line) {
				if len(line) > 120 {
					line = line[:120]
				}
				fmt.Println(line)
			}
		}
	}
	must(os.RemoveAll(dir))
}
