// Command invocation-research replays the isolated Task 2.7i.3b experiments.
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
)

func main() {
	phase := flag.String("phase", "all", "prepare, smoke, historical, prototypes, defer-ablation, mixed, components, retention, gc, profiles, cold-profiles, verify, corpus, trace, sources, manifest, analysis, or all")
	work := flag.String("work", filepath.Join(os.TempDir(), "ferret-27i3b"), "disposable snapshots and executables")
	out := flag.String("out", "", "evidence directory (defaults to the research bundle)")
	flag.Parse()
	root, err := os.Getwd()
	if err != nil {
		panic(err)
	}
	if *out == "" {
		*out = filepath.Join(root, bundle, "evidence")
	}
	c := campaign{root: root, work: *work, out: *out}
	if err := c.run(*phase); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
