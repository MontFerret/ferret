// Command ownx2d replays the source overlays into disposable, pinned archives.
package main

import (
	"fmt"
	"go/format"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
)

const module = "github.com/MontFerret/ferret/v2"
const base = "e11ab2346763e0e873b0bea35af2b45122571aee"
const alpha = "e48730424a7c1466c81b4fb34c826180b9c65be3"
const astra = "28b435d20e949083ca788b8cbdfd6c7b8ae15e5c"
const fable = "83f60f7c4c3a42411465ca01e7db3046da068d9a"
const prior = "docs/maintainers/architecture/own-x2c/"

var root string
var builds = []string{"B0", "B1", "B2", "B3", "B1s", "S1", "S2", "B4"}

func must(err error) {
	if err != nil {
		panic(err)
	}
}
func read(name string) string { b, err := os.ReadFile(name); must(err); return string(b) }
func write(name, body string) {
	must(os.MkdirAll(filepath.Dir(name), 0755))
	must(os.WriteFile(name, []byte(body), 0644))
}
func save(name, body string) {
	b, err := format.Source([]byte(body))
	if err != nil {
		panic(fmt.Sprintf("%s: %s\n%s", name, err, body))
	}
	write(filepath.Join(root, name), string(b))
}
func file(name string) string { return read(filepath.Join(root, name)) }
func overlay(name string) {
	dir := "testdata/" + name
	must(filepath.Walk(dir, func(path string, info os.FileInfo, e error) error {
		must(e)
		if !info.IsDir() {
			if _, err := os.Stat(filepath.Join(root, strings.TrimPrefix(path, dir+"/"))); err == nil && name != "replace" && strings.TrimPrefix(path, dir+"/") != "pkg/encoding/internal/codecutil/iterator.go" {
				panic("unexpected overlay collision: " + path)
			}
			save(strings.TrimPrefix(path, dir+"/"), read(path))
		}
		return nil
	}))
}
func sub(s string, pairs ...string) string {
	for i := 0; i < len(pairs); i += 2 {
		if !strings.Contains(s, pairs[i]) {
			panic("missing anchor: " + pairs[i])
		}
		s = strings.ReplaceAll(s, pairs[i], pairs[i+1])
	}
	return s
}
func span(s, a, b, repl string) string {
	i := strings.Index(s, a)
	if i < 0 {
		panic(a)
	}
	j := strings.Index(s[i:], b)
	if j < 0 {
		panic(b)
	}
	return s[:i] + repl + s[i+j:]
}
func imp(s string) string {
	return sub(s, "import (", "import (\n\""+module+"/pkg/internal/lifetime\"\n")
}
func export(dir, rev string) {
	must(os.Mkdir(dir, 0755))
	c := exec.Command("git", "archive", rev)
	t := exec.Command("tar", "-x", "-C", dir)
	p, err := c.StdoutPipe()
	must(err)
	t.Stdin = p
	must(c.Start())
	must(t.Run())
	must(c.Wait())
}
func main() {
	if len(os.Args) < 2 {
		panic("usage: go run . NEW-DIRECTORY [build ...]")
	}
	w, err := filepath.Abs(os.Args[1])
	must(err)
	for _, line := range strings.Split(strings.TrimSpace(read("pins.tsv")), "\n") {
		fields := strings.Fields(line)
		must(exec.Command("git", "cat-file", "-e", fields[1]+"^{commit}").Run())
	}
	targets := append([]string{"alpha"}, builds...)
	if len(os.Args) > 2 {
		targets = os.Args[2:]
	}
	must(os.MkdirAll(w, 0755))
	for _, id := range targets {
		if id != "alpha" && !strings.Contains(" "+strings.Join(builds, " ")+" ", " "+id+" ") {
			panic(id)
		}
		root = filepath.Join(w, id)
		if id == "alpha" {
			export(root, alpha)
			continue
		}
		export(root, base)
		if id == "B0" {
			continue
		}
		stripped := id != "B1" && id != "B2"
		scoped := id != "B1" && id != "B1s" && id != "B3"
		if stripped {
			strip()
		}
		if id == "B3" {
			continue
		}
		overlay("core")
		if stripped {
			overlay("replace")
			must(os.Remove(filepath.Join(root, "pkg/engine/internal/session/output_resources.go")))
			migrate()
			producers(scoped)
		} else {
			legacyResult()
		}
		execution(scoped)
		if scoped {
			scopes(id, stripped)
		}
		if stripped && scoped {
			overlay("tests")
		}
	}
}

func strip() {
	name := "pkg/vm/state.go"
	s := sub(file(name), "\t\"io\"\n", "")
	s = span(s, "if s.owned.Empty() && s.deferred.Empty()", "func (s *execState) resetRunStorage", `s.resetRunStorage()
 return result
 }
 `)
	s = span(s, "var (\n\t\tretKey", "s.windows.Release(s.registers)", "s.cleanupCurrentCells()\n")
	s = span(s, "if retOwned {", "s.pc = frame.ReturnPC", "}\n")
	s = span(s, "// decAliasAndMaybeDiscard", "func (s *execState) valueOf", `func (s *execState) cleanupCurrentCells(){
 for _,h:=range s.cellHandles{s.cells.Delete(h)}
 s.cellHandles=s.cellHandles[:0]
 }
 `)
	s = span(s, "func (s *execState) aliasOwnedValue", "func (s *execState) udfByID", `func(s *execState)makeCell(dst bytecode.Operand,v runtime.Value)runtime.Value{
 h:=s.cells.New(normalizeValue(v));s.cellHandles=append(s.cellHandles,h)
 return s.writeBorrowedRegister(dst,h)
 }
 func(s *execState)loadCell(dst bytecode.Operand,h mem.CellHandle)(runtime.Value,error){
 v,ok:=s.cells.Get(h)
 if !ok{return runtime.None,runtime.Error(runtime.ErrInvalidOperation,"invalid cell handle")}
 return s.writeBorrowedRegister(dst,v),nil
 }
 func(s *execState)storeCell(h mem.CellHandle,v runtime.Value)error{
 if !s.cells.Set(h,normalizeValue(v)){return runtime.Error(runtime.ErrInvalidOperation,"invalid cell handle")}
 return nil
 }
 func(s *execState)writeBorrowedRegister(dst bytecode.Operand,v runtime.Value)runtime.Value{
 v=normalizeValue(v)
 if dst.IsRegister(){s.registers[dst]=v}
 return v
 }
 func(s *execState)writeProducedRegister(dst bytecode.Operand,v runtime.Value)runtime.Value{return s.writeBorrowedRegister(dst,v)}
 func(s *execState)copyRegister(dst,src bytecode.Operand)runtime.Value{
 if !src.IsRegister(){return s.writeBorrowedRegister(dst,runtime.None)}
 return s.writeBorrowedRegister(dst,s.registers[src])
 }
 func(s *execState)clearRegister(dst bytecode.Operand){s.writeBorrowedRegister(dst,runtime.None)}
 `)
	s = sub(s, "err := s.deferred.CloseAll()", "var err error")
	s = regexp.MustCompile(`(?m)^\s*s\.(owned|aliases|deferred)[. ].*$`).ReplaceAllString(s, "")
	save(name, s)
	name = "pkg/vm/call_udf.go"
	s = span(file(name), "// Rebuild alias counts", "s.pc = udf.Entry", "")
	s = regexp.MustCompile(`(?m)^\s*(var ownedArgs |s\.(owned|aliases)[. ]|OwnedResources:|Aliases:).*$`).ReplaceAllString(s, "")
	save(name, sub(s, `"github.com/MontFerret/ferret/v2/pkg/vm/internal/mem"`, ""))
	name = "pkg/vm/vm.go"
	s = regexp.MustCompile(`(?m)^\s*state\.retireOwnership.*$`).ReplaceAllString(file(name), "")
	s = sub(s, "data.WrapIterator(iterator)", "data.NewIterator(iterator)")
	s = span(s, "if key, _, ok := mem.ResourceKeyOf(val)", "case bytecode.OpSleep:", `state.writeBorrowedRegister(dst,runtime.None)
 // Only VM-created stream controls still have a legacy explicit CLOSE route.
 var closeErr error
 switch v:=val.(type){
 case *data.StreamValue:closeErr=v.Close()
 case *data.StreamGroupValue:closeErr=v.Close()
 case *data.StreamGroupIterator:closeErr=v.Close()
 case *data.ClosableIterator:closeErr=v.Close()
 }
 if closeErr!=nil{state.raiseRuntimeAt(pc,closeErr,recoverDefault,bytecode.NoopOperand,nil,false)}
 `)
	save(name, s)
}

func legacyResult() {
	name := "pkg/vm/result.go"
	s := imp(file(name))
	s = sub(s, "set          mem.CloserSet", "policy lifetime.Policy\n converting bool\n fault error\n set mem.CloserSet", "r.materialized = true", "r.materialized = true\n r.converting=true\n defer func(){r.converting=false}()", "r.closed = true", "if r.converting{return lifetime.ErrBusy};r.closed = true")
	s = span(s, "if r.set.Len() == 0", "return r.set.CloseAll()", "")
	save(name, sub(s, "return r.set.CloseAll()", "return lifetime.Join(r.set.CloseAll(),lifetime.Join(r.fault,r.policy.Close()))"))
}

func execution(scoped bool) {
	name := "pkg/vm/vm_options.go"
	save(name, sub(file(name), "config struct {", "config struct {\n limit int", "return config{", "return config{limit:256,"))
	name = "pkg/vm/vm.go"
	s := imp(file(name))
	cleanup := "var fault error"
	if scoped {
		cleanup = `vm.state.unwind(-1,0);fault:=vm.state.cleanup;vm.state.cleanup=nil`
	}
	s = span(s, "switch vm.config.panicPolicy {", "// Close permanently", `
 run:=lifetime.Begin(ctx,lifetime.Policy{Limit:vm.config.limit})
 var value runtime.Value
 var err error
 defer func(){
  if p:=recover();p!=nil{
   run.Stop()
   `+cleanup+`
   vm.state.endRun()
   if cleanupErr:=lifetime.Join(fault,run.End());cleanupErr!=nil{log.Printf("cleanup during panic: %v",cleanupErr)}
   panic(p)
  }
 }()
 if vm.config.panicPolicy==PanicPropagate{value,err=vm.runUnchecked(run,env)}else{value,err=vm.runRecovered(run,env)}
 run.Stop()
 `+cleanup+`
 if err!=nil{
  vm.state.endRun()
  return nil,lifetime.Join(err,lifetime.Join(fault,run.End()))
 }
 policy:=run.Handoff()
 var r *Result
 if bench!=nil{r=vm.state.finishRunInto(value,bench)}else{r=vm.state.finishRun(value)}
 r.policy=policy
 r.fault=fault
 return r,nil
 }
 `)
	save(name, sub(s, "\"io\"", "\"io\"\n\"log\""))
}
