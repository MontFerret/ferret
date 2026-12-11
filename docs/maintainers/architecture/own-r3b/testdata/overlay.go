// Run from own-r3b. Compose the immutable R3a VM overlay in a temporary directory.
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func check(err error) {
	if err != nil {
		panic(err)
	}
}
func read(path string) string { b, err := os.ReadFile(path); check(err); return string(b) }
func replace(s, old, new string) string {
	if strings.Count(s, old) != 1 {
		panic("unexpected R3a input: " + old)
	}
	return strings.Replace(s, old, new, 1)
}

func main() {
	if len(os.Args) != 3 {
		panic("usage: overlay.go ROOT OUTPUT")
	}
	root, err := filepath.Abs(os.Args[1])
	check(err)
	dir, err := filepath.Abs(os.Args[2])
	check(err)
	baseline := exec.Command("git", "diff", "--quiet", "a13768556283b5e218db5dfc03b56af88ff90f2c", "--", "pkg", "go.mod", "go.sum", "docs/maintainers/architecture/own-r3a")
	baseline.Dir = root
	check(baseline.Run())
	gen := exec.Command("go", "run", "testdata/overlay.go", root, dir, "experiment")
	gen.Dir = "../own-r3a"
	gen.Stdout = os.Stdout
	gen.Stderr = os.Stderr
	check(gen.Run())
	path := filepath.Join(dir, "overlay.json")
	var overlay struct{ Replace map[string]string }
	check(json.Unmarshal([]byte(read(path)), &overlay))
	edit := func(name string, rewrite func(string) string) {
		path := overlay.Replace[filepath.Join(root, "pkg/vm", name)]
		check(os.WriteFile(path, []byte(rewrite(read(path))), 0644))
	}
	edit("vm.go", func(s string) string {
		return replace(s, "ctx=r3PlainContext(ctx)", "if vm.research.mode==\"operation\"{ctx=r3bPlain(ctx)}else{ctx=r3PlainContext(ctx)}")
	})
	edit("r3a_result.go", func(s string) string {
		return replace(s, "_ = e.abort(nil)", "if cleanup:=e.abort(nil);cleanup!=nil && e.mode==\"operation\"{r3bReport(e.report,cleanup)}")
	})
	publication, err := filepath.Abs("testdata/publication.txt")
	check(err)
	overlay.Replace[filepath.Join(root, "pkg/internal/ownership/r3b_publication.go")] = publication
	edit("r3a_protocol.go", func(s string) string {
		s = replace(s, "commands []r3Binding[r3Outcome]", "operations []r3Binding[r3bOutcome]\n report func(error)\n commands []r3Binding[r3Outcome]")
		s = replace(s, "if e.mode != \"command\" {", "if e.mode != \"command\" && e.mode != \"operation\" {")
		s = replace(s, "if e.mode != \"exact\" {", "if e.mode != \"exact\" && e.mode != \"operation\" {")
		return replace(s, "out, err := r3Call(ctx, &e.commands", "if e.mode==\"operation\" {out,err:=r3Call(ctx,&e.operations[call.ID],call,reg,scratch);return e.managed(ctx,out,err)}\n out, err := r3Call(ctx, &e.commands")
	})
	edit("r3a_binding_test.go", func(s string) string {
		s = replace(s, "\"exact\", \"service\", \"command\"", "\"service\", \"command\", \"operation\"")
		return replace(s, "case \"command\":", "case \"operation\":\n e.operations=r3bBind(f,many)\n case \"command\":")
	})
	edit("r3a_workload_test.go", func(s string) string {
		return replace(s, "{\"context\", 0, false}, ", "")
	})
	for _, pair := range [][2]string{{"managed", "r3b_managed.go"}, {"witness", "r3b_witness_test.go"}, {"boundaries", "r3b_boundaries_test.go"}, {"cost", "r3b_cost_test.go"}, {"comparison", "r3b_comparison_test.go"}} {
		src, err := filepath.Abs("testdata/" + pair[0] + ".txt")
		check(err)
		overlay.Replace[filepath.Join(root, "pkg/vm", pair[1])] = src
	}
	b, err := json.MarshalIndent(overlay, "", "  ")
	check(err)
	check(os.WriteFile(path, b, 0644))
	fmt.Println(path)
}
