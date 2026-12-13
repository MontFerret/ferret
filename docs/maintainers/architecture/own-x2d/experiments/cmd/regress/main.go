// Command regress turns complete go test -json logs into a leaf failure inventory.
package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

type event struct{ Action, Package, Test, Output string }

func category(key string) string {
	switch {
	case strings.Contains(key, "StdlibCompletesBeforeVMCancellation"):
		return "context"
	case strings.Contains(key, "IteratorCreationOwnsCancellation"):
		return "unpaired"
	case strings.Contains(key, "Debug"):
		return "debug"
	case strings.Contains(key, "Stream") || strings.Contains(key, "Waitfor"):
		return "stream"
	case strings.HasPrefix(key, "pkg/engine"):
		return "output"
	case strings.HasPrefix(key, "pkg/encoding"):
		return "codec"
	case strings.HasPrefix(key, "pkg/vm"):
		return "vm"
	case strings.Contains(key, "Reverse") || strings.Contains(key, "Shuffle") || strings.Contains(key, "Merge"):
		return "destination"
	case strings.HasPrefix(key, "pkg/"):
		return "consumer"
	case strings.HasPrefix(key, "test/spec/exec"):
		return "control"
	case strings.HasPrefix(key, "test/integration/vm"):
		return "fql"
	default:
		return "inspect"
	}
}

func main() {
	const prefix = "github.com/MontFerret/ferret/v2/"
	masks := map[string][]string{}
	first := map[string]string{}
	fmt.Println("arm packages-pass/fail/skip test-events-pass/fail/skip control-fail-events leaf-failures failed-packages")
	for _, id := range []string{"B0", "B1", "B2", "B3", "B1s", "S1", "S2", "B4"} {
		file, e := os.Open(filepath.Join(os.Args[1], id+".log"))
		if e != nil {
			panic(e)
		}
		input := bufio.NewScanner(file)
		input.Buffer(nil, 8<<20)
		status, tests := map[string]int{}, map[string]int{}
		var packages, failed []string
		sample := map[string]string{}
		controls, started := 0, 0
		for input.Scan() {
			var v event
			if err := json.Unmarshal(input.Bytes(), &v); err != nil {
				panic(err)
			}
			pkg := strings.TrimPrefix(v.Package, prefix)
			key := pkg + " " + v.Test
			if v.Test == "" {
				status[v.Action]++
				if v.Action == "start" {
					started++
				}
				if v.Action == "fail" {
					packages = append(packages, pkg)
				}
				continue
			}
			if pkg == "test/spec" && strings.HasPrefix(v.Test, "unexpected panic") {
				if v.Action == "fail" {
					controls++
				}
				continue
			}
			tests[v.Action]++
			if v.Action == "fail" {
				failed = append(failed, key)
			}
			if v.Action == "output" && sample[key] == "" {
				msg := strings.Join(strings.Fields(v.Output), " ")
				if strings.Trim(msg, ".x") == "" || strings.HasSuffix(msg, "total assertions") || msg == "Failures:" || strings.HasPrefix(msg, "* /") {
					continue
				}
				if !strings.Contains(msg, "child GOMAXPROCS=") && msg != "" && !strings.HasPrefix(msg, "===") && !strings.HasPrefix(msg, "---") {
					sample[key] = fmt.Sprintf("%s %.145s", id, msg)
				}
			}
		}
		if input.Err() != nil {
			panic(input.Err())
		}
		file.Close()
		if started != status["pass"]+status["fail"]+status["skip"] || started == 0 || controls != 3 {
			panic("incomplete " + id)
		}
		slices.Sort(packages)
		if len(packages) == 0 {
			packages = []string{"-"}
		}
		slices.Sort(failed)
		leaves := 0
		for i, k := range failed {
			if i+1 < len(failed) && strings.HasPrefix(failed[i+1], k+"/") {
				continue
			}
			if first[k] == "" {
				first[k] = strings.TrimSpace(sample[k])
			}
			masks[k] = append(masks[k], id)
			leaves++
		}
		fmt.Printf("%s %d/%d/%d %d/%d/%d %d %d %s\n", id, status["pass"], status["fail"], status["skip"], tests["pass"], tests["fail"], tests["skip"], controls, leaves, strings.Join(packages, ","))
	}
	fmt.Println("group | affected builds | package and leaf | sample diagnostic (first non-frame output, abbreviated)")
	for _, k := range slices.Sorted(maps.Keys(masks)) {
		if first[k] == "" {
			first[k] = "(no diagnostic)"
		}
		fmt.Printf("%s | %s | %s | %s\n", category(k), strings.Join(masks[k], ","), k, first[k])
	}
}
