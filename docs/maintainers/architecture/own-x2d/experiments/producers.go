package main

// Preserve the original verdicts of the spec harness's deliberate wrong
// answers. A resource emitted by the fixture is a publication at production.
func producers(scoped bool) {
	name := "test/spec/exec/controls_test.go"
	s := sub(sub(file(name), "import (", `import (
"github.com/MontFerret/ferret/v2/pkg/sdk"`), `vm.WithFunction("RESOURCE", func(context.Context, ...runtime.Value)`, `vm.WithFunction("RESOURCE", func(ctx context.Context, _ ...runtime.Value)`,
		"return returnedResource, nil", "return returnedResource,sdk.Transfer(ctx,sdk.NewGrant(returnedResource.Close))",
		`return &panickingResource{&controlResource{Value: runtime.String("resource"), closeErr: closeErr}}, nil`,
		`v:=&panickingResource{&controlResource{Value: runtime.String("resource"), closeErr: closeErr}}
 return v,sdk.Transfer(ctx,sdk.NewGrant(v.Close))`)
	save(name, s)
	name = "test/spec/exec/matrix_controls_test.go"
	save(name, sub(file(name), "return resource, nil", "return resource,sdk.Transfer(ctx,sdk.NewGrant(resource.Close))"))
	if !scoped {
		return
	}
	name = "test/integration/vm/stdlib_cancellation_value_test.go"
	// This fixture compares opaque identity twice. Compare the shared cancel
	// channel and error at both reads, and require one scoped identity for Next.
	s = sub(sub(file(name), "import (", `import (
"github.com/MontFerret/ferret/v2/pkg/sdk"`), "expected context.Context", "expected context.Context\n operation context.Context",
		"if ctx != s.expected {", "if ctx.Done()!=s.expected.Done() || ctx.Err()!=s.expected.Err() {",
		"return &stdlibCancellationIterator{source: s}, nil", `s.operation=ctx
 v,_,e:=sdk.AcquireGrant(ctx,sdk.Private,func(context.Context)(*stdlibCancellationIterator,func()error,error){
 it:=&stdlibCancellationIterator{source:s};return it,it.Close,nil
 })
 return v,e`,
		"s := i.source", "s := i.source\n if ctx!=s.operation{return runtime.None,runtime.None,errors.New(\"operation changed\")}")
	save(name, s)
}
