// Command probe counts ownership work per operation in a fresh, disposable
// copy of the final candidate and reports representation sizes. Counters
// come from serial audit executions, never from a timed executable. X2f's
// own probe, run from the pinned checkout, supplies the matching X table.
package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const fixtures = "x2f-src/docs/maintainers/architecture/own-x2f/bench/testdata"

func must(e error) {
	if e != nil {
		panic(e)
	}
}
func save(path, s string) { must(os.WriteFile(path, []byte(s), 0644)) }
func edit(p string, pairs ...string) {
	b, e := os.ReadFile(p)
	must(e)
	s := string(b)
	for i := 0; i < len(pairs); i += 2 {
		if !strings.Contains(s, pairs[i]) {
			panic(p + " missing " + pairs[i])
		}
		s = strings.ReplaceAll(s, pairs[i], pairs[i+1])
	}
	save(p, s)
}
func run(dir string, args ...string) {
	c := exec.Command(args[0], args[1:]...)
	c.Dir = dir
	c.Stdout = os.Stdout
	c.Stderr = os.Stderr
	must(c.Run())
}
func main() {
	root, e := filepath.Abs(os.Args[1])
	must(e)
	dir := root + "/audit-G"
	must(os.Mkdir(dir, 0755))
	run(root, "cp", "-a", "G/.", dir)
	p := dir + "/pkg/"
	l := p + "internal/lifetime/"
	save(l+"counters.go", `package lifetime
 type Counts struct{Begin,Lookup,Scope,EmptyEndCAS,Seal,EmptyDetach,Lock,ResultLock,Account,Node,Claim int}
 var Work Counts
 func Reset(){Work=Counts{}}
 `)
	edit(l+"boundary.go",
		"r := &Root{parent:", "Work.Begin++;r := &Root{parent:",
		"func lookup(ctx context.Context) handle {", "func lookup(ctx context.Context) handle {Work.Lookup++;",
		"s := &Boundary{parent: ctx,", "Work.Scope++;s := &Boundary{parent: ctx,",
		"s.parent, s.up, s.r, s.build =", "Work.Scope++;s.parent, s.up, s.r, s.build =",
		"s.n = &node{", "Work.Node++;s.n=&node{",
		"b := new(account)", "Work.Account++;b:=new(account)",
		"if s.state.CompareAndSwap(idle, ended)", "Work.EmptyEndCAS++;if s.state.CompareAndSwap(idle,ended)",
		"if r.state.CompareAndSwap(idle, sealed) {", "if r.state.CompareAndSwap(idle, sealed) {Work.Seal++;",
		"if r.state.CompareAndSwap(st, ended) {", "if r.state.CompareAndSwap(st, ended) {Work.EmptyDetach++;",
		"r.mu.Lock()", "Work.Lock++;r.mu.Lock()")
	edit(l+"acquire.go", "q.owner.r.mu.Lock()", "ROOTLOCK", "r.mu.Lock()", "Work.Lock++;r.mu.Lock()", "ROOTLOCK", "Work.Lock++;q.owner.r.mu.Lock()",
		"return Grant{&record{", "Work.Claim++;return Grant{&record{")
	edit(p+"vm/result.go", "r.mu.Lock()", "lifetime.Work.ResultLock++;r.mu.Lock()")
	save(p+"vm/layout_test.go", `package vm
 import("reflect";"testing";"github.com/MontFerret/ferret/v2/pkg/vm/internal/data";"github.com/MontFerret/ferret/v2/pkg/internal/lifetime")
 func TestLayout(t *testing.T){for _,v:=range []any{traversal{},data.Iterator{},Result{},guard{},lifetime.Root{},lifetime.Boundary{}}{t.Logf("%T %d",v,reflect.TypeOf(v).Size())}}`)
	b := p + "x2fbench/"
	must(os.RemoveAll(b))
	must(os.MkdirAll(b, 0755))
	for _, file := range []string{"common", "ordinary", "private", "candidate", "x2f"} {
		buf, e := os.ReadFile(filepath.Join(root, fixtures, file+"_test.go"))
		must(e)
		dst := b + file + "_test.go"
		save(dst, string(buf))
		if file == "x2f" || file == "candidate" {
			continue
		}
		edit(dst, "import (", "import (\n\"github.com/MontFerret/ferret/v2/pkg/internal/lifetime\"", "observed = counts{}", "lifetime.Reset();observed=counts{}")
	}
	save(b+"audit_test.go", "package measure\nconst audit=true\n")
	// Ordinary dispatch must add no ownership work between 1 and 128 calls,
	// and a resource-free run must not take the root lock at all.
	edit(b+"common_test.go", `b.Logf("physical per operation %+v", observed)`, `w:=lifetime.Work
 b.Logf("%s physical %+v ownership %+v",b.Name(),observed,w)
 if (want.Natives>0||want.Gets>0)&&(w.Lookup!=0||w.Lock!=0||w.Seal!=1||w.EmptyDetach!=1||w.ResultLock!=2||w.Begin!=1||w.Scope+w.Account+w.Node+w.Claim!=0){b.Fatal("dispatch growth",w)}`)
	fmt.Println("untimed audit: ignore all benchmark clocks and allocation metrics")
	run(dir, "go", "test", "-v", "-count=1", "-run", "^(TestLayout|TestScopeLayout)$", "./pkg/vm", "./pkg/internal/lifetime")
	run(dir, "go", "test", "-v", "-count=1", "-run", "^$", "-bench", "^Benchmark(VM|Count|Reverse|Cursor|Destination)$", "-benchtime=2x", "./pkg/x2fbench")
}
