// Replay the post-GC probe with fresh processes.
package main

import (
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func main() {
	lab := flag.String("lab", "", "prepared baseline module")
	flag.Parse()
	if *lab == "" {
		panic("supply -lab")
	}

	bin, err := filepath.Abs(filepath.Join(*lab, "heap.test"))
	if err != nil {
		panic(err)
	}

	cmd := exec.Command("go", "test", "-c", "-o", bin)
	cmd.Dir = *lab
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		panic(err)
	}

	fmt.Println("round\tcase\tkept_delta_B\tparent_live\tdropped_delta_B")
	for i := range 5 {
		cmd := exec.Command(bin, "-test.run=^TestRetention$", "-test.cpu=1")
		b, err := cmd.CombinedOutput()
		if err != nil {
			panic(string(b))
		}

		seen := 0
		for line := range strings.Lines(string(b)) {
			if row, ok := strings.CutPrefix(line, "heap\t"); ok {
				fmt.Printf("%d\t%s", i+1, row)
				seen++
			}
		}

		if seen != 10 {
			panic("incomplete probe")
		}
	}
}
