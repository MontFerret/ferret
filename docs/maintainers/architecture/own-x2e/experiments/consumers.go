package main

// Only compiler-generated traversal regions are covered. Reuse A-B4's
// structural unwind, but push a guard only after accepting a declared return.
func consumers() {
	for _, file := range []string{"state.go", "call_udf.go", "vm.go"} {
		name := "pkg/vm/" + file
		save(name, from("B4", name))
	}
	n := "pkg/vm/guard.go"
	s := span(from("B4", n), "it                *traversal", "// Only structured", "right *lifetime.Settlement\n}\n)\n\n")
	s = span(s, "it := new(traversal)", "return nil\n}", `
 iter,err:=src.Iterate(ctx)
 if err!=nil{return err}
 h,err:=lifetime.Receive(ctx,iter,lifetime.Private)
 if err!=nil{return err}
 if h!=nil{s.guards=append(s.guards,guard{s.frames.Len(),pc,end,dst,h})}
 s.writeProducedRegister(dst,data.NewIterator(iter))
 `)
	save(n, replace(s, "it := s.guards[i].it", "right:=s.guards[i].right", "return it.end()", "return right.End()"))
	n = "pkg/runtime/iterator.go"
	save(n, span(from("B4", n), "ctx, h := lifetime.Open", "return ForEachIter", `
 iter,err:=input.Iterate(ctx)
 if err!=nil{return err}
 h,err:=lifetime.Receive(ctx,iter,lifetime.Private)
 if err!=nil{return err}
 if h!=nil{defer h.Finish(&err)}
 `))
	n = "pkg/stdlib/collections/reverse.go"
	save(n, span(from("B4", n), "ctx, h := lifetime.Open", "for i := size;", `
 result,err:=col.New(ctx)
 if err!=nil{return runtime.None,err}
 h,err:=lifetime.Receive(ctx,result,lifetime.Destination)
 if err!=nil{return runtime.None,err}
 if h!=nil{defer h.Finish(&err)}
 `))
	n = "pkg/sdk/acquisition.go"
	save(n, span(from("B1s", n), "ctx, h := lifetime.Open", "// Standalone", "return lifetime.Scope(ctx,fn)\n}\n\n"))
}
