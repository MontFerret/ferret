package main

import (
	"path/filepath"
	"regexp"
	"strings"
)

// As in X2g's cmd/probe, instrument separate disposable copies only. Match
// lock sites in both lifetime files, including q.owner.r.mu.Lock().
func instrument(root string) {
	life := filepath.Join(root, "pkg/internal/lifetime")
	vm := filepath.Join(root, "pkg/vm")
	save(filepath.Join(life, "counters.go"), read("testdata/counters.go"))
	save(filepath.Join(vm, "app_layout.go"), read("testdata/layout.go"))
	b := filepath.Join(life, "boundary.go")
	insert(b, "r := &Root{parent:", "Stats.Roots++; ")
	insert(b, "s := &Boundary{parent:", "Stats.Helpers++; ")
	insert(b, "s.parent, s.up, s.r, s.build =", "Stats.Embedded++; ")
	insert(b, "s.n = &node{", "Stats.Nodes++; ")
	insert(b, "b := new(account)", "Stats.Accounts++; ")
	edit(b, "func lookup(ctx context.Context) handle {", "func lookup(ctx context.Context) handle { Stats.Lookups++;")
	insert(filepath.Join(vm, "guard.go"), "s.guards = append(s.guards,", "lifetime.Stats.Guards++; ")
	lock := regexp.MustCompile(`\b([a-z.]+)\.mu\.Lock\(\)`)
	for _, name := range []string{b, filepath.Join(life, "acquire.go"), filepath.Join(vm, "result.go")} {
		count := "Stats.RootLocks++; "
		if strings.HasSuffix(name, "result.go") {
			count = "lifetime.Stats.ResultLocks++; "
		}

		source := read(name)
		if !lock.Match(source) {
			panic("no lock sites in " + name)
		}

		save(name, lock.ReplaceAll(source, []byte(count+"$0")))
	}
}

func insert(name, match, before string) {
	edit(name, match, before+match)
}

func edit(name, match, replacement string) {
	src := string(read(name))
	if strings.Count(src, match) != 1 {
		panic("missing or ambiguous " + match + " in " + name)
	}

	save(name, []byte(strings.Replace(src, match, replacement, 1)))
}
