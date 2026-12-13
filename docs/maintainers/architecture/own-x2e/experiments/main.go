// Command ownx2e builds the candidate in a fresh sibling of the Astra controls.
package main

import (
	"fmt"
	"go/format"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

var builds, dst string

func check(e error) {
	if e != nil {
		panic(e)
	}
}
func read(path string) string { b, e := os.ReadFile(path); check(e); return string(b) }
func save(name, body string) {
	b, e := format.Source([]byte(body))
	if e != nil {
		panic(fmt.Errorf("%s: %w", name, e))
	}
	out := filepath.Join(dst, name)
	check(os.MkdirAll(filepath.Dir(out), 0755))
	check(os.WriteFile(out, b, 0644))
}
func from(build, name string) string { return read(filepath.Join(builds, build, name)) }
func replace(s string, pairs ...string) string {
	for len(pairs) > 0 {
		if strings.Count(s, pairs[0]) != 1 {
			panic("ambiguous or missing anchor " + pairs[0])
		}
		s = strings.Replace(s, pairs[0], pairs[1], 1)
		pairs = pairs[2:]
	}
	return s
}
func span(s, start, end, body string) string {
	i := strings.Index(s, start)
	if i < 0 {
		panic(start)
	}
	j := strings.Index(s[i:], end)
	if j < 0 {
		panic(end)
	}
	return s[:i] + body + s[i+j:]
}
func overlay(dir string) {
	check(filepath.WalkDir(dir, func(path string, d fs.DirEntry, e error) error {
		if e != nil {
			return e
		}
		if !d.IsDir() {
			n, e := filepath.Rel(dir, path)
			check(e)
			if _, e = os.Stat(filepath.Join(dst, n)); !os.IsNotExist(e) {
				panic("overlay collision " + n)
			}
			save(n, read(path))
		}
		return nil
	}))
}
func main() {
	if len(os.Args) != 4 {
		panic("usage: go run . DIRECTORY-WITH-B1s-AND-B4 FABLE-EXPERIMENTS ASTRA-EXPERIMENTS")
	}
	builds = os.Args[1]
	dst = filepath.Join(builds, "X2e")
	check(os.Mkdir(dst, 0755))
	check(os.CopyFS(dst, os.DirFS(filepath.Join(builds, "B1s"))))
	ledger()
	consumers()
	fixtures(os.Args[2])
	inherit()
	tools(os.Args[3])
	overlay("testdata/candidate")
}
