// Command freeze records the identity of every generated tree and of this
// research module's sources. Tree digests use the same definition as X2f's
// freeze.sh, so the inherited trees can be compared with the digests X2f
// recorded. A mismatch on an inherited tree is fatal.
//
// Usage: go run ./cmd/freeze WORK-DIRECTORY
package main

import (
	"bufio"
	"crypto/sha256"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
)

const recorded = "x2f-src/docs/maintainers/architecture/own-x2f/evidence/sources.txt"

func must(e error) {
	if e != nil {
		panic(e)
	}
}

func output(args ...string) string {
	b, e := exec.Command(args[0], args[1:]...).Output()
	must(e)
	return strings.TrimSpace(string(b))
}

// listing is the sorted "digest  ./path" text sha256sum prints for the
// regular files below dir that keep returns true for.
func listing(dir string, keep func(string) bool) string {
	var paths []string
	must(filepath.WalkDir(dir, func(p string, d fs.DirEntry, e error) error {
		must(e)
		rel, e := filepath.Rel(dir, p)
		must(e)
		rel = "./" + filepath.ToSlash(rel)
		if d.Type().IsRegular() && keep(rel) {
			paths = append(paths, rel)
		}
		return nil
	}))
	slices.Sort(paths)
	var b strings.Builder
	for _, p := range paths {
		buf, e := os.ReadFile(filepath.Join(dir, p))
		must(e)
		fmt.Fprintf(&b, "%x  %s\n", sha256.Sum256(buf), p)
	}
	return b.String()
}

func main() {
	if len(os.Args) != 2 {
		panic("usage: go run ./cmd/freeze WORK-DIRECTORY")
	}
	w, e := filepath.Abs(os.Args[1])
	must(e)
	want := map[string]string{}
	f, e := os.Open(filepath.Join(w, recorded))
	must(e)
	s := bufio.NewScanner(f)
	for s.Scan() {
		if v := strings.Fields(s.Text()); len(v) == 2 && !strings.Contains(v[1], "/") {
			want[v[1]] = v[0]
		}
	}
	must(s.Err())
	must(f.Close())
	fmt.Println("policy", output("git", "rev-parse", "HEAD:REVIEW.md"))
	fmt.Println(output("go", "version"))
	fixtures := func(p string) bool { return !strings.HasPrefix(p, "./pkg/x2fbench/") }
	for _, tree := range []string{"alpha", "B0", "B4", "F", "X", "N", "M", "R", "G", "NG", "MG"} {
		got := fmt.Sprintf("%x", sha256.Sum256([]byte(listing(filepath.Join(w, tree), fixtures))))
		note := "new in X2g"
		if x, ok := want[tree]; ok {
			if x != got {
				panic(fmt.Sprintf("%s is %s but X2f recorded %s", tree, got, x))
			}
			note = "equals X2f record"
		}
		fmt.Printf("%s  %s  %s\n", got, tree, note)
	}
	fmt.Print(listing(".", func(p string) bool {
		return !strings.HasPrefix(p, "./evidence/") && (strings.HasSuffix(p, ".go") || p == "./go.mod" || strings.HasSuffix(p, ".sh"))
	}))
}
