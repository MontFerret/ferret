// Run prebuilt test binaries serially. Two opposing rotations balance positions.
package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

func main() {
	root, out, bench := os.Args[1], os.Args[2], os.Args[3]
	modes := os.Args[4:]
	if len(modes) == 0 {
		panic("specify builds")
	}
	if err := os.Mkdir(out, 0755); err != nil {
		panic(err)
	}
	rounds := 14
	if len(modes) == 4 {
		rounds = 16
	}
	if len(modes) == 3 {
		rounds = 18
	}
	for round := 0; round < rounds; round++ {
		for i := range modes {
			j := (round/2 + i) % len(modes)
			if round%2 != 0 {
				j = (round/2 + len(modes) - 1 - i) % len(modes)
			}
			mode := modes[j]
			f, e := os.OpenFile(filepath.Join(out, mode+".txt"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
			if e != nil {
				panic(e)
			}
			fmt.Println(round+1, mode)
			cmd := exec.Command(filepath.Join(root, mode+".bin"), "-test.run=^$", "-test.bench="+bench, "-test.benchmem", "-test.benchtime=150ms", "-test.count=1", "-test.cpu=2")
			cmd.Stdout = f
			cmd.Stderr = f
			t := time.Now()
			e = cmd.Run()
			f.Close()
			if e != nil {
				panic(e)
			}
			fmt.Println("elapsed", time.Since(t))
		}
	}
}
