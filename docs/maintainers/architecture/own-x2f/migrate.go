package main

// migrate modifies only the fixture copy M. The old suite runs separately
// on X. No legacy release is made idempotent to hide duplicate attempts.
func migrate(x string) {
	sdk := "import (\n \"github.com/MontFerret/ferret/v2/pkg/sdk\""
	add := func(p string, pairs ...string) { edit(x+"/"+p, append([]string{"import (", sdk}, pairs...)...) }
	const setup = `managed,end:=sdk.Standalone(t.Context(),8)
 defer func(){if e:=end();e!=nil{t.Error(e)}}()
 `
	add("pkg/runtime/iterator_close_test.go", "err := runtime.ForEach(context.Background(),", setup+"err := runtime.ForEach(managed,")
	add("pkg/runtime/iterator_close_fixture_test.go", "Iterate(context.Context)", "Iterate(ctx context.Context)",
		"return s.iter, s.err", `if s.err!=nil{return nil,s.err}
 v,_,e:=sdk.AcquireGrant(ctx,sdk.Private,func(context.Context)(runtime.Iterator,func()error,error){return s.iter,s.iter.(*traversalIterator).Close,nil});return v,e`)
	add("pkg/sdk/conversion_iterator_test.go", "return value, nil", `v,_,e:=sdk.AcquireGrant(ctx,sdk.Private,func(context.Context)(runtime.Iterator,func()error,error){return value,value.Close,nil});return v,e`)
	for _, f := range []string{"decode", "conversion_behavior"} {
		edit(x+"/pkg/sdk/"+f+"_test.go", "\n\t\terr := sdk.Decode(t.Context(), source, &", "\n"+setup+"err := sdk.Decode(managed,source,&")
	}
	add("pkg/engine/output_test.go", `Add("MAKE", func(context.Context)`, `Add("MAKE", func(ctx context.Context)`,
		"return root, nil", "return root,sdk.Transfer(ctx,sdk.NewGrant(root.Close))",
		"return closer, nil", "return closer,sdk.Transfer(ctx,sdk.NewGrant(closer.Close))",
		"return runtime.NewArrayWith(nested), nil", "return runtime.NewArrayWith(nested),sdk.Transfer(ctx,sdk.NewGrant(nested.Close))")
	edit(x+"/pkg/vm/vm_test.go", `WithFunction("MAKE", func(context.Context, ...runtime.Value)`, `WithFunction("MAKE", func(ctx context.Context,_ ...runtime.Value)`,
		"return value, nil", "return value,lifetime.Transfer(ctx,lifetime.NewGrant(value.Close))")
	add("pkg/vm/tail_call_test.go", `WithFunction("OPEN", func(context.Context, ...runtime.Value)`, `WithFunction("OPEN", func(ctx context.Context,_ ...runtime.Value)`,
		"resources = append(resources, value)\n\n\t\t\t\t\treturn value, nil", "resources=append(resources,value);return value,sdk.Transfer(ctx,sdk.NewGrant(value.Close))")
	add("test/integration/vm/vm_body_completion_iterable_test.go", "Iterate(context.Context)", "Iterate(ctx context.Context)", "return i.iterator, nil", `v,_,e:=sdk.AcquireGrant(ctx,sdk.Private,func(context.Context)(runtime.Iterator,func()error,error){return i.iterator,i.iterator.Close,nil});return v,e`)
	add("test/integration/vm/collection_iterable_test.go", "l.created = &ownedCollectionList", `v,_,e:=sdk.AcquireGrant(ctx,sdk.Destination,func(context.Context)(runtime.List,func()error,error){
 l.created = &ownedCollectionList`, "return l.created, nil", "return l.created,l.created.Close,nil});return v,e")
	const std = "pkg/stdlib/collections/"
	add(std+"scan_fixture_test.go", "ctx != s.expected", "(ctx.Err()!=s.expected.Err()||ctx.Done()!=s.expected.Done())",
		"return &scanIterator{source: s}, nil", `v,_,e:=sdk.AcquireGrant(ctx,sdk.Private,func(context.Context)(runtime.Iterator,func()error,error){i:=&scanIterator{source:s};return i,i.Close,nil});return v,e`)
	add(std+"reverse_host_test.go", "ctx != l.expected", "ctx.Err()!=l.expected.Err()||ctx.Done()!=l.expected.Done()",
		"l.created = &configuredList", `v,_,e:=sdk.AcquireGrant(ctx,sdk.Destination,func(context.Context)(runtime.List,func()error,error){l.created=&configuredList`,
		"return l.created, nil", "return l.created,l.created.Close,nil});return v,e")
	add(std+"compatibility_test.go", "_, err := call(t.Context(), input)", setup+"_,err:=call(managed,input)")
	for _, name := range []string{"scan_contract", "reverse_contract"} {
		add(std+name+"_test.go", "t.Context()", "owner(t)")
	}
	p := x + "/" + std + "scan_contract_test.go"
	write(p, read(p)+`
 func owner(t *testing.T)context.Context{
  c,end:=sdk.Standalone(t.Context(),16)
  t.Cleanup(func(){if e:=end();e!=nil{t.Error(e)}})
  return c
 }`)
	// The reverse contract file uses the helper in the same package.
	edit(x+"/"+std+"reverse_contract_test.go", `"github.com/MontFerret/ferret/v2/pkg/sdk"`, "")
	add("pkg/encoding/json/iterator_io_fixture_test.go", "Iterate(context.Context)", "Iterate(ctx context.Context)",
		"return v.iter, nil", `it,_,e:=sdk.AcquireGrant(ctx,sdk.Private,func(context.Context)(runtime.Iterator,func()error,error){return v.iter,v.iter.Close,nil});return it,e`)
	add("pkg/encoding/json/iterator_io_test.go", "writeErr, closeErr :=", setup+"writeErr, closeErr :=", "Encode(t.Context(),", "Encode(managed,", "WithCancel(t.Context())", "WithCancel(managed)")
	edit(x+"/pkg/encoding/json/iterator_io_fixture_test.go",
		"closes int", "closes,starts int",
		"return v.iter, v.iter.Close, nil", "v.iter.starts++;return v.iter, v.iter.Close, nil")
	edit(x+"/pkg/encoding/json/iterator_io_test.go",
		"iter.closes != 1 || iter.idx > 256", "iter.starts != 0 || iter.closes != 0 || iter.idx != 0")
	p = x + "/pkg/encoding/json/iterator_io_test.go"
	write(p, read(p)+`
 func TestJSONCancellationAfterOpen(t *testing.T){
  managed,end:=sdk.Standalone(t.Context(),1)
  defer func(){if e:=end();e!=nil{t.Error(e)}}()
  ctx,cancel:=context.WithCancel(managed)
  defer cancel()
  items:=make([]runtime.Value,1000)
  for i:=range items{items[i]=runtime.Int(1)}
  iter:=&closingIterator{iterOnlyIter:iterOnlyIter{items:items}}
  enc:=json.Default.EncodeWith().PreHook(func(_ context.Context,v runtime.Value)error{
   if _,ok:=v.(runtime.Int);ok{cancel()}
   return nil
  }).Encoder()
  err:=enc.Encode(ctx,io.Discard,&closingIterable{iter:iter})
  if !errors.Is(err,context.Canceled)||iter.starts!=1||iter.closes!=1||iter.idx<1||iter.idx>256{
   t.Fatalf("after open read=%d starts=%d closes=%d err=%v",iter.idx,iter.starts,iter.closes,err)
  }
 }`)

}
