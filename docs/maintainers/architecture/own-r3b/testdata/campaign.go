// Run from own-r3b after producing an overlay test binary.
package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

func main() {
	if len(os.Args) != 2 {
		panic("usage: campaign.go VM_TEST")
	}
	binary, err := filepath.Abs(os.Args[1])
	if err != nil {
		panic(err)
	}
	modes := []string{"command", "service", "operation"}
	run := func(bench, time string) {
		cmd := exec.Command(binary, "-test.run=^$", "-test.bench="+bench, "-test.cpu=1", "-test.benchmem", "-test.count=1", "-test.benchtime="+time)
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		if err := cmd.Run(); err != nil {
			panic(err)
		}
	}
	for round := range 5 {
		for idx := range modes {
			mode := modes[(idx+round)%len(modes)]
			fmt.Println("round", round+1, "mode", mode)
			run("^BenchmarkR3Dispatch$/^"+mode+"$", "100ms")
			run("^Benchmark(R3Setup|R3bPair)$/^"+mode+"$", "200ms")
		}
		run("^Benchmark(R3Descriptor|R3bOperation|R3bScope)$", "200ms")
	}
}
