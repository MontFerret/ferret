// Apply the common OWN.X1-A.1 VM experiment to a disposable teardown export.
package main

import (
	"fmt"
	"go/format"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

func check(err error) {
	if err != nil {
		panic(err)
	}
}

func read(path string) string {
	b, err := os.ReadFile(path)
	check(err)
	return string(b)
}

func save(path, src string) {
	b, err := format.Source([]byte(src))
	if err != nil {
		panic(fmt.Errorf("%s: %w", path, err))
	}
	check(os.WriteFile(path, b, 0644))
}

func replace(s, old, next string) string {
	if strings.Count(s, old) != 1 {
		panic("unexpected anchor: " + old)
	}
	return strings.Replace(s, old, next, 1)
}

func section(s, start, end, next string) string {
	i := strings.Index(s, start)
	if i < 0 {
		panic("missing: " + start)
	}
	j := strings.Index(s[i:], end)
	if j < 0 {
		panic("missing: " + end)
	}
	return s[:i] + next + s[i+j:]
}

func main() {
	if len(os.Args) != 2 {
		panic("usage: go run ./testdata/guards EXPORT")
	}
	vm := filepath.Join(os.Args[1], "pkg/vm")
	if _, err := os.Stat(filepath.Join(os.Args[1], ".git")); !os.IsNotExist(err) {
		panic("disposable exports only")
	}
	path := func(name string) string { return filepath.Join(vm, name+".go") }
	fixture := func(name string) string { return read(filepath.Join("testdata/guards", name+".txt")) }
	s := read(path("state"))
	s = replace(s, "\n\t\"io\"", "")
	s = replace(s, `"github.com/MontFerret/ferret/v2/pkg/internal/ownership"`, "")
	s = replace(s, "execState struct {", "execState struct {\n guards []xaGuard")
	s = section(s, "// endRunWithError", "func (s *execState) popFrame", `func (s *execState) endRunWithError() error {
 closeErr := s.closeGuards(0, -1)
 for s.popFrame(){}
 s.resetRunStorage()
 return closeErr
 }

 `)
	s = section(s, "// finishRunInto", "func (s *execState) resetRunStorage", `func (s *execState) finishRunInto(root runtime.Value, result *Result) *Result {
 s.deferGuards(0,-1)
 result.reset(root)
 result.pendingCleanup = joinCleanup(s.takePendingCleanup(), s.route.take())
 s.resetRunStorage()
 return result
 }

 `)
	s = replace(s, "s.pc = catch[2]", "s.deferGuards(s.frames.Len(),catch[2])\ns.pc = catch[2]")
	s = replace(s, "for s.frames.Len() > boundary+1 {", "s.deferGuards(boundary+1,-1)\nfor s.frames.Len() > boundary+1 {")
	s = section(s, "func (s *execState) returnToCaller", "func (s *execState) setCallResult", `func (s *execState) returnToCaller(retVal runtime.Value) bool {
 f,ok:=s.frames.Pop()
 if !ok {return false}
 s.deferGuards(s.frames.Len()+1,-1)
 s.cleanupCurrentCells()
 s.windows.Release(s.registers)
 s.registers=f.CallerRegisters
 s.cellHandles=f.CellHandles
 s.writeBorrowedRegister(f.ReturnDest,retVal)
 s.pc=f.ReturnPC
 return true
 }

 `)
	s = section(s, "// decAliasAndMaybeDiscard", "func (s *execState) valueOf", `func (s *execState) cleanupCurrentCells(){
 for _,h:= range s.cellHandles {s.cells.Delete(h)}
 s.cellHandles=s.cellHandles[:0]
 }

 `)
	s = section(s, "func (s *execState) aliasOwnedValue", "func (s *execState) udfByID", fixture("registers"))
	s = regexp.MustCompile(`(?m)^\s*s\.(owned|aliases|deferred)\..*$|^\s*s\.(owned|aliases) = .*$`).ReplaceAllString(s, "")
	save(path("state"), s)

	s = read(path("call_udf"))
	s = replace(s, `"github.com/MontFerret/ferret/v2/pkg/vm/internal/mem"`, "")
	s = replace(s, "s.cleanupCurrentCells()", "s.deferGuards(s.frames.Len(),-1)\ns.cleanupCurrentCells()")
	s = section(s, "// Rebuild alias counts", "s.pc = udf.Entry", "")
	s = regexp.MustCompile(`(?m)^\s*(var ownedArgs|s\.owned|s\.aliases|OwnedResources:|Aliases:).*$`).ReplaceAllString(s, "")
	save(path("call_udf"), s)

	s = read(path("vm"))
	s = regexp.MustCompile(`(?m)^\s*state\.retireOwnership\(.*$`).ReplaceAllString(s, "")
	s = replace(s, "state.writeProducedRegister(dst, iterator)", `state.writeProducedRegister(dst, iterator)
 if cursor,ok:=iterator.(*data.CursorIterator); ok {state.pushGuard(pc,dst,cursor)}`)
	s = section(s, "val := reg[dst]\n\t\t\tif key, _, ok := mem.ResourceKeyOf(val);", "state.writeBorrowedRegister(dst, runtime.None)", `closer,ok:=state.takeGuard(dst)
 `)
	s = replace(s, "stream, err := observable.Subscribe(ctx, runtime.Subscription{", "stream, err := xaSubscribe(ctx, observable, runtime.Subscription{")
	for _, expr := range []string{"data.NewStreamValue(stream)", "data.NewStreamGroupValue(streams)"} {
		s = replace(s, "state.writeProducedRegister(dst, "+expr+")", "sub := "+expr+"\nstate.pushGuard(pc,dst,sub.(io.Closer))\nstate.writeProducedRegister(dst, sub)")
	}
	s = replace(s, "state.writeProducedRegister(dst, stream.Iterate(timeout))", `reader:=stream.Iterate(timeout)
 state.replaceStreamGuard(src1,dst,reader.(io.Closer))
 state.writeProducedRegister(dst, reader)`)
	s = replace(s, "streams, err := subscribeStreamGroup(ctx,", "streams, err := xaStreamGroup(ctx,")
	save(path("vm"), s)

	s = read(path("stream_group"))
	s = replace(s, "func subscribeStreamGroup(", `func subscribeStreamGroup(ctx context.Context,sources,names,options runtime.Value)([]runtime.Stream,error) {
 return subscribeStreamGroupWith(nil,ctx,sources,names,options)
}
func xaStreamGroup(ctx context.Context,sources,names,options runtime.Value)([]runtime.Stream,error) {
 scope,revoke:=xaTraversal(ctx)
 defer revoke()
 return subscribeStreamGroupWith(scope,ctx,sources,names,options)
}
func subscribeStreamGroupWith(scope context.Context,`)
	s = replace(s, "subscribeStreamGroupDescriptor(setupCtx,", "subscribeStreamGroupDescriptor(scope,setupCtx,")
	s = replace(s, "func subscribeStreamGroupDescriptor(", "func subscribeStreamGroupDescriptor(scope context.Context,")
	s = replace(s, "result.stream, result.err = descriptor.observable.Subscribe(ctx, runtime.Subscription{", `if scope!=nil{
 result.stream,result.err=xaOpenSubscription(scope,ctx,descriptor.observable,runtime.Subscription{EventName:descriptor.eventName,Options:descriptor.options})
 return result
 }
 result.stream, result.err = descriptor.observable.Subscribe(ctx, runtime.Subscription{`)
	save(path("stream_group"), s)
	save(path("loop_cursor"), fixture("cursor"))
	save(path("xa_guards"), fixture("guards"))
	save(path("xa_stream"), fixture("stream"))
	for _, name := range []string{"guards_test", "wait_test"} {
		save(path("xa_"+name), fixture(name))
	}
	save(path("xa_comparison_test"), replace(fixture("comparison_test"), "const xaStock = true", "const xaStock = false"))
}
