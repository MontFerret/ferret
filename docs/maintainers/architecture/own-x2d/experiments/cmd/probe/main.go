// Command probe instruments a fresh disposable B4. Never time the instrumented tree.
package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func check(e error) {
	if e != nil {
		panic(e)
	}
}
func run(dir string, args ...string) {
	c := exec.Command("go", args...)
	c.Dir = dir
	c.Stdout, c.Stderr = os.Stdout, os.Stderr
	check(c.Run())
}
func main() {
	w, err := filepath.Abs(os.Args[1])
	check(err)
	run(".", "run", ".", w, "B4")
	root := filepath.Join(w, "B4")
	base := filepath.Join(root, "pkg/internal/lifetime")
	path := filepath.Join(base, "boundary.go")
	body, err := os.ReadFile(path)
	check(err)
	s := strings.NewReplacer("mu      sync.Mutex", "mu      counterMutex", "atomic.Pointer[account]", "claimPointer", "if _, ok := k.(key); ok {", "if _, ok := k.(key); ok { Lookups++ ;").Replace(string(body))
	// Single-threaded probes only. Count protocol operations, excluding Go's
	// own context internals, the host's callbacks and unrelated VM locks.
	s += `
 var Locks,Lookups,Claims int
 type counterMutex struct{sync.Mutex}
 func(m *counterMutex) Lock(){Locks++;m.Mutex.Lock()}
 type claimPointer struct{atomic.Pointer[account]}
 func(p *claimPointer)Load()*account{Claims++;return p.Pointer.Load()}
 func(p *claimPointer)Store(a *account){Claims++;p.Pointer.Store(a)}
 func(p *claimPointer)CompareAndSwap(a,b *account)bool{Claims++;return p.Pointer.CompareAndSwap(a,b)}
 `
	check(os.WriteFile(path, []byte(s), 0644))
	dest := filepath.Join(root, "pkg/xmeasure")
	check(os.Mkdir(dest, 0755))
	for _, p := range []string{"common/common_test.go", "probe/probe_test.go"} {
		b, e := os.ReadFile("testdata/" + p)
		check(e)
		check(os.WriteFile(filepath.Join(dest, filepath.Base(p)), b, 0644))
	}
	fmt.Println("case callbacks lookups locks atomic-claims")
	run(root, "test", "-v", "-count=1", "./pkg/xmeasure")
}
