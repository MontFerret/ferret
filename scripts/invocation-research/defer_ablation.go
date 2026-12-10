package main

import "path/filepath"

func (c *campaign) deferAblation() error {
	if err := c.snapshot("frame-merged", historical[3].sha); err != nil {
		return err
	}
	if err := c.prepareOverlays("frame-merged"); err != nil {
		return err
	}
	if err := c.command(filepath.Join(c.work, "frame-merged"), "race-frame-merged.jsonl", []string{"CGO_ENABLED=1", "GOTOOLCHAIN=local"}, "go", "test", "-race", "-count=3", "-json", "-overlay="+filepath.Join(c.work, "frame-merged-overlay.json"), "./pkg/vm", "./pkg/internal/invocation", "./pkg/internal/cleanup", "./pkg/internal/ownership", "./pkg/engine"); err != nil {
		return err
	}
	if err := c.command(c.work, "smoke-frame-merged.txt", nil, c.binary("frame-merged", "vm"), "-test.run=^TestResearchInvocationContracts$", "-test.v", "-test.bench=^BenchmarkResearchWorkload$", "-test.benchtime=1x", "-test.cpu=1"); err != nil {
		return err
	}
	if err := c.measure("defer-ablation", []string{"two-word", "frame", "frame-merged"}, []selection{
		{"vm", "^BenchmarkCancellationSafepoint$/^HostCallSequence$/^Background$"},
		{"vm", "^BenchmarkCallContext(HostLoop|BorrowedHostLoop)$"},
	}, "1s"); err != nil {
		return err
	}
	if err := c.retentionVariant("frame-merged"); err != nil {
		return err
	}
	if err := c.captureProfile("frame-merged", "frame-merged", "vm", "^BenchmarkCallContextHostLoop$", "3s"); err != nil {
		return err
	}
	for _, name := range []string{"batched", "two-word", "frame", "frame-merged"} {
		if err := c.command(c.work, "assembly-"+name+".txt", nil, "go", "tool", "objdump", "-s", "github.com/MontFerret/ferret/v2/pkg/vm.callCachedHostFunction$", c.binary(name, "vm")); err != nil {
			return err
		}
	}
	return c.recordFixtures()
}
