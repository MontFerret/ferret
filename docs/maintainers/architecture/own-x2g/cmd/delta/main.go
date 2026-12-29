// Command delta compares complete Go JSON test inventories and assertion text.
// Run on raw or compressed -json logs from the same Go 1.27 toolchain.
package main

import (
	"compress/gzip"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"os"
	"slices"
	"strings"
)

type (
	event   struct{ Package, Test, Action, Output, OutputType string }
	outcome struct {
		status, diagnostic string
		parent             bool
	}
	inventory map[string]outcome
)

func must(err error) {
	if err != nil {
		panic(err)
	}
}

func load(path string) inventory {
	f, err := os.Open(path)
	must(err)
	defer f.Close()

	var in io.Reader = f
	if strings.HasSuffix(path, ".gz") {
		z, err := gzip.NewReader(f)
		must(err)
		defer z.Close()
		in = z
	}

	d := json.NewDecoder(in)
	cases := inventory{}

	for {
		var e event
		err := d.Decode(&e)
		if err == io.EOF {
			break
		}

		must(err)

		key := strings.TrimPrefix(e.Package, "github.com/MontFerret/ferret/v2/") + " " + e.Test
		c := cases[key]

		switch e.Action {
		case "start", "run":
			if c.status != "" {
				panic("duplicate start " + key)
			}

			c.status = "running"
		case "pass", "fail", "skip":
			if c.status != "running" {
				panic("unexpected terminal " + key)
			}

			c.status = e.Action
		case "build-fail":
			panic(e.Output)
		case "output":
			if e.Test == "" || e.OutputType == "frame" {
				continue
			}

			// TestDecode prints the absolute source file including the
			// export directory. Preserve file, line and assertion content.
			c.diagnostic += strings.ReplaceAll(e.Output, "/exports/G/pkg/sdk/decode_test.go", "/exports/X/pkg/sdk/decode_test.go")
		default:
			continue
		}

		cases[key] = c
	}

	if len(cases) == 0 {
		panic("empty run")
	}

	for k, c := range cases {
		if c.status == "" || c.status == "running" {
			panic("incomplete " + k)
		}

		_, name, _ := strings.Cut(k, " ")

		// A single t.Run name may contain several slashes.
		for i := strings.LastIndex(name, "/"); i >= 0; i = strings.LastIndex(name[:i], "/") {
			parent := k[:len(k)-len(name)+i]
			p, ok := cases[parent]
			if !ok {
				continue
			}

			p.parent = true
			cases[parent] = p

			break
		}
	}

	return cases
}

func printSummary(id string, r inventory) {
	count := map[string]int{}

	for k, c := range r {
		_, name, _ := strings.Cut(k, " ")
		if name == "" {
			count["package"]++

			continue
		}

		if !strings.Contains(name, "/") {
			count["top "+c.status]++
		}

		if !c.parent {
			count["leaf "+c.status]++

			if c.status == "fail" && c.diagnostic == "" {
				panic("no assertion: " + k)
			}
		}
	}

	fmt.Println(id, count)
}

func main() {
	if len(os.Args) != 3 {
		panic("usage: go run ./cmd/delta REFERENCE CANDIDATE")
	}

	a, b := load(os.Args[1]), load(os.Args[2])
	printSummary("reference", a)
	printSummary("candidate", b)

	keys := maps.Clone(a)
	maps.Copy(keys, b)

	changed := 0
	for _, k := range slices.Sorted(maps.Keys(keys)) {
		x, y := a[k], b[k]
		if x.status != y.status || x.parent != y.parent || (x.status == "fail" || x.status == "skip") && x.diagnostic != y.diagnostic {
			fmt.Printf("difference %s\n%+v\n%+v\n", k, x, y)
			changed++
		}
	}

	fmt.Printf("compared %d package and case identities, %d differences\n", len(keys), changed)

	if changed > 0 {
		os.Exit(1)
	}
}
