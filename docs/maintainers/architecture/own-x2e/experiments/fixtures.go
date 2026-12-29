package main

import (
	"path/filepath"
	"strings"
)

const old = "github.com/MontFerret/ferret/v2/docs/maintainers/architecture/own-x2d/experiments/"
const local = "github.com/MontFerret/ferret/v2/pkg/x2e/"

func fixtures(f string) {
	world := read(filepath.Join(f, "fixture/world.go"))
	world = replace(world, "//go:build ownx2d_managed", "",
		"opens    atomic.Int64", "peak atomic.Int64\n opens atomic.Int64",
		"w.opens.Add(1)", `w.opens.Add(1)
 for live:=int64(w.Active());;{peak:=w.peak.Load(); if live<=peak || w.peak.CompareAndSwap(peak,live){break}}`)
	save("pkg/x2e/fixture/world.go", world+"\nfunc(w *World)Peak()int{return int(w.peak.Load())}\n")
	s := read(filepath.Join(f, "fixture/providers.go"))
	s = span(s, "//go:build", "// Table is", `package fixture
 import("context";"fmt";"io";"github.com/MontFerret/ferret/v2/pkg/runtime";"github.com/MontFerret/ferret/v2/pkg/sdk")
 type(
 `)
	s = span(s, "// Lent is", "func (t *Table) String", ")\n")
	s = s[:strings.Index(s, "return c.h.Release()")] + "return c.h.Release()}\n"
	s = span(s, "// Iterate opens", "func (c *cursor) Next", `
 func(t *Table)Iterate(ctx context.Context)(runtime.Iterator,error){
 return sdk.Declare(ctx,sdk.Private,func(op context.Context,o sdk.Offer)(runtime.Iterator,error){
 c:=&cursor{t:t,ctx:op,Offer:o}
 if !t.Lazy{if e:=c.open(op);e!=nil{return nil,e}}
 if t.OnIterate!=nil{t.OnIterate(op)}
 if t.Closer{return &closerCursor{c},nil}
 return c,nil
 })
 }
 func(c *cursor)open(ctx context.Context)error{
 h,_,e:=sdk.AcquireGrant(ctx,sdk.Private,c.t.W.Open(c.t.name()))
 if e!=nil{return e}
 c.h,c.opened=h,true
 if c.t.FailRelease{h.ReleaseErr=ErrCleanup}
 return nil
 }
 `)
	save("pkg/x2e/fixture/table.go", replace(s, "Table struct {", "Table struct { Reads int;", "c.pos++", "c.pos++;c.t.Reads++", "cursor struct {", "cursor struct {\n sdk.Offer", "c.open()", "c.open(sdk.ReadContext(c.ctx,ctx))"))
	raw := replace(read("testdata/reference/own_x2e_alias_test.go"), "//go:build ownx2d_managed", "", "sdk.Standalone(context.Background())", "sdk.Standalone(context.Background(),4)", old, local)
	save("pkg/x2e/unchanged/alias_test.go", raw)
	adapted(raw)
	reviews(f)
}
