// Build only into a fresh directory from immutable Git objects.
package main

import (
	"fmt"
	"go/format"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const (
	feature  = "8a328d479cdc6884420767fca009d9ba7d6b99c0"
	original = "6d933b9d9e317ec254e50341006ac656678b4f6b"
)

var pins = map[string]string{
	"march":   "5f387ebcfc956840d42a146f7a55f49766e809ff",
	"base":    "7ddea06439c4110e5ae54be0cfb09849d267fc7b",
	"main":    "6c656a22056df37da4103596ba31510b4801c0f6",
	"feature": feature, "plain": feature, "A": feature, "B": feature, "C": feature,
}

func must(err error) {
	if err != nil {
		panic(err)
	}
}
func read(p string) string { b, e := os.ReadFile(p); must(e); return string(b) }
func write(p, s string) {
	b, e := format.Source([]byte(s))
	if e != nil {
		panic(fmt.Errorf("%s: %w", p, e))
	}
	must(os.WriteFile(p, b, 0644))
}
func sub(s, a, b string) string {
	if strings.Count(s, a) != 1 {
		panic("ambiguous edit " + a)
	}
	return strings.Replace(s, a, b, 1)
}
func main() {
	repo, dir, mode := os.Args[1], os.Args[2], os.Args[3]
	lean := mode == "compact"
	if lean {
		mode = "C"
	}
	lazy := mode == "lazy"
	if lazy {
		mode = "B"
	}
	pin, ok := pins[mode]
	if !ok {
		panic(mode)
	}
	must(os.Mkdir(dir, 0755))
	archive := exec.Command("git", "-C", repo, "archive", pin, "--", ".", ":!docs")
	extract := exec.Command("tar", "-xf", "-", "-C", dir)
	out, e := archive.StdoutPipe()
	must(e)
	extract.Stdin = out
	must(archive.Start())
	must(extract.Run())
	must(archive.Wait())
	if len(mode) == 1 || mode == "plain" {
		run := exec.Command("go", "run", "testdata/guards/main.go", dir)
		run.Stdout = os.Stdout
		run.Stderr = os.Stderr
		must(run.Run())
		if mode == "plain" {
			must(os.Remove(dir + "/pkg/vm/xa_wait_test.go"))
			write(dir+"/pkg/vm/xa_stub.go", `package vm
import "context"
func xaTraversal(c context.Context)(context.Context,func()){return c,func(){}}`)
		} else {
			apply(dir, mode)
			if lean {
				compact(dir)
			}
			if lazy {
				write(dir+"/pkg/vm/xa_lazy.go", read("testdata/src/lazy.txt"))
				p := dir + "/pkg/vm/xa_lifetime.go"
				write(p, sub(read(p), "if issued, ok := ctx.(*xIssued); ok {", `if lazy,ok:=ctx.(*xLazy);ok{return fn(lazy,lazy,args...)}
 if issued, ok := ctx.(*xIssued); ok {`))
				p = dir + "/pkg/vm/call_host.go"
				write(p, sub(read(p), "if cacheFn.XUse != 0 {", `if cacheFn.XUse==int(MayAcquire){
 return x.lazyCall(ctx,func(c runtime.CallContext)(runtime.Value,error){return xPlain(c,desc,cacheFn,reg,scratch)})
 }
 if cacheFn.XUse != 0 {`))
			}
		}
	}
	dest := filepath.Join(dir, "ownx1")
	must(os.Mkdir(dest, 0755))
	path := "docs/maintainers/architecture/own-x1/"
	get := func(p string) string {
		b, e := exec.Command("git", "-C", repo, "show", original+":"+path+p).Output()
		must(e)
		return string(b)
	}
	common := get("compare/testdata/common/workloads_test.go")
	plain := get("compare/testdata/current/plain_test.go")
	if mode == "march" {
		plain = get("initial/testdata/historical/plain_test.go")
		write(dest+"/batch_test.go", get("initial/testdata/historical/batch_test.go"))
	}
	write(dest+"/plain_test.go", plain)
	write(dest+"/workloads_test.go", common)
	write(dest+"/scale_test.go", read("testdata/src/scale.txt"))
	if len(mode) == 1 {
		for _, name := range []string{"matrix", "managed", "delivery", "adversary", "author", "regression"} {
			write(dest+"/"+name+"_test.go", read("testdata/src/"+name+".txt"))
		}
	}
}
func apply(dir, mode string) {
	edit := func(path, a, b string) {
		p := dir + "/pkg/" + path + ".go"
		write(p, sub(read(p), a, b))
	}
	edit("vm/state", "execState struct {", "execState struct {\nx xRun")
	edit("vm/state", "s.env = env", "s.env = env\ns.x.limit=env.XLimit")
	edit("vm/state", "result.reset(root)", "result.reset(root)\nresult.x=s.x.detach()")
	edit("vm/state", "closeErr := s.closeGuards(0, -1)", "closeErr := s.closeGuards(0, -1)\ncloseErr=joinCleanup(closeErr,s.x.drain())")
	edit("vm/result", "Result struct {", "Result struct {\nx xRun")
	edit("vm/result", "materialized   bool", "materialized   bool\nconverting bool")
	edit("vm/result", "r.materialized = true", "r.materialized = true\nr.converting = true\ndefer func(){r.converting=false}()")
	edit("vm/result", "r.closed = true", "if r.converting{return runtime.ErrInvalidOperation}\nr.closed = true")
	edit("vm/warmup", "attempted := make([]bool, len(vm.cache.HostFunctions))", "vm.cache.FunctionsRef=nil\nattempted := make([]bool, len(vm.cache.HostFunctions))")
	edit("vm/result", "pending := r.pendingCleanup", "pending := joinCleanup(r.pendingCleanup,r.x.drain())")
	edit("vm/cleanup_route", "ownedRoute struct {", "ownedRoute struct {\nx *xRun")
	edit("vm/cleanup_route", "scope := &r.owned.scope", "r.owned.x=nil\nscope := &r.owned.scope")
	edit("vm/cleanup_route", "if ownership.IsManagedOriginKey(key) {\n\t\treturn nil", "if ownership.IsManagedOriginKey(key) {\nreturn XMode!=\"A\"")
	edit("vm/vm", "instructions := vm.plan.instructions", "if state.route.owned!=nil {state.route.owned.x=&state.x}\ninstructions := vm.plan.instructions")
	edit("vm/env", "environmentConfig struct {", "environmentConfig struct {\nlimit int\nx map[string]any")
	edit("vm/env", "Environment struct {", "Environment struct {\nXLimit int")
	edit("vm/env", "return &Environment{\n\t\tFunctions: funcs,", "funcs.X=cfg.x\nreturn &Environment{\nFunctions: funcs, XLimit:cfg.limit,")
	edit("vm/env", "merged.Functions = funcs", `merged.Functions = funcs
 for _,e:=range envs{
 if e==nil{continue}
  if e.XLimit>0{merged.XLimit=e.XLimit}
  if e.Functions!=nil&&len(e.Functions.X)>0{
   if funcs.X==nil{funcs.X=map[string]any{}}
   for k,v:=range e.Functions.X{funcs.X[k]=v}
  }
 }`)
	edit("encoding/internal/codecutil/iterator", "cursor, err := runtime.OpenScopedCursor(op.ctx, ctx, source)", `var cursor runtime.Cursor
 var err error
 if bridge,ok:=op.ctx.(interface{XCursor(context.Context,runtime.Iterable)(runtime.Cursor,error)});ok{
 cursor,err=bridge.XCursor(ctx,source)
 }else{cursor,err=runtime.OpenScopedCursor(op.ctx,ctx,source)}`)
	edit("runtime/function_registry", "Functions struct {", "Functions struct {\nX map[string]any")
	edit("vm/internal/mem/cache", "CachedHostFunction struct {", "CachedHostFunction struct {\nX any\nXUse int")
	edit("vm/warmup", "return cached, err", "if err==nil {err=xBind(&cached,functions,descriptor.DisplayName,argCount)}\nreturn cached,err")
	qp := dir + "/pkg/vm/query.go"
	q := read(qp)
	at := strings.Index(q, "if queryable, ok := src.(runtime.Queryable)")
	q = q[:at] + `if p,ok:=src.(XQueryProducer);ok {return xaQuery(ctx,p,query)}
 ` + q[at:]
	at = strings.Index(q, "func applyQueryOne(")
	at += strings.Index(q[at:], "if queryable, ok := src.(runtime.Queryable)")
	q = q[:at] + `if p,ok:=src.(XQueryProducer);ok {return runtime.DefaultQueryOne(ctx,query,func(c context.Context,q runtime.Query)(runtime.List,error){return xaQuery(c,p,q)})}
 ` + q[at:]
	write(qp, q)
	dispatch(dir, mode)
	output(dir)
}
func output(dir string) {
	alias := dir + "/pkg/engine/encoding_codec.go"
	write(alias, read(alias)+"\nfunc(c encodingCodecAlias) XBase() encoding.Codec {return c.Codec}\n")
	path := dir + "/pkg/engine/internal/session/output.go"
	s := read(path)
	s = s[:strings.Index(s, "encodingjson")] + `"io"
 ` + s[strings.Index(s, "encodingjson"):]
	s = s[:strings.Index(s, "// Materialize")] + `type xEncoder struct{ encoding.Encoder; step vm.XEncoder }
 func(e xEncoder)Encode(ctx context.Context,w io.Writer,v runtime.Value)error{return vm.XEncode(ctx,e.step,w,v)}

 ` + s[strings.Index(s, "func Materialize"):]
	s = s[:strings.Index(s, "adopter :=")] + `
 enc:=encoding.Encoder(codec)
 target:=codec
 if alias,ok:=codec.(interface{ XBase() encoding.Codec });ok{target=alias.XBase()}
 if step,ok:=target.(vm.XEncoder);ok {enc=xEncoder{enc,step}}else{
 switch codec.(type){
 case encodingjson.Codec,*encodingjson.Codec,encodingmsgpack.Codec,*encodingmsgpack.Codec:
 default:enc=codec.EncodeWith().Encoder()
 }
 }
 ` + s[strings.Index(s, "content, err := encodeContent"):]
	s = sub(s, "vm.Materialize[*encoding.Content](res, func(value runtime.Value)", "vm.XConvert[*encoding.Content](encodingownership.WithExplicitTraversal(ctx),res,func(encodeCtx context.Context,value runtime.Value)")
	write(path, s)
}
func dispatch(dir, mode string) {
	path := dir + "/pkg/vm/call_host.go"
	s := read(path)
	s = sub(s, "import (", "import (\n\"context\"")
	at := strings.Index(s, "start := desc.ArgStart")
	s = s[:at] + `x:=route.owned.x
 if XMode=="C" && cacheFn.X!=nil {
  out,err:=xInvoke(ctx,desc,cacheFn,reg,scratch)
  return x.resolve(ctx,out,err)
 }
 if cacheFn.XUse!=0 {
  return x.operation(ctx,XUse(cacheFn.XUse),func(c context.Context,_ XScope)(runtime.Value,error){
   return xPlain(c.(runtime.CallContext),desc,cacheFn,reg,scratch)
  })
 }
 return xPlain(ctx,desc,cacheFn,reg,scratch)
 }
 func xPlain(ctx runtime.CallContext,desc *callDescriptor,cacheFn *mem.CachedHostFunction,reg []runtime.Value,scratch *mem.Scratch)(runtime.Value,error){
 ` + s[at:]
	bind := `func xBind(f *mem.CachedHostFunction,reg *runtime.Functions,name string,n int)error{
 if f.FnV!=nil {n=-1}
 def,_:=reg.X[xKey(name,n)].(xBinding)
 f.XUse=int(def.use)
 if XMode!="C" {if def.fn!=nil{return runtime.ErrInvalidOperation};return nil}
 if def.fn!=nil {f.X=def.fn}
 switch n {
 `
	invoke := `func xInvoke(ctx context.Context,desc *callDescriptor,f *mem.CachedHostFunction,reg []runtime.Value,scratch *mem.Scratch)(XOutcome,error){
 n:=desc.ArgCount
 if f.FnV!=nil {n=-1}
 start:=desc.ArgStart
 switch n {
 `
	fixed := ""
	for i := -1; i <= 4; i++ {
		id := fmt.Sprint(i)
		param, args, actual, sig := "", "", "", ""
		for j := 0; j < i; j++ {
			a := fmt.Sprintf("a%d", j)
			args += "," + a
			param += "," + a + " runtime.Value"
			sig += ",runtime.Value"
			actual += fmt.Sprintf(",reg[start+%d]", j)
		}
		if i < 0 {
			id = "V"
			param = ",args ...runtime.Value"
			args = ",args..."
			sig = ",...runtime.Value"
			actual = ",stageHostCallArgs(scratch,reg,start,desc.ArgCount)..."
		} else {
			fixed += fmt.Sprintf("case %d:c.functions.A%d().Add(name,func(c runtime.CallContext%s)(runtime.Value,error){return plain(c%s)})\n", i, i, param, args)
		}
		typ := "func(context.Context" + sig + ")(XOutcome,error)"
		bind += fmt.Sprintf(`case %d:
   if f.X==nil {fn:=f.Fn%s; f.X=func(c context.Context%s)(XOutcome,error){v,e:=fn(c.(runtime.CallContext)%s);return XOutcome{Value:v},e}}
   if _,ok:=f.X.(%s);!ok{return runtime.ErrInvalidArgument}
   `, i, id, param, args, typ)
		if i < 0 {
			invoke += "case -1:\n switch desc.ArgCount {\n"
			for j := 0; j <= 4; j++ {
				a := ""
				for k := 0; k < j; k++ {
					a += fmt.Sprintf(",reg[start+%d]", k)
				}
				invoke += fmt.Sprintf("case %d:return f.X.(%s)(ctx%s)\n", j, typ, a)
			}
			invoke += "}\n"
		} else {
			invoke += fmt.Sprintf("case %d:", i)
		}
		invoke += fmt.Sprintf("return f.X.(%s)(ctx%s)\n", typ, actual)
	}
	write(path, s+"\n"+bind+"};return nil}\n"+invoke+"};return XOutcome{},runtime.ErrInvalidArgument}")
	life := sub(read("testdata/src/lifetime.txt"), "MODE", mode)
	write(dir+"/pkg/vm/xa_lifetime.go", sub(life, "// FIXEDREG", fixed))
}

// Sensitivity experiment on C. A plain result retains only its configured
// limit. Allocate the legacy set and detached record separately on first use.
func compact(dir string) {
	path := dir + "/pkg/vm/result.go"
	s := sub(read(path), "x              xRun", "x *xRun\nlimit int")
	s = sub(s, "set            mem.CloserSet", "set *mem.CloserSet")
	s = sub(s, "r.set.Reset()", "r.set=nil\nr.x=nil")
	s = sub(s, "if r.set.Len() == 0", "if r.set==nil || r.set.Len() == 0")
	s = strings.ReplaceAll(s, "r.set.Add(closer)", "if r.set==nil{r.set=new(mem.CloserSet)}\nr.set.Add(closer)")
	s = sub(s, "pending := joinCleanup(r.pendingCleanup, r.x.drain())", `pending:=r.pendingCleanup
 if r.x!=nil{pending=joinCleanup(pending,r.x.drain());r.x=nil}`)
	write(path, s+`
 func(r *Result)xRecord()*xRun{
 if r.x==nil{r.x=&xRun{limit:r.limit,result:true}}
 return r.x
 }`)
	path = dir + "/pkg/vm/state.go"
	write(path, sub(read(path), "result.x = s.x.detach()", `result.limit=s.x.limit
 if s.x.hasWork(){
 rec:=s.x.detach()
 result.x=&rec
 }else{s.x=xRun{}}`))
	path = dir + "/pkg/vm/xa_lifetime.go"
	s = sub(read(path), "r.x.resolve(ctx, out, err)", "r.xRecord().resolve(ctx,out,err)")
	s = sub(s, "&xConversion{ctx, &r.x}", "&xConversion{ctx,r.xRecord()}")
	write(path, s+"\nfunc(x *xRun)hasWork()bool{return x.owner!=(ownership.Owner{})||x.domain!=nil}\n")
}
