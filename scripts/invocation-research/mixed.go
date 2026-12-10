package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func (c *campaign) mixedWorkload() error {
	for _, name := range []string{"batched", "independent", "two-word"} {
		data, err := os.ReadFile(filepath.Join(c.work, name+"-overlay.json"))
		if err != nil {
			return err
		}
		var overlay struct{ Replace map[string]string }
		if err := json.Unmarshal(data, &overlay); err != nil {
			return err
		}
		overlay.Replace[filepath.Join(c.work, name, "pkg/vm/mixed_research_test.go")] = filepath.Join(c.root, bundle, "fixtures/mixed.go.txt")
		if err := c.writeOverlay(name+"-mixed", overlay.Replace); err != nil {
			return err
		}
		binary := c.binary(name, "mixed")
		if err := c.command(filepath.Join(c.work, name), "mixed-build.log", []string{"CGO_ENABLED=0", "GOTOOLCHAIN=local"}, "go", "test", "-c", "-overlay="+filepath.Join(c.work, name+"-mixed-overlay.json"), "-o", binary, "./pkg/vm"); err != nil {
			return err
		}
		log := "mixed-discovery-" + name + ".txt"
		if err := c.command(c.work, log, nil, binary, "-test.list=^BenchmarkResearchMixedEscaping$"); err != nil {
			return err
		}
		discovered, err := os.ReadFile(filepath.Join(c.out, log))
		if err != nil {
			return err
		}
		if !strings.Contains(string(discovered), "BenchmarkResearchMixedEscaping\n") {
			return fmt.Errorf("mixed selector empty: %s", name)
		}
	}
	return c.measure("mixed-escaping", []string{"batched", "independent", "two-word"}, []selection{{"mixed", "^BenchmarkResearchMixedEscaping$"}}, "1s")
}
