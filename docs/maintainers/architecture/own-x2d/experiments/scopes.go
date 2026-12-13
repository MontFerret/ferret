package main

import "strings"

func scopes(id string, stripped bool) {
	overlay("scopes")
	name := "pkg/vm/state.go"
	s := sub(file(name), "execState struct {", "execState struct {\n guards []guard\n cleanup error\n ends map[int]int",
		"s.catchByPC =", "s.ends=traversalEnds(program.Bytecode)\n s.catchByPC =",
		"func (s *execState) returnToCaller(retVal runtime.Value) bool {", "func (s *execState) returnToCaller(retVal runtime.Value) bool {\n if s.frames.Len()>0{s.unwind(s.frames.Len()-1,-1)}")
	// A normal return drops only callee guards, irrespective of caller PC.
	save(name, sub(s, "s.unwind(s.frames.Len()-1,-1)", "s.unwind(s.frames.Len(),-1)"))
	name = "pkg/vm/call_udf.go"
	save(name, sub(file(name), "s.cleanupCurrentCells()", "s.unwind(s.frames.Len(),-1)\ns.cleanupCurrentCells()"))
	name = "pkg/vm/vm.go"
	s = span(file(name), "iterator, err := iterable.Iterate(ctx)", "state.raiseRuntimeAt(pc, err,", `err:=state.iterate(ctx,iterable,pc,dst)
 if err==nil{continue}
 `)
	s = sub(s, "if state.resolveFailure() == errReturn {", "if state.resolveFailure() == errReturn {",
		"return nil, sourcePointContinue, state.failure.err\n\t\t\t}\n\n\t\t\tcontinue", "return nil, sourcePointContinue, state.failure.err\n\t\t\t}\n state.unwind(state.frames.Len(),state.pc)\n continue")
	start := strings.Index(s, "case bytecode.OpClose:")
	s = s[:start] + strings.Replace(s[start:], "val := reg[dst]", `if matched,e:=state.closeGuard(pc,dst);matched{
 state.writeBorrowedRegister(dst,runtime.None)
 if e!=nil{state.raiseRuntimeAt(pc,e,recoverDefault,bytecode.NoopOperand,nil,false)}
 break}
 val := reg[dst]`, 1)
	save(name, s)
	if id == "B4" || id == "B2" {
		name = "pkg/vm/guard.go"
		s = sub(file(name), "scope *lifetime.Boundary", "scope *lifetime.Boundary\n embedded lifetime.Boundary",
			"_, it.scope = lifetime.Open(ctx, false)", `if p:=lifetime.Lookup(ctx);p!=nil{it.embedded.Init(ctx,p,false);it.scope=&it.embedded}`)
		save(name, s)
	}
	if id == "S1" {
		// Allocate the private list header only when the first producer registers.
		name = "pkg/internal/lifetime/boundary.go"
		s = sub(file(name), "tail    *record\n\t\tPolicy", "private *list\n Policy", "d := s.tail", "var d *record;if s.private!=nil{d=s.private.tail}")
		save(name, s+"\ntype list struct{tail *record}\n")
		name = "pkg/internal/lifetime/acquire.go"
		save(name, sub(file(name), "d.local.tail", "d.local.private.tail", "for d := s.tail;", "if s.private==nil{return nil};for d := s.private.tail;", "d.link(&s.tail)", "if s.private==nil{s.private=&list{}};d.link(&s.private.tail)"))
	}
	name = "pkg/runtime/iterator.go"
	s = span(imp(file(name)), "predicate Predicate) error {", "func ForEachIter", `predicate Predicate)(err error){
 ctx,h:=lifetime.Open(ctx,false)
 defer h.Finish(&err)
 iter,err:=input.Iterate(ctx)
 if err!=nil{return err}
 return ForEachIter(ctx,iter,predicate)
 }
 `)
	save(name, s)
	for _, item := range []struct{ path, typ string }{{"value_helpers", "List"}, {"value_helpers", "Map"}, {"int", "Int"}, {"float", "Float"}} {
		name = "pkg/runtime/" + item.path + ".go"
		s = file(name)
		if !strings.Contains(s, "pkg/internal/lifetime") {
			s = imp(s)
		}
		at := strings.Index(s, "func To"+item.typ+"(")
		part := s[at:]
		start := strings.Index(part, "iterator, err :=")
		part = part[:start] + "ctx,h:=lifetime.Open(ctx,false)\ndefer h.Finish(&retErr)\n" + part[start:]
		part = strings.Replace(part, "("+item.typ+", error) {", "(out "+item.typ+",retErr error) {", 1)
		save(name, s[:at]+part)
	}
	name = "pkg/sdk/decode.go"
	s = imp(file(name))
	s = sub(s, "iterator, err := iterable.Iterate(state.ctx)", `parent:=state.ctx
 scoped,h:=lifetime.Open(parent,false)
 state.ctx=scoped
 defer func(){
 state.ctx=parent
 if e:=h.End();e!=nil{retErr=joinDecodeErrors(retErr,newDecodeError(state.path.String(),DecodeErrorKindSource,fmt.Errorf("close iterator: %w",e),false),&state.path)}
 }()
 iterator,err:=iterable.Iterate(scoped)`, "\tdefer func() {\n\t\tretErr = joinDecodeErrors(retErr, closeIteratorAt(iterator, &state.path), &state.path)\n\t}()", "")
	save(name, span(s, "func closeIteratorAt(", "func decodeTypeError(", ""))
	name = "pkg/stdlib/collections/reverse.go"
	s = sub(imp(file(name)), `"errors"`, "", `"io"`, "", "result, err := col.New(ctx)", "ctx,h:=lifetime.Open(ctx,true)\ndefer h.Finish(&err)\nresult,err:=col.New(ctx)")
	s = span(s, "defer func() {", "for i := size;", "")
	save(name, sub(s, "return result, nil", "if err:=h.Complete();err!=nil{return runtime.None,err};return result,nil"))
	for _, codec := range []string{"json", "msgpack"} {
		name = "pkg/encoding/" + codec + "/encoder.go"
		save(name, sub(file(name), "runtime.ForEachIter(ctx, iter.Iterator", "runtime.ForEachIter(iter.Context, iter.Iterator"))
	}
}
