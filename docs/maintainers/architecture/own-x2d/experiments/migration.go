package main

// These changes replace removed adoption calls, without pruning test cases.
func migrate() {
	name := "test/spec/exec.go"
	s := span(file(name), "return vm.Materialize[[]byte]", "func materializeJSONResult", `return vm.MaterializeContext(ctx,out,func(c context.Context,v runtime.Value)([]byte,error){
 return ferretencoding.EncodeBytes(c,encodingjson.Default,v)
 })
 }
 `)
	save(name, s)
	name = "pkg/vm/vm_test.go"
	s = imp(file(name))
	s = sub(s, "result.AdoptValue(value)", "if e:=TransferToResult(t.Context(),result,lifetime.NewGrant(value.Close));e!=nil{t.Fatal(e)}",
		"result.AdoptValue(item)", "if item!=value{t.Fatal(item)};if e:=lifetime.Transfer(ctx,lifetime.NewGrant(value.Close));e!=nil{t.Fatal(e)}")
	s = span(s, "_, err := Materialize[string](result, func(root runtime.Value)", "arr, ok := root.(*runtime.Array)", `_,err:=MaterializeContext(t.Context(),result,func(ctx context.Context,root runtime.Value)(string,error){
 `)
	save(name, sub(s, "return Materialized[string]{}, materializeErr", "return \"\",materializeErr"))
	name = "pkg/vm/vm_lifecycle_test.go"
	s = sub(imp(file(name)), `"io"`, "", "result.AdoptValue(container)", "if err:=TransferToResult(t.Context(),result,lifetime.NewGrant(container.Close));err!=nil{t.Fatal(err)}")
	s = span(s, "_, err := Materialize[string](result, func(root runtime.Value)", "if err != nil {", `_,err:=MaterializeContext(t.Context(),result,func(ctx context.Context,root runtime.Value)(string,error){
 return "materialized",lifetime.Transfer(ctx,lifetime.NewGrant(nested.Close))
 })
 `)
	s = span(s, "_, err := Materialize[bool]", "if !errors.Is(err, materializeErr)", `offer:=lifetime.NewGrant(adopted.Close)
 _,err:=MaterializeContext(t.Context(),result,func(ctx context.Context,root runtime.Value)(bool,error){
 canceled,cancel:=context.WithCancel(ctx);cancel()
 if !errors.Is(lifetime.Transfer(canceled,offer),context.Canceled){t.Fatal("accepted canceled transfer")}
 return false,materializeErr
 })
 `)
	s = span(s, "// When materializer fails", "if err := result.Close()", "// Refusal leaves custody with the original producer.\n")
	s = sub(s, "func TestLifecycle_MaterializeAdoptsMultipleClosers", "func TestLifecycle_MaterializeAdoptsMultipleClosers",
		"if got := adopted.closed; got != 0 {", "defer func(){if e:=offer.Release(t.Context());e!=nil||adopted.closed!=1{t.Fatal(e)}}()\n if got := adopted.closed; got != 0 {")
	s = span(s, "_, err := Materialize[string](result, func(root runtime.Value)", "if err != nil {", `_,err:=MaterializeContext(t.Context(),result,func(ctx context.Context,root runtime.Value)(string,error){
 for _,close:=range []func()error{closer1.Close,closer2.Close,closer3.Close}{
 if e:=lifetime.Transfer(ctx,lifetime.NewGrant(close));e!=nil{return "",e}
 }
 return "multi",nil
 })
 `)
	save(name, s)
	name = "pkg/vm/tail_call_lifecycle_fixture_test.go"
	s = span(imp(file(name)), "if result.Root() != f.resources", "func (f *tailCallLifecycleFixture) assertResourceCloses", `if result.Root()!=f.resources[len(f.resources)-2]||result.policy.Count()!=len(f.resources)-start{f.t.Fatal("missing published duties")}
 f.assertResourceCloses(start,0)
 }
 `)
	save(name, sub(s, "open(context.Context, ...runtime.Value)", "open(ctx context.Context,_ ...runtime.Value)", "return resource, nil", "return resource,lifetime.Transfer(ctx,lifetime.NewGrant(resource.Close))"))
	for _, v := range []struct{ path, from, r, g string }{
		{"pkg/engine/internal/session/execution_test.go", "result.AdoptCloser(filesystem)", "result", "filesystem"},
		{"test/spec/exec/matrix_controls_test.go", "result.AdoptValue(resource)", "result", "resource"},
		{"test/integration/vm/vm_collect_scope_test.go", "out.AdoptValue(res)", "out", "res"},
	} {
		s = sub(file(v.path), "import (", `import (
 "github.com/MontFerret/ferret/v2/pkg/sdk"`, v.from, "if e:=vm.TransferToResult(t.Context(),"+v.r+",sdk.NewGrant("+v.g+".Close));e!=nil{t.Fatal(e)}")
		save(v.path, s)
	}
	name = "pkg/engine/internal/session/output_discovery_test.go"
	s = sub(file(name), "pkg/internal/encodingownership", "pkg/sdk",
		"// Add descendants after execution so only materialization can adopt them.", `for _,v:=range []*abandonmentResource{first,failed}{
 if e:=vm.TransferToResult(t.Context(),result,sdk.NewGrant(v.Close));e!=nil{t.Fatal(e)}
 }`,
		"array := runtime.NewArrayWith(first)", `ctx,dispose:=sdk.Standalone(t.Context(),2)
 if e:=sdk.Transfer(ctx,sdk.NewGrant(first.Close));e!=nil{t.Fatal(e)}
 array := runtime.NewArrayWith(first)`,
		"if err := array.Append", "if e:=sdk.Transfer(ctx,sdk.NewGrant(added.Close));e!=nil{t.Fatal(e)};if err := array.Append")
	s = span(s, "var result vm.Result", "if err := codec.Encode", `failure:=errors.New("key write failed")
 `)
	save(name, sub(s, "if err := result.Close(); err != nil {", "if err := result.Close(); err != nil {", "for range 2 {\n\t\t\t\tif err := result.Close();", "for range 2 {\n if err:=dispose();"))
	name = "pkg/engine/internal/session/output_bench_test.go"
	s = span(sub(file(name), "pkg/vm\"", "pkg/sdk\""), "var result vm.Result", "if err := codec.Encode", `opCtx:=ctx
 var dispose func()error
 if control=="result"{
 opCtx,dispose=sdk.Standalone(ctx,1024)
 for range items{if e:=sdk.Transfer(opCtx,sdk.NewGrant(func()error{return nil}));e!=nil{b.Fatal(e)}}
 }
 `)
	save(name, sub(s, "if err := result.Close(); err != nil {\n\t\t\t\t\t\t\t\t\tb.Fatal(err)\n\t\t\t\t\t\t\t\t}", "if dispose!=nil{if e:=dispose();e!=nil{b.Fatal(e)}}"))
}
