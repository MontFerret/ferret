// Command ownx2i builds separate audit and timing copies of pinned exports.
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"time"
)

func main() {
	args := os.Args[1:]
	switch args[0] {
	case "run":
		dir, err := filepath.Abs(args[1])
		must(err)
		limit, err := time.ParseDuration(args[2])
		must(err)
		run(dir, limit, selectRows(args[3:]))
	case "analyze":
		analyze(os.Stdin, os.Stdout, selectRows(args[1:]))
	case "build":
		w, err := filepath.Abs(args[1])
		must(err)
		dir, err := filepath.Abs(args[2])
		must(err)
		must(os.Mkdir(dir, 0755))
		host()
		for _, id := range args[3:] {
			build(w, dir, id)
		}
	case "memory":
		dir, err := filepath.Abs(args[1])
		must(err)
		host()
		for _, id := range args[2:] {
			bin := binary(dir, id)
			fmt.Println("memory", id, digest(bin))
			invoke(dir, bin, "-test.v", "-test.run=^TestMemory$", "-test.timeout=120s", "-test.count=1")
		}
	default:
		panic("unknown command")
	}
}

func host() {
	fmt.Println("host", runtime.GOOS, runtime.GOARCH, runtime.Version(), "logical CPUs", runtime.NumCPU())
	for _, key := range []string{"GOMAXPROCS", "GOGC", "GOWORK", "GOTOOLCHAIN", "GOFLAGS", "CGO_ENABLED", "GOPROXY"} {
		fmt.Printf("%s=%s\n", key, os.Getenv(key))
	}
}
