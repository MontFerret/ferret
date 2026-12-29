package main

import (
	"path/filepath"
	"strings"
)

// The first copy of the packet alias test always keeps the original wrappers.
// This second copy changes only the two cooperation points.
func adapted(raw string) {
	s := replace(raw, "return it, nil", "return sdk.Lend(it),nil")
	s = span(s, "it = fresh", "n := 0", `
 it=fresh
 return sdk.Forward(c,sdk.Private,fresh,func(_ context.Context,o sdk.Offer)(runtime.Iterator,error){
 if where=="borrow-before-return"{
  if err:=borrow(c);err!=nil{return nil,err}
 }
 if where=="opaque-forward"{return struct{x2eOpaque;sdk.Offer}{x2eOpaque{fresh},o},nil}
 return struct{runtime.Iterator;sdk.Offer}{fresh,o},nil
 })
 })
 `)
	save("pkg/x2e/qual/alias_test.go", s)
}

func reviews(f string) {
	save("pkg/x2e/harness/harness.go", read(filepath.Join(f, "harness/harness.go")))
	s := strings.ReplaceAll(read("testdata/reference/own_x2d_review_test.go"), old, local)
	s = span(s, "//go:build", "package qual", "")
	s = replace(s, "/pkg/own", "/pkg/internal/lifetime")
	s = span(s, "root, exec := own.Begin", "w := fixture.NewWorld()", `
 root:=lifetime.Begin(context.Background(),lifetime.Policy{Limit:3})
 defer root.End()
 base,outer:=declareChild(t,root)
 parent,_:=declareChild(t,base)
 child,_:=declareChild(t,parent)
 `)
	s = replace(s, "sdk.Acquire(child, w.Open", "private(child, w.Open", "sdk.Acquire(parent, w.Open", "private(parent, w.Open", "sdk.Acquire(child, func", "private(child, func")
	s = span(s, "err = exec.Abort()", "if err != nil || !w.Before", `
 err=root.End()
 case "handoff":
 p:=root.Handoff()
 if w.Active()!=0{t.Fatal("late handoff",w.Events())}
 err=p.Close()
 case "enclosing-end":
 h,e:=lifetime.Receive(root,outer,sdk.Private)
 if e!=nil{t.Fatal(e)}
 err=h.End()
 }
 t.Log(w.Events())
 if w.Peak()!=3 || w.Starts()!=3 || w.Opens()!=3 || w.Closes()!=3 || w.Active()!=0 || len(w.Doubles())!=0{t.Fatal(w.Events())}
 `)
	s = span(s, "if _, err := sdk.Acquire(ctx, l.w.Open", "func TestReviewRecovered", `
 return sdk.Declare(ctx,sdk.Destination,func(op context.Context,o sdk.Offer)(runtime.List,error){
 if _,_,err:=sdk.AcquireGrant(op,sdk.Destination,l.w.Open("backing"));err!=nil{return nil,err}
 l.w.Retain(op)
 panic(fixture.ErrBoom)
 })
 }
 `)
	s = replace(s, "ctx, exec := own.Begin(context.Background(), own.WithLimit(1))", "ctx,dispose:=sdk.Standalone(context.Background(),1)",
		"ctx, exec := own.Begin(context.Background())", "ctx,dispose:=sdk.Standalone(context.Background(),2)",
		"stillManaged := own.Managed(saved)", "_,expired:=sdk.Acquire(saved,w.Open(\"stale\"));stillManaged:=!errors.Is(expired,sdk.ErrExpiredAuthority)",
		"grant, err := sdk.AcquireGrant(ctx, w.Open", "grant, err := sdk.AcquireGrant(ctx,sdk.Published,w.Open",
		"grant.Release()", "grant.Release(ctx)",
		"if useErr != nil || early != 0 {", "if useErr != nil || early != 0 || !errors.Is(releaseErr,sdk.ErrResourceBusy) {",
		"var saved sdk.Grant", "var saved sdk.Grant;var producer context.Context",
		"h, g, err := sdk.AcquireGrant(ctx, w.Open", "producer=ctx;h,g,err:=sdk.AcquireGrant(ctx,sdk.Published,w.Open",
		"nil, w.Register", "nil,func(f runtime.FunctionDefs){f.A2().Add(\"HOOK\",func(ctx context.Context,_ runtime.Value,v runtime.Value)(runtime.Value,error){return call(ctx,v)})}",
		"w.SetHook(\"save\", func", "call:=func",
		"return &fixture.Conn{H: h}, err\n\t})", "return &fixture.Conn{H:h},err\n }",
		"early := saved.Release()", `early:=saved.Release(producer)
 if !errors.Is(early,sdk.ErrExpiredAuthority){t.Fatal(early)}
 _,e:=vm.MaterializeContext(context.Background(),res,func(c context.Context,v runtime.Value)(int,error){
 if !errors.Is(saved.Release(c),sdk.ErrInvalidGrant){t.Fatal("copied grant reached conversion")}
 return 0,nil})
 if e!=nil{t.Fatal(e)}
 `,
		"return sdk.AcquireCloser(c, func(c context.Context) (*reviewJSON, error) {", "return sdk.Acquire(c,func(c context.Context)(*reviewJSON,func()error,error){",
		"h, _, err := w.Open(\"managed\")(c)", "h,release,err:=w.Open(\"managed\")(c)",
		"return &reviewJSON{&fixture.Conn{H: h}}, err", "return &reviewJSON{&fixture.Conn{H:h}},release,err",
		"if err != nil || w.App.Attempts() != 0", `if err!=nil||w.App.Attempts()!=0||w.Released("managed")!=w.Opens()||path=="acquired"&&w.Opens()!=1{t.Fatal("collect deadline",err,w.Events())}
 if e:=output.Close();e!=nil{t.Fatal(e)}
 if path=="acquired" && w.Opens()!=1{t.Fatal("missing acquisition")}
 if err!=nil || w.App.Attempts()!=0`)
	s = strings.ReplaceAll(s, "defer exec.Abort()", "defer dispose()")
	s = s[:strings.Index(s, "_, end, err := r.ConversionContext")] + `
 _,err=vm.MaterializeContext(context.Background(),r,func(context.Context,runtime.Value)(int,error){t.Fatal("second conversion ran");return 0,nil})
 if !errors.Is(err,runtime.ErrInvalidOperation){t.Fatal(err)}
 }
 `
	save("pkg/x2e/qual/review_test.go", s)
}
