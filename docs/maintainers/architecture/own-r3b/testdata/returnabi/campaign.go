// Run the two prebuilt benchmark binaries in alternating order.
package main

import (
	"fmt"
	"os"
	"os/exec"
)

func main() {
	if len(os.Args) != 3 {
		panic("usage: campaign.go OUTCOME_TEST VALUE_TEST")
	}

	modes := []string{"outcome", "value"}
	for round := range 4 {
		for offset := range modes {
			i := (round + offset) % len(modes)
			fmt.Printf("round %d mode %s\n", round+1, modes[i])
			cmd := exec.Command(os.Args[i+1], "-test.run=^$", "-test.bench=^BenchmarkR3ABI(Query|Component)$",
				"-test.cpu=1", "-test.benchmem", "-test.count=1", "-test.benchtime=100ms")
			cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
			if err := cmd.Run(); err != nil {
				panic(err)
			}
		}
	}
}
