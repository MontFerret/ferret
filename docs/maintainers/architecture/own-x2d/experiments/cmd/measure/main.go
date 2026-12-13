// Command measure builds once, preflights the workload inventory, then rotates
// and reverses independent fresh-process samples. Run from experiments/.
package main

import (
	"crypto/sha256"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"time"
)

const source = ":docs/maintainers/architecture/own-x2c/"

func must(e error) {
	if e != nil {
		panic(e)
	}
}
func run(root, name string, args ...string) []byte {
	c := exec.Command(name, args...)
	c.Dir = root
	out, e := c.CombinedOutput()
	if e != nil {
		panic(string(out) + e.Error())
	}
	return out
}

func prepare(w, id string) {
	root := filepath.Join(w, id)
	dir := filepath.Join(root, "pkg/xmeasure")
	must(os.MkdirAll(dir, 0755))
	put := func(path string, b []byte) {
		p := filepath.Join(dir, path)
		must(os.MkdirAll(filepath.Dir(p), 0755))
		must(os.WriteFile(p, b, 0644))
	}
	cp := func(path, to string) {
		b, e := os.ReadFile("testdata/" + path)
		must(e)
		put(to, b)
	}
	cp("common/common_test.go", "common_test.go")
	if id == "B1s" || id == "B4" || id == "S1" || id == "S2" {
		cp("managed/managed_test.go", "managed_test.go")
		put("variant_test.go", []byte(fmt.Sprintf("package measure\nconst scoped=%t\n", id != "B1s")))
	}
	if id == "B4" {
		cp("mechanisms/reconcile_test.go", "reconcile_test.go")
		cp("astra/adapter.go", "astra/adapter.go")
		for _, name := range []string{"acquire", "lifetime", "result"} {
			put("astra/"+name+".go", run(".", "git", "show", "28b435d20e949083ca788b8cbdfd6c7b8ae15e5c"+source+"lab/"+name+".go"))
		}
		for _, name := range []string{"scope", "own", "typed", "invocation"} {
			put("fable/"+name+".go", run(".", "git", "show", "83f60f7c4c3a42411465ca01e7db3046da068d9a"+source+"experiments/own/"+name+".go"))
		}
	}
	bin := filepath.Join(w, id+".test")
	run(root, "go", "test", "-c", "-o", bin, "./pkg/xmeasure")
	b, e := os.ReadFile(bin)
	must(e)
	fmt.Printf("%s %x %d bytes\n", id, sha256.Sum256(b), len(b))
	run(root, bin, "-test.run=^$", "-test.bench=.", "-test.benchtime=2x", "-test.cpu=2", "-test.count=1")
}

func main() {
	w, e := filepath.Abs(os.Args[1])
	must(e)
	ids := []string{"B0", "B1", "B2", "B3", "B1s", "S1", "S2", "B4", "dup"}
	selector := "."
	dur := "100ms"
	if len(os.Args) > 2 {
		selector = os.Args[2]
		dur = os.Args[3]
		ids = os.Args[4:]
	} else {
		for _, id := range ids[:8] {
			prepare(w, id)
		}
	}
	for i := 0; i < 16; i++ {
		k := (i / 2) % len(ids)
		order := append(slices.Clone(ids[k:]), ids[:k]...)
		if i%2 == 1 {
			slices.Reverse(order)
		}
		for j, id := range order {
			name := id
			if name == "dup" {
				name = "B0"
			}
			sel := selector
			if sel == "." && (id == "S1" || id == "S2") {
				sel = "^(BenchmarkVM|BenchmarkManaged)$"
			}
			fmt.Printf("round %d arm %d %s %s\n", i+1, j+1, id, time.Now().UTC().Format(time.RFC3339))
			fmt.Print(string(run(filepath.Join(w, name), filepath.Join(w, name+".test"), "-test.run=^$", "-test.bench="+sel, "-test.benchmem", "-test.benchtime="+dur, "-test.cpu=2", "-test.count=1")))
		}
	}
}
