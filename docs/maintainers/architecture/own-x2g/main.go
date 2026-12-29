// Command ownx2g derives the OWN.X2g arms from the frozen OWN.X2f exports.
// Run from this module inside a full checkout: go run . NEW-DIRECTORY.
// Git history is the only input. Nothing under own-x2f is edited.
package main

import (
	"bytes"
	"fmt"
	"go/format"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
)

const (
	x2f   = "bf7fc3f25af78b77f440b6dac0f16007ea09a05f"
	prior = "docs/maintainers/architecture/own-x2f"
	// Retained stages. Set one to false to rebuild a lineage without it.
	stageA = true
	stageB = true
)

// Implementation files a stage may replace. Every other collision is a bug:
// no inherited test, fixture or generated consumer is overwritten.
var replaceable = []string{
	"pkg/internal/lifetime/boundary.go",
	"pkg/internal/lifetime/acquire.go",
}

var w string

func must(e error) {
	if e != nil {
		panic(e)
	}
}
func read(p string) []byte { b, e := os.ReadFile(p); must(e); return b }
func write(p string, b []byte) {
	must(os.MkdirAll(filepath.Dir(p), 0755))
	if strings.HasSuffix(p, ".go") {
		f, e := format.Source(b)
		if e != nil {
			panic(fmt.Sprint(p, ": ", e))
		}
		b = f
	}
	must(os.WriteFile(p, b, 0644))
}
func edit(p string, pairs ...string) {
	s := string(read(p))
	for i := 0; i < len(pairs); i += 2 {
		if strings.Count(s, pairs[i]) != 1 {
			panic(p + " needs exactly one " + pairs[i])
		}
		s = strings.Replace(s, pairs[i], pairs[i+1], 1)
	}
	write(p, []byte(s))
}
func run(dir string, args ...string) string {
	c := exec.Command(args[0], args[1:]...)
	c.Dir = dir
	c.Stderr = os.Stderr
	var b bytes.Buffer
	c.Stdout = &b
	if e := c.Run(); e != nil {
		panic(fmt.Sprint(args, ": ", e))
	}
	return b.String()
}
func files(root string) []string {
	var out []string
	must(filepath.WalkDir(root, func(p string, d fs.DirEntry, e error) error {
		must(e)
		if !d.IsDir() {
			rel, e := filepath.Rel(root, p)
			must(e)
			out = append(out, filepath.ToSlash(rel))
		}
		return nil
	}))
	return out
}
func exists(p string) bool  { _, e := os.Stat(p); return e == nil }
func clone(from, to string) { run(w, "cp", "-a", from, to) }

// overlay copies one stage. Added files must be new. Replaced files must be
// on the short implementation list above.
func overlay(stage, tree string) {
	src, e := filepath.Abs("testdata/" + stage)
	must(e)
	for _, rel := range files(src) {
		dst := filepath.Join(w, tree, rel)
		if exists(dst) && !slices.Contains(replaceable, rel) {
			panic("unexpected overlay collision: " + rel)
		}
		write(dst, read(filepath.Join(src, rel)))
		fmt.Println(stage, tree, rel)
	}
}

// migrated applies X2f's X-to-M fixture migration to another tree. The
// delta may touch only files that tree inherited unchanged from X.
func migrated(tree, out string) {
	clone(tree, out)
	n := 0
	for _, rel := range files(filepath.Join(w, "M")) {
		if strings.HasPrefix(rel, "pkg/x2fbench/") {
			continue
		}
		m := read(filepath.Join(w, "M", rel))
		x := filepath.Join(w, "X", rel)
		if exists(x) && bytes.Equal(read(x), m) {
			continue
		}
		t := filepath.Join(w, tree, rel)
		if exists(x) != exists(t) || exists(x) && !bytes.Equal(read(x), read(t)) {
			panic("migration touches a file changed by the candidate: " + rel)
		}
		must(os.MkdirAll(filepath.Dir(filepath.Join(w, out, rel)), 0755))
		must(os.WriteFile(filepath.Join(w, out, rel), m, 0644))
		n++
	}
	for _, rel := range files(filepath.Join(w, "X")) {
		if !strings.HasPrefix(rel, "pkg/x2fbench/") && !exists(filepath.Join(w, "M", rel)) {
			panic("migration removes " + rel)
		}
	}
	fmt.Println("migrated", out, n, "files")
}

func main() {
	if len(os.Args) != 2 {
		panic("usage: go run . NEW-DIRECTORY")
	}
	var e error
	w, e = filepath.Abs(os.Args[1])
	must(e)
	must(os.MkdirAll(w, 0755))
	if entries, e := os.ReadDir(w); e != nil || len(entries) != 0 {
		panic("work directory must be empty")
	}
	// The frozen X2f tree is a detached, disposable checkout of the pin.
	src := filepath.Join(w, "x2f-src")
	run(".", "git", "worktree", "add", "--detach", src, x2f)
	if strings.TrimSpace(run(src, "git", "rev-parse", "HEAD")) != x2f || run(src, "git", "status", "--porcelain") != "" {
		panic("X2f checkout is not the pinned revision")
	}
	fmt.Println("X2f", x2f)
	fmt.Print(run(filepath.Join(src, prior), "go", "run", ".", w))
	base := "X"
	if stageA {
		clone("X", "R")
		overlay("stage-a", "R")
		base = "R"
	}
	clone(base, "G")
	if stageB {
		overlay("stage-b", "G")
		integrate(filepath.Join(w, "G"))
	}
	// Diagnostic ablation of the final candidate, as X2f derived N from X.
	clone("G", "NG")
	edit(filepath.Join(w, "NG/pkg/internal/lifetime/boundary.go"), "const Automatic = true", "const Automatic = false")
	migrated("G", "MG")
	view("R", "R", "")
	view("G", "G", "MG")
}

// view presents one candidate under the tree names X2f's pinned scripts and
// API checker expect, so those run unchanged: view-ID/X is the candidate and
// view-ID/M its migrated variant.
func view(id, x, m string) {
	dir := filepath.Join(w, "view-"+id)
	must(os.Mkdir(dir, 0755))
	links := map[string]string{"alpha": "alpha", "B0": "B0", "X": x}
	if m != "" {
		links["M"] = m
	}
	for name, target := range links {
		must(os.Symlink(filepath.Join("..", target), filepath.Join(dir, name)))
	}
}
