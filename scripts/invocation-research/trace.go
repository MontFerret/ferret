package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func (c *campaign) trace() error {
	dir := filepath.Join(c.work, "batched")
	data, err := os.ReadFile(filepath.Join(dir, "pkg/vm/call_host.go"))
	if err != nil {
		return err
	}
	source, err := replaceOnce(string(data), "ctx := route.nextHostAttempt()", "ctx := route.nextHostAttempt()\n\tif trace, ok := ctx.Value(\"ferret-research-trace\").(func(string)); ok { trace(desc.DisplayName) }")
	if err != nil {
		return err
	}
	generated := filepath.Join(c.work, "trace-call_host.go")
	if err := writeHashed(generated, []byte(source)); err != nil {
		return err
	}
	replacements := map[string]string{
		filepath.Join(dir, "pkg/vm/call_host.go"):               generated,
		filepath.Join(dir, "pkg/engine/research_trace_test.go"): filepath.Join(c.root, bundle, "fixtures/trace.go.txt"),
	}
	if err := c.writeOverlay("trace", replacements); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(c.out, "example-traces.jsonl"), nil, 0644); err != nil {
		return err
	}
	if err := c.command(dir, "example-traces.jsonl", []string{"GOTOOLCHAIN=local", "RESEARCH_EXAMPLE_ROOT=" + filepath.Join(c.work, "corpus-examples/examples")}, "go", "test", "-json", "-count=1", "-overlay="+filepath.Join(c.work, "trace-overlay.json"), "-run=^TestResearchExampleTrace$", "./pkg/engine"); err != nil {
		return err
	}
	file, err := os.Open(filepath.Join(c.out, "example-traces.jsonl"))
	if err != nil {
		return err
	}
	defer file.Close()
	scan := bufio.NewScanner(file)
	leaves := 0
	for scan.Scan() {
		var event struct{ Action, Test string }
		if err := json.Unmarshal(scan.Bytes(), &event); err != nil {
			return err
		}
		if event.Action == "pass" && strings.HasPrefix(event.Test, "TestResearchExampleTrace/") {
			leaves++
		}
	}
	if err := scan.Err(); err != nil {
		return err
	}
	if leaves != 12 {
		return fmt.Errorf("example trace has %d passing leaves, want 12", leaves)
	}
	return nil
}
