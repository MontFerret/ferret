// Run from the bundle with go run testdata/campaign.go HISTORICAL INTEGRATION OUTPUT.
package main

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
)

func run(dir string, w io.Writer, name string, args ...string) {
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	cmd.Stdout = w
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		panic(err)
	}
}
func main() {
	if len(os.Args) != 4 {
		panic("usage: HISTORICAL INTEGRATION OUTPUT")
	}
	old, cur, out := os.Args[1], os.Args[2], os.Args[3]
	cwd, err := os.Getwd()
	if err != nil {
		panic(err)
	}
	out, err = filepath.Abs(out)
	if err != nil {
		panic(err)
	}
	for i, mode := range []string{"historical", "integration", "experiment"} {
		root := cur
		revision := "7ddea06439c4110e5ae54be0cfb09849d267fc7b"
		if i == 0 {
			root = old
			revision = "8a2f8ac06c404919aff0ca89d48bde1334ccfcca"
		}
		run(root, os.Stdout, "git", "diff", "--quiet", revision, "--", "pkg", "go.mod", "go.sum")
		path := filepath.Join(out, mode)
		run(cwd, os.Stdout, "go", "run", "testdata/overlay.go", root, path, mode)
		run(root, os.Stdout, "go", "test", "-c", "-overlay", filepath.Join(path, "overlay.json"), "-o", filepath.Join(path, "vm.test"), "./pkg/vm")
	}
	f, err := os.Create(filepath.Join(out, "dispatch.txt"))
	if err != nil {
		panic(err)
	}
	defer f.Close()
	modes := []string{"historical", "integration", "exact", "service", "command"}
	for round := range 5 {
		for idx := range modes {
			mode := modes[(idx+round)%len(modes)]
			binary := mode
			if mode != "historical" && mode != "integration" {
				binary = "experiment"
			}
			fmt.Fprintf(f, "round %d mode %s\n", round+1, mode)
			run(cur, f, filepath.Join(out, binary, "vm.test"), "-test.run=^$", "-test.bench=^BenchmarkR3Dispatch$/^"+mode+"$", "-test.benchmem", "-test.cpu=1", "-test.benchtime=100ms", "-test.count=1")
		}
	}
}
