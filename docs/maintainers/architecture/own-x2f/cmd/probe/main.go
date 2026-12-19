// Command probe rewrites only a fresh, disposable copy of X. The counter
// observations are from serial audit executions, never the timed executable.
package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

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
	dir := root + "/audit"
	must(os.Mkdir(dir, 0755))
	run(root, "cp", "-a", "X/.", dir)
	p := dir + "/pkg/"
	l := p + "internal/lifetime/"
	save(l+"counters.go", `package lifetime
 type Counts struct{Begin,Lookup,Init,EmptyEndCAS,Lock,ResultLock,Account,Node,Claim int}
 var Work Counts
 func Reset(){Work=Counts{}}
 `)
	edit(l+"boundary.go",
		"s := &Boundary{parent:", "Work.Begin++;s := &Boundary{parent:",
		"func Lookup(ctx context.Context) *Boundary {", "func Lookup(ctx context.Context) *Boundary {Work.Lookup++;",
		"s.parent, s.up =", "Work.Init++;s.parent,s.up=",
		"s.n = &node{", "Work.Node++;s.n=&node{",
		"b := new(account)", "Work.Account++;b:=new(account)",
		"if s.state.CompareAndSwap(idle, ended)", "Work.EmptyEndCAS++;if s.state.CompareAndSwap(idle,ended)",
		"s.mu.Lock()", "Work.Lock++;s.mu.Lock()", "r.mu.Lock()", "Work.Lock++;r.mu.Lock()")
	edit(l+"acquire.go", "q.r.mu.Lock()", "ROOTLOCK", "r.mu.Lock()", "Work.Lock++;r.mu.Lock()", "ROOTLOCK", "Work.Lock++;q.r.mu.Lock()",
		"return Grant{&record{", "Work.Claim++;return Grant{&record{")
	edit(p+"vm/result.go", "r.mu.Lock()", "lifetime.Work.ResultLock++;r.mu.Lock()")
	save(p+"vm/layout_test.go", `package vm
 import("reflect";"testing";"github.com/MontFerret/ferret/v2/pkg/vm/internal/data";"github.com/MontFerret/ferret/v2/pkg/internal/lifetime")
 func TestLayout(t *testing.T){for _,v:=range []any{traversal{},data.Iterator{},Result{},guard{},lifetime.Boundary{}}{t.Logf("%T %d",v,reflect.TypeOf(v).Size())}}`)
	save(l+"layout_test.go", `package lifetime
 import("reflect";"testing")
 func TestLayout(t *testing.T){for _,v:=range []any{record{},node{},account{}}{t.Logf("%T %d",v,reflect.TypeOf(v).Size())}}`)
	b := p + "x2fbench/"
	must(os.MkdirAll(b, 0755))
	for _, file := range []string{"common", "ordinary", "private", "candidate", "x2f"} {
		src := "bench/testdata/" + file + "_test.go"
		dst := b + filepath.Base(src)
		buf, e := os.ReadFile(src)
		must(e)
		save(dst, string(buf))
		if file == "x2f" || file == "candidate" {
			continue
		}
		edit(dst, "import (", "import (\n\"github.com/MontFerret/ferret/v2/pkg/internal/lifetime\"", "observed = counts{}", "lifetime.Reset();observed=counts{}")
	}
	save(b+"audit_test.go", "package measure\nconst audit=true\n")
	edit(b+"common_test.go", `b.Logf("physical per operation %+v", observed)`, `w:=lifetime.Work
 b.Logf("%s physical %+v ownership %+v",b.Name(),observed,w)
 if (want.Natives>0||want.Gets>0)&&(w.Lookup!=0||w.Lock!=2||w.ResultLock!=2||w.Begin!=1||w.Init+w.Account+w.Node+w.Claim!=0){b.Fatal("dispatch growth",w)}`)
	fmt.Println("untimed audit: ignore all benchmark clocks and allocation metrics")
	run(dir, "go", "test", "-v", "-count=1", "-run", "^TestLayout$", "./pkg/vm", "./pkg/internal/lifetime")
	run(dir, "go", "test", "-v", "-count=1", "-run", "^$", "-bench", "^Benchmark(VM|Count|Reverse|Cursor|Destination)$", "-benchtime=2x", "./pkg/x2fbench")
}
