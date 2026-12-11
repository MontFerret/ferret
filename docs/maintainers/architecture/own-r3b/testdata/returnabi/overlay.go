// Run from own-r3b. Compose each ABI over the same immutable R3b overlay.
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func main() {
	if len(os.Args) != 4 || (os.Args[3] != "outcome" && os.Args[3] != "value") {
		panic("usage: overlay.go ROOT OUTPUT outcome|value")
	}

	root, err := filepath.Abs(os.Args[1])
	check(err)
	out, err := filepath.Abs(os.Args[2])
	check(err)
	check(os.MkdirAll(out, 0755))

	base := exec.Command("git", "diff", "--quiet", "5646077655ca34297c2deaca33a73f1f781d2ff6", "--",
		"docs/maintainers/architecture/own-r3b/testdata",
		":(exclude)docs/maintainers/architecture/own-r3b/testdata/returnabi")
	base.Dir = root
	check(base.Run())

	build := exec.Command("go", "run", "testdata/overlay.go", root, out)
	build.Stderr = os.Stderr
	check(build.Run())

	path := filepath.Join(out, "overlay.json")
	var overlay struct{ Replace map[string]string }
	check(json.Unmarshal(read(path), &overlay))

	vm := filepath.Join(root, "pkg/vm")
	protocol := overlay.Replace[filepath.Join(vm, "r3a_protocol.go")]
	edited := replace(string(read(protocol)), "operations []r3Binding[r3bOutcome]",
		"abiCallbacks []r3Binding[r3ABIReturn]\n operations []r3Binding[r3bOutcome]")
	edited = replace(edited, `if e.mode=="operation" {out,err:=r3Call`, `if e.mode=="operation" {
		if e.abiCallbacks != nil {
			out, err := r3Call(ctx, &e.abiCallbacks[call.ID], call, reg, scratch)
			return e.resolveABI(ctx, out, err)
		}
		out,err:=r3Call`)
	check(os.WriteFile(protocol, []byte(edited), 0644))

	for name, input := range map[string]string{
		"r3abi_resolver.go":      os.Args[3] + ".txt",
		"r3abi_contract_test.go": "contract.txt",
		"r3abi_cost_test.go":     "cost.txt",
	} {
		src, err := filepath.Abs(filepath.Join("testdata/returnabi", input))
		check(err)
		overlay.Replace[filepath.Join(vm, name)] = src
	}
	src, err := filepath.Abs(filepath.Join("testdata/returnabi", os.Args[3]+"_contract.txt"))
	check(err)
	overlay.Replace[filepath.Join(vm, "r3abi_representation_test.go")] = src

	b, err := json.MarshalIndent(overlay, "", "  ")
	check(err)
	check(os.WriteFile(path, b, 0644))
	fmt.Println(path)
}

func check(err error) {
	if err != nil {
		panic(err)
	}
}

func read(path string) []byte {
	b, err := os.ReadFile(path)
	check(err)
	return b
}

func replace(s, old, new string) string {
	if strings.Count(s, old) != 1 {
		panic("unexpected R3b input: " + old)
	}
	return strings.Replace(s, old, new, 1)
}
