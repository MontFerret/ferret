// Alternate section order, with each binary occupying each position twice.
package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

func main() {
	if len(os.Args) != 2 {
		panic("campaign.go OUT")
	}

	modes := []string{"stock", "outcome", "candidate"}
	for round := range 6 {
		for i := range 3 {
			j := (round + i) % 3
			if round >= 3 {
				j = (round + 3 - i) % 3
			}

			mode := modes[j]
			fmt.Printf("round %d mode %s\n", round+1, mode)

			bench := "^BenchmarkR3cOrdinary$"
			if mode == "candidate" {
				bench = "^BenchmarkR3c(Ordinary|Component)$"
			}

			cmd := exec.Command(filepath.Join(os.Args[1], mode, "vm.test"), "-test.cpu=1", "-test.run=^$", "-test.bench="+bench, "-test.benchtime=150ms", "-test.benchmem", "-test.count=1")
			cmd.Stdout = os.Stdout
			cmd.Stderr = os.Stderr
			if err := cmd.Run(); err != nil {
				panic(err)
			}
		}
	}
}
