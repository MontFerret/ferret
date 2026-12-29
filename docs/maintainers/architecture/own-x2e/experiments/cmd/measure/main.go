// Command measure uses fresh copies of the four research builds and B0.
// The two X2e observations in each round run the identical executable.
package main

import (
	"crypto/sha256"
	"fmt"
	"go/format"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

var ids = []string{"B0", "B1s", "B4", "F-S3", "X2e"}
var work, bin, astra string

func must(e error) {
	if e != nil {
		panic(e)
	}
}
func read(path string) string { b, e := os.ReadFile(path); must(e); return string(b) }
func write(path, s string) {
	b, e := format.Source([]byte(s))
	must(e)
	must(os.WriteFile(path, b, 0644))
}
func run(dir, name string, args ...string) string {
	c := exec.Command(name, args...)
	c.Dir = dir
	c.Env = append(os.Environ(), "OWNX2D_SCOPE=s3")
	b, e := c.CombinedOutput()
	if e != nil {
		fmt.Print(string(b))
		panic(e)
	}
	return string(b)
}

func prepare(id string) {
	base := filepath.Join(work, "exports", id)
	if id == "F-S3" {
		base = filepath.Join(work, "fable2/trees/b4")
	}
	if id == "probe" {
		base = filepath.Join(work, "exports/X2e")
	}
	dir := filepath.Join(bin, id)
	must(os.Mkdir(dir, 0755))
	must(os.CopyFS(dir, os.DirFS(base)))
	pkg := "pkg/vm/xmeasure"
	out := filepath.Join(dir, pkg)
	must(os.Mkdir(out, 0755))
	src := read(filepath.Join(astra, "testdata/common/common_test.go"))
	src = src[:strings.Index(src, "// Programs share")]
	for _, imp := range []string{"fmt", "github.com/MontFerret/ferret/v2/pkg/engine", "github.com/MontFerret/ferret/v2/pkg/stdlib/collections"} {
		src = strings.Replace(src, "\""+imp+"\"", "", 1)
	}
	src += "\nfunc begin()(context.Context,func()error){"
	switch id {
	case "B0":
		src += "return context.Background(),func()error{return nil}}"
	case "F-S3":
		src += "return sdk.Standalone(context.Background())}"
	default:
		src += "return sdk.Standalone(context.Background(),256)}"
	}
	write(filepath.Join(out, "astra_test.go"), src)
	put := func(path, name string) { write(filepath.Join(out, name), read("testdata/bench/"+path)) }
	put("common_test.go", "common_test.go")
	if id == "probe" {
		instrument(dir)
		put("probe.go", "probe_test.go")
	} else if id != "B0" && id != "B1s" {
		put("private_test.go", "private_test.go")
		put(id+".go", "adapter_test.go")
	}
	path := filepath.Join(bin, id+".test")
	run(dir, "go", "test", "-c", "-o", path, "./"+pkg)
	b, e := os.ReadFile(path)
	must(e)
	fmt.Printf("%s executable %x size %d\n", id, sha256.Sum256(b), len(b))
	fmt.Print(run(dir, path, "-test.v", "-test.count=1", "-test.cpu=2"))
	if id != "probe" {
		fmt.Print(run(dir, path, "-test.run=^$", "-test.bench=.", "-test.benchtime=2x", "-test.benchmem", "-test.cpu=2"))
	}
}

func main() {
	if len(os.Args) != 5 {
		panic("measure prepare|run WORK NEW-BIN-DIR ASTRA-EXPERIMENTS")
	}
	work, bin, astra = os.Args[2], os.Args[3], os.Args[4]
	if os.Args[1] == "probe" {
		prepare("probe")
		return
	}
	if os.Args[1] == "prepare" {
		must(os.Mkdir(bin, 0755))
		for _, id := range append(slices.Clone(ids), "probe") {
			prepare(id)
		}
		return
	}
	if os.Args[1] != "run" {
		panic("invalid command")
	}
	arms := append(slices.Clone(ids), "dup")
	for round := 0; round < 16; round++ {
		k := round / 2 % len(arms)
		order := append(slices.Clone(arms[k:]), arms[:k]...)
		if round%2 == 1 {
			slices.Reverse(order)
		}
		for j, id := range order {
			name := id
			if id == "dup" {
				name = "X2e"
			}
			fmt.Printf("round %d arm %d %s %s\n", round+1, j+1, id, time.Now().UTC().Format(time.RFC3339))
			fmt.Print(run(filepath.Join(bin, name), filepath.Join(bin, name+".test"), "-test.run=^$", "-test.bench=.", "-test.benchmem", "-test.benchtime=100ms", "-test.cpu=2", "-test.count=1"))
		}
	}
}
