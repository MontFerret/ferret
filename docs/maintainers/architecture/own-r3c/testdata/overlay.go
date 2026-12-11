// Run from own-r3c. All rewrites target temporary copies.
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func must(err error) {
	if err != nil {
		panic(err)
	}
}

func read(path string) string {
	b, err := os.ReadFile(path)
	must(err)

	return string(b)
}

func main() {
	if len(os.Args) != 4 {
		panic("overlay.go ROOT OUT stock|outcome|candidate")
	}

	root, err := filepath.Abs(os.Args[1])
	must(err)
	dir, err := filepath.Abs(os.Args[2])
	must(err)

	mode := os.Args[3]
	if mode != "stock" && mode != "outcome" && mode != "candidate" {
		panic(mode)
	}

	must(os.MkdirAll(dir, 0755))
	base := exec.Command("git", "diff", "--quiet", "f25f1b9817b2fe55bee833133bb688dbf2e87be3", "--", "pkg", "go.mod", "go.sum", "docs/maintainers/architecture/own-r3a", "docs/maintainers/architecture/own-r3b")
	base.Dir = root
	must(base.Run())
	path := filepath.Join(dir, "overlay.json")
	overlay := struct{ Replace map[string]string }{make(map[string]string)}

	setup := "driver := r3cStock{}"
	if mode != "stock" {
		cmd := exec.Command("go", "run", "testdata/returnabi/overlay.go", root, dir, "outcome")
		cmd.Dir = "../own-r3b"
		cmd.Stderr = os.Stderr
		must(cmd.Run())
		must(json.Unmarshal([]byte(read(path)), &overlay))
		setup = "driver := r3ABIBind(4, r3Bind(false, func(_ context.Context, v runtime.Value)(r3ABIReturn,error){return r3ABIValue(v),nil})); vm.research=driver"
	}

	vm := filepath.Join(root, "pkg/vm")
	put := func(name, source string) {
		tmp := filepath.Join(dir, "c_"+name)
		must(os.WriteFile(tmp, []byte(source), 0644))
		overlay.Replace[filepath.Join(vm, name)] = tmp
	}

	put("r3c_bench_test.go", strings.Replace(read("testdata/bench.txt"), "SETUP", setup, 1))
	put("r3c_stock_test.go", read("testdata/stock.txt"))

	if mode == "candidate" {
		src := read(overlay.Replace[filepath.Join(vm, "vm.go")])
		edits := strings.Split(strings.TrimSpace(read("testdata/dispatch.txt")), "\n---\n")
		for _, edit := range edits {
			pair := strings.Split(edit, "\n=>\n")
			if len(pair) != 2 || strings.Count(src, pair[0]) != 1 {
				panic(edit)
			}

			src = strings.Replace(src, pair[0], pair[1], 1)
		}

		put("vm.go", src)
		for _, name := range []string{"runner", "rows", "codec_test", "provider_test", "probes_test", "components_test"} {
			put("r3c_"+name+".go", read("testdata/"+name+".txt"))
		}
	}

	b, err := json.MarshalIndent(overlay, "", "  ")
	must(err)
	must(os.WriteFile(path, b, 0644))
	fmt.Println(path)
}
