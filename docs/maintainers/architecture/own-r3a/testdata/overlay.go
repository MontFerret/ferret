// Run from the bundle with go run testdata/overlay.go ROOT OUTPUT MODE.
package main

import (
	"encoding/json"
	"fmt"
	"os"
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
		panic("unexpected source at " + old)
	}
	return strings.Replace(s, old, new, 1)
}
func main() {
	if len(os.Args) != 4 {
		panic("usage: ROOT OUTPUT historical|integration|experiment")
	}
	root, err := filepath.Abs(os.Args[1])
	check(err)
	dir, err := filepath.Abs(os.Args[2])
	check(err)
	mode := os.Args[3]
	check(os.MkdirAll(dir, 0755))
	files := map[string]string{}
	add := func(name, contents string) {
		path := filepath.Join(dir, filepath.Base(name))
		check(os.WriteFile(path, []byte(contents), 0644))
		files[filepath.Join(root, "pkg/vm", name)] = path
	}
	alias := "runtime.CallContext"
	if mode == "historical" {
		alias = "context.Context"
	}
	common := strings.ReplaceAll(read("testdata/workload.txt"), "CALLCONTEXT", alias)
	add("r3a_workload_test.go", common)
	if os.Getenv("R3A_COLD") == "1" {
		add("r3a_cold_test.go", read("testdata/cold.txt"))
	}
	switch mode {
	case "experiment":
		vm := read(filepath.Join(root, "pkg/vm/vm.go"))
		vm = replace(vm, "type VM struct {", "type VM struct {\n research *r3Execution")
		vm = replace(vm, "var hostContext runtime.CallContext", "var hostContext runtime.CallContext\n if vm.research!=nil && vm.research.mode!=\"exact\" {ctx=r3PlainContext(ctx)}")
		start := "if hostContext == nil {"
		vm = replace(vm, start, `if research := vm.research; research != nil {
    out, err := research.dispatch(ctx, cancellation, call, hostFn, reg, &state.scratch)
    state.setCallResult(pc, op, dst, out, err)
    break
   }
   `+start)
		vm = replace(vm, "func (vm *VM) Run(ctx context.Context, env *Environment) (*Result, error) {", "func (vm *VM) Run(ctx context.Context, env *Environment) (result *Result, err error) {\n if vm!=nil && vm.research!=nil { defer vm.research.finishRun(&result,&err) }")
		debug := read(filepath.Join(root, "pkg/vm/debug.go"))
		debug = replace(debug, "result := d.vm.state.finishRun(root)", "result := d.vm.state.finishRun(root)\n if e:=d.vm.research;e!=nil {var err error;result,err=e.attach(result);if err!=nil{return d.terminate(err,nil,0),nil}}")
		debug = replace(debug, "if closeErr := d.vm.state.endRunWithError(); closeErr != nil {", "if e:=d.vm.research;e!=nil {err=e.abort(err)}\n if closeErr := d.vm.state.endRunWithError(); closeErr != nil {")
		debug = replace(debug, "d.closeErr = errors.Join(d.closeErr, d.vm.Close())", "if e:=d.vm.research;e!=nil {d.closeErr=e.abort(d.closeErr)}\n d.closeErr = errors.Join(d.closeErr, d.vm.Close())")
		add("debug.go", debug)
		result := read(filepath.Join(root, "pkg/vm/result.go"))
		result = replace(result, "Result struct {", "Result struct {\n r3 r3Detached")
		result = replace(result, "func (r *Result) Close() error {", "func (r *Result) r3LegacyClose() error {")
		add("result.go", result)
		add("r3a_result.go", read("testdata/result.txt"))
		add("vm.go", vm)
		add("r3a_protocol.go", read("testdata/protocol.txt"))
		add("r3a_binding_test.go", read("testdata/binding.txt"))
		add("r3a_cases_test.go", read("testdata/cases.txt"))
		add("r3a_boundaries_test.go", read("testdata/boundaries.txt"))
	case "historical", "integration":
		add("r3a_stock_test.go", strings.ReplaceAll(read("testdata/stock.txt"), "MODE", mode))
	default:
		panic("unknown mode")
	}
	b, err := json.MarshalIndent(map[string]any{"Replace": files}, "", "  ")
	check(err)
	file := filepath.Join(dir, "overlay.json")
	check(os.WriteFile(file, b, 0644))
	fmt.Println(file)
}
