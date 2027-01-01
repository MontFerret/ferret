// Command ownx2h derives a candidate and measurement tools in disposable
// directories. The input is the unmodified output of the pinned X2g driver.
package main

import (
	"bytes"
	"crypto/sha256"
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
	pin      = "062bbe7f43944ce9718470e0f6fcac6caef68184"
	prior    = "docs/maintainers/architecture/own-x2g"
	boundary = "pkg/internal/lifetime/boundary.go"
)

func main() {
	if len(os.Args) != 4 {
		panic("usage: go run . WORK X2G_CHECKOUT split|entry")
	}

	w, err := filepath.Abs(os.Args[1])
	must(err)
	ref, err := filepath.Abs(os.Args[2])
	must(err)
	g := filepath.Join(ref, prior)
	if git(ref, "rev-parse", "HEAD") != pin || git(ref, "status", "--porcelain") != "" {
		panic("require clean pinned X2g checkout")
	}

	for _, id := range []string{"G", "NG", "MG"} {
		sum := digest(filepath.Join(w, id))
		if !strings.Contains(read(filepath.Join(g, "evidence/sources.txt")), sum+"  "+id+"  new in X2g\n") {
			panic("unexpected tree " + id)
		}
		fmt.Println(sum, id)
	}

	tools(w, g)
	shape := os.Args[3]
	if shape != "split" && shape != "entry" {
		panic("unknown shape")
	}
	for _, pair := range [][2]string{{"G", "H"}, {"MG", "MH"}} {
		dst := filepath.Join(w, pair[1])
		clone(filepath.Join(w, pair[0]), dst)
		transform(dst, shape)
		fmt.Println(digest(dst), pair[1], shape)
	}

	nh := filepath.Join(w, "NH")
	clone(filepath.Join(w, "H"), nh)
	edit(filepath.Join(nh, boundary), "const Automatic = true", "const Automatic = false")
	fmt.Println(digest(nh), "NH")
	view := filepath.Join(w, "view-H")
	must(os.Mkdir(view, 0755))
	for name, target := range map[string]string{"alpha": "alpha", "B0": "B0", "X": "H", "M": "MH"} {
		must(os.Symlink("../"+target, filepath.Join(view, name)))
	}
}

func transform(root, shape string) {
	file := filepath.Join(root, boundary)
	edit(file,
		"func lookup(ctx context.Context) handle {\n\tif ctx != nil {\n\t\tswitch v := ctx.Value(key{}).(type) {",
		`func lookup(ctx context.Context) handle {
 return decodeAuthority(authorityValue(ctx))
}

// Always ask the incoming context, even when there is a structural parent.
func authorityValue(ctx context.Context) any {
 if ctx == nil {
  return nil
 }

 return ctx.Value(key{})
}

func decodeAuthority(value any) handle {
 switch v := value.(type) {`,
		"\t\t\treturn handle{v, nil}\n\t\t}\n\t}\n\treturn handle{}",
		"\t\t\treturn handle{v, nil}\n\t}\n\n\treturn handle{}",
		"if p := lookup(ctx); p.r != nil {", "if p := decodeAuthority(authorityValue(ctx)); p.r != nil {",
		"p := lookup(ctx)\n", "p := decodeAuthority(authorityValue(ctx))\n")
	if shape == "split" {
		return
	}

	edit(file,
		"\tkey struct{}", `	key struct{}
	// entry keeps a single read paired with its forwarding parent.
	entry struct {
		parent context.Context
		value any
	}`,
		"p := decodeAuthority(authorityValue(ctx))\n", `return Entry(ctx).Into(s, enclosing, build)
}

// Entry reads the supplied context once. Use the result immediately with Into.
func Entry(ctx context.Context) entry {
	return entry{ctx, authorityValue(ctx)}
}

// Into initializes embedded storage only if the incoming context is managed.
func (e entry) Into(s *Boundary, enclosing *Boundary, build bool) bool {
	p := decodeAuthority(e.value)
`,
		"s.build = ctx, p.s, p.r, build", "s.build = e.parent, p.s, p.r, build")
	edit(filepath.Join(root, "pkg/vm/guard.go"),
		"it.embedded.Enter(ctx, enclosing, false)", "lifetime.Entry(ctx).Into(&it.embedded, enclosing, false)")
}

// Generate small adaptations from the pinned sources so the scheduling,
// preflight, analyzer and failure comparison rules remain reviewable.
func tools(w, g string) {
	dst := filepath.Join(w, "tools")
	must(os.Mkdir(dst, 0755))
	for _, rel := range []string{"go.mod", "bench/main.go", "bench/analyze.go", "bench/analyze_test.go", "cmd/regress/main.go", "cmd/regress/main_test.go", "cmd/probe/main.go"} {
		write(filepath.Join(dst, rel), read(filepath.Join(g, rel)))
	}

	edit(filepath.Join(dst, "bench/main.go"),
		`"NG": "NG", "B0": "B0"`, `"NG": "NG", "B0": "B0", "H":"H", "NH":"NH"`,
		`case "X", "R", "G":`, `case "X", "R", "G", "H":`,
		`case "NX", "NG":`, `case "NX", "NG", "NH":`,
		"ARM is X, R, G, NX, NG, B0", "ARM is G, H, NG, NH",
		`"x2g-"+base(id)`, `"x2h-"+base(id)`)
	edit(filepath.Join(dst, "bench/analyze.go"), `case "NX", "NG":`, `case "NX", "NG", "NH":`)
	edit(filepath.Join(dst, "cmd/regress/main.go"),
		"(X|G|R|M|MG|B0)/pkg/", "(X|G|H|R|M|MG|MH|B0)/pkg/",
		"(X|G|R|M|MG|B0)/test/", "(X|G|H|R|M|MG|MH|B0)/test/")
	probe := filepath.Join(dst, "cmd/probe/main.go")
	edit(probe, `dir := root + "/audit-G"`, `id := os.Args[2]
 if id != "G" && id != "H" {panic("unknown probe arm")}
 dir := root + "/audit-"+id`,
		`"G/.", dir`, `id+"/.", dir`,
		`edit(l+"boundary.go",`, `anchor := "func lookup(ctx context.Context) handle {"
 if id!="G" {anchor="func authorityValue(ctx context.Context) any {"}
 edit(l+"boundary.go",`,
		`"func lookup(ctx context.Context) handle {", "func lookup(ctx context.Context) handle {Work.Lookup++;"`,
		`anchor, anchor+"Work.Lookup++;"`)
}

func git(dir string, args ...string) string {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	b, e := cmd.Output()
	must(e)
	return strings.TrimSpace(string(b))
}

func clone(src, dst string) {
	must(os.Mkdir(dst, 0755))
	must(filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		must(err)
		rel, e := filepath.Rel(src, p)
		must(e)
		if rel == "pkg/x2fbench" {
			return filepath.SkipDir
		}
		if d.IsDir() {
			return nil
		}
		if !d.Type().IsRegular() {
			panic("unexpected source " + p)
		}
		target := filepath.Join(dst, rel)
		write(target, read(p))
		info, err := d.Info()
		must(err)

		return os.Chmod(target, info.Mode().Perm())
	}))
}

func digest(root string) string {
	var paths []string
	must(filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		must(err)
		rel, e := filepath.Rel(root, p)
		must(e)
		if rel == "pkg/x2fbench" {
			return filepath.SkipDir
		}
		if d.Type().IsRegular() {
			paths = append(paths, rel)
		}
		return nil
	}))
	slices.Sort(paths)
	h := sha256.New()
	for _, p := range paths {
		fmt.Fprintf(h, "%x  ./%s\n", sha256.Sum256([]byte(read(filepath.Join(root, p)))), p)
	}
	return fmt.Sprintf("%x", h.Sum(nil))
}

func edit(path string, pairs ...string) {
	b := []byte(read(path))
	for i := 0; i < len(pairs); i += 2 {
		old := []byte(pairs[i])
		if bytes.Count(b, old) != 1 {
			panic("bad anchor in " + path + ": " + pairs[i])
		}
		b = bytes.Replace(b, old, []byte(pairs[i+1]), 1)
	}
	b, err := format.Source(b)
	must(err)
	write(path, string(b))
}

func read(p string) string {
	b, e := os.ReadFile(p)
	must(e)
	return string(b)
}

func write(p, s string) {
	must(os.MkdirAll(filepath.Dir(p), 0755))
	must(os.WriteFile(p, []byte(s), 0644))
}

func must(e error) {
	if e != nil {
		panic(e)
	}
}
