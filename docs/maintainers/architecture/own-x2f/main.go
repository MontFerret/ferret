// Command ownx2f builds disposable exports. Run from this module inside a full
// checkout. Git history, rather than any previous generated directory, is input.
package main

import (
	"bytes"
	"fmt"
	"go/format"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const (
	astra  = "19b37765288d1c1074fefa0de7c48fa5eb4af083"
	fable  = "c99aed82dd381b7eff5e60748b81e2ffeb4a19e9"
	policy = "6c656a22056df37da4103596ba31510b4801c0f6"
	prior  = ":docs/maintainers/architecture/own-x2d/experiments"
)

var w, gitdir string

func must(e error) {
	if e != nil {
		panic(e)
	}
}
func read(p string) string { b, e := os.ReadFile(p); must(e); return string(b) }
func write(p, s string) {
	must(os.MkdirAll(filepath.Dir(p), 0755))
	if strings.HasSuffix(p, ".go") {
		b, e := format.Source([]byte(s))
		if e != nil {
			panic(fmt.Sprint(p, ": ", e))
		}
		s = string(b)
	}
	must(os.WriteFile(p, []byte(s), 0644))
}
func edit(p string, pairs ...string) {
	s := read(p)
	for i := 0; i < len(pairs); i += 2 {
		if !strings.Contains(s, pairs[i]) {
			panic(p + " missing " + pairs[i])
		}
		s = strings.ReplaceAll(s, pairs[i], pairs[i+1])
	}
	write(p, s)
}
func run(dir, input string, args ...string) string {
	c := exec.Command(args[0], args[1:]...)
	c.Dir = dir
	c.Stderr = os.Stderr
	c.Stdin = strings.NewReader(input)
	if args[0] == "go" {
		c.Env = append(os.Environ(), "GIT_DIR="+gitdir)
	}
	var b bytes.Buffer
	c.Stdout = &b
	must(c.Run())
	return b.String()
}
func archive(dir, rev string) {
	must(os.MkdirAll(dir, 0755))
	run(dir, run("../../../..", "", "git", "archive", rev), "tar", "-x")
}
func main() {
	var e error
	w, e = filepath.Abs(os.Args[1])
	must(e)
	gitdir = strings.TrimSpace(run(".", "", "git", "rev-parse", "--absolute-git-dir"))
	must(os.MkdirAll(w, 0755))
	a, f := w+"/astra", w+"/fable"
	archive(a, astra+prior)
	archive(f, fable+prior)
	fmt.Print(read(a+"/pins.tsv"), "Astra ", astra, "\nFable ", fable, "\n")
	fmt.Print(run(a, "", "go", "run", ".", w, "alpha", "B0", "B4"))
	run(w, "", "cp", "-a", "B0", "F")
	run(w+"/F", read(f+"/patches/b4.patch"), "git", "apply", "--whitespace=nowarn", "-")
	must(os.Mkdir(w+"/F/pkg/own", 0755))
	entries, e := os.ReadDir(f + "/own")
	must(e)
	for _, p := range entries {
		n := p.Name()
		if strings.HasSuffix(n, ".go") && !strings.HasSuffix(n, "_test.go") {
			run(w, "", "cp", f+"/own/"+n, "F/pkg/own")
		}
	}
	probes(w+"/F", false)
	for _, id := range []string{"X", "N"} {
		run(w, "", "cp", "-a", "B4", id)
		x := w + "/" + id
		run(x, run(".", "", "git", "diff", policy+"^", policy, "--", ":(top)pkg/encoding/json"), "git", "apply", "-")
		run(x, "", "cp", "-R", abs("testdata/overlay")+"/.", ".")
		integrate(x)
		probes(x, true)
		if id == "N" {
			edit(x+"/pkg/internal/lifetime/boundary.go", "const Automatic = true", "const Automatic = false")
		}
	}
	run(w, "", "cp", "-a", "X", "M")
	migrate(w + "/M")
}
func abs(s string) string { p, e := filepath.Abs(s); must(e); return p }
func probes(x string, candidate bool) {
	dir := x + "/pkg/review"
	must(os.MkdirAll(dir, 0755))
	for _, name := range []string{"fixture", "harness"} {
		run(dir, "", "cp", "-R", w+"/fable/"+name, ".")
	}
	for _, name := range []string{"own_x2d_review_test.go", "own_x2e_alias_test.go"} {
		run(dir, "", "cp", abs("testdata/"+name), ".")
	}
	must(filepath.WalkDir(dir, func(p string, d fs.DirEntry, e error) error {
		must(e)
		if d.IsDir() || !strings.HasSuffix(p, ".go") {
			return nil
		}
		s := strings.ReplaceAll(read(p), "docs/maintainers/architecture/own-x2d/experiments/", "pkg/review/")
		if candidate {
			s = strings.ReplaceAll(s, "//go:build ownx2d_managed", "")
		}
		write(p, s)
		return nil
	}))
	if candidate {
		adapt(dir)
	}
}
