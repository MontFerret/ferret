package main

import (
	"path/filepath"
	"strings"
)

// Counters run in a separate, serial, untimed export.
func instrument(dir string) {
	root := filepath.Join(dir, "pkg/internal/lifetime")
	write(filepath.Join(root, "probe.go"), "package lifetime\nvar Lookups, Locks, Children, Checks, Starts int")
	for _, p := range []struct{ file, anchor, counter string }{
		{"boundary", "func Lookup(ctx context.Context) *Boundary {", "Lookups"},
		{"boundary", "func Begin(ctx context.Context, policy Policy) *Boundary {", "Starts"},
		{"tree", "r.mu.Lock()", "Locks"},
		{"tree", "\tp.first = s", "Children"},
		{"offer", "c, ok := returned.(carrier)", "Checks"},
	} {
		path := filepath.Join(root, p.file+".go")
		s := read(path)
		if strings.Count(s, p.anchor) != 1 {
			panic(p.anchor)
		}
		write(path, strings.Replace(s, p.anchor, p.anchor+";"+p.counter+"++;", 1))
	}
}
