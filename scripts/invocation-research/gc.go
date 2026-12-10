package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func (c *campaign) gcCost() error {
	names := []string{"batched", "independent", "two-word"}
	for _, name := range names {
		data, err := os.ReadFile(filepath.Join(c.work, name+"-overlay.json"))
		if err != nil {
			return err
		}
		var overlay struct{ Replace map[string]string }
		if err := json.Unmarshal(data, &overlay); err != nil {
			return err
		}
		overlay.Replace[filepath.Join(c.work, name, "pkg/vm/gc_research_test.go")] = filepath.Join(c.root, bundle, "fixtures/gc.go.txt")
		if err := c.writeOverlay(name+"-gc", overlay.Replace); err != nil {
			return err
		}
		binary := c.binary(name, "gc")
		if err := c.command(filepath.Join(c.work, name), "gc-build.log", []string{"CGO_ENABLED=0", "GOTOOLCHAIN=local"}, "go", "test", "-c", "-overlay="+filepath.Join(c.work, name+"-gc-overlay.json"), "-o", binary, "./pkg/vm"); err != nil {
			return err
		}
		log := "gc-discovery-" + name + ".txt"
		if err := c.command(c.work, log, nil, binary, "-test.list=^TestResearchGC$"); err != nil {
			return err
		}
		discovered, err := os.ReadFile(filepath.Join(c.out, log))
		if err != nil {
			return err
		}
		if !strings.Contains(string(discovered), "TestResearchGC\n") {
			return fmt.Errorf("GC selector empty: %s", name)
		}
	}
	for _, consult := range []string{"untouched", "consulted"} {
		for _, mode := range []string{"none", "fixed16", "sparse32", "all"} {
			for _, count := range []string{"65536", "1048576"} {
				for repeat, order := range balancedOrders(names) {
					for _, name := range order {
						if err := c.command(c.work, "gc-"+name+".jsonl", []string{"GOMAXPROCS=1", "FERRET_RESEARCH_GC=1", "RESEARCH_MODE=" + mode, "RESEARCH_CONSULT=" + consult, "RESEARCH_COUNT=" + count}, c.binary(name, "gc"), "-test.run=^TestResearchGC$", "-test.v", "-test.count=1"); err != nil {
							return fmt.Errorf("GC round %d: %w", repeat, err)
						}
					}
				}
			}
		}
	}
	return nil
}
