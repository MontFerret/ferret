package main

// Integration edits are deliberately anchored to Astra's generated B4.
// Keep the ordinary dispatch loop free of ownership work.
func integrate(x string) {
	p := x + "/pkg/"
	edit(p+"runtime/iterator.go",
		"ctx, h := lifetime.Open(ctx, false)", `var h *lifetime.Boundary
 if lifetime.Automatic {
  switch input.(type) {
  case *Array,*Range,*Object:
  default:ctx,h=lifetime.Open(ctx,false)
  }
 }`)
	edit(p+"stdlib/collections/reverse.go",
		"ctx, h := lifetime.Open(ctx, true)", `var h *lifetime.Boundary
 if _,native:=col.(*runtime.Array);lifetime.Automatic&&!native{ctx,h=lifetime.Open(ctx,true)}`)
	edit(p+"vm/guard.go",
		"pc <= g.end", "pc < g.end",
		"it.embedded.Init(ctx, p, false)", `if n:=len(s.guards);n>0{p=s.guards[n-1].it.scope}
        it.embedded.Init(ctx,p,false)`,
		"func (it *traversal) Next(context.Context) error { return it.Iterator.Next(it.scope) }", "func (it *traversal) Next(ctx context.Context) error { return it.Iterator.Next(ctx) }",
		"it := new(traversal)", `switch src.(type){
 case *runtime.Array,*runtime.Object,*runtime.Range:
  iter,e:=src.Iterate(ctx)
  if e==nil{s.writeProducedRegister(dst,data.NewIterator(iter))}
  return e
 }
 it := new(traversal)
 if lifetime.Automatic{`,
		"s.guards = append", `ctx=it.scope
 }
 s.guards = append`,
		"iter, err := src.Iterate(it.scope)", "iter, err := src.Iterate(ctx)",
		"return lifetime.Join(err, s.popGuard())", "s.cleanup=lifetime.Join(s.cleanup,s.popGuard());return err")
	edit(p+"vm/vm.go",
		"policy := run.Handoff()", `policy,privateErr:=run.Detach()
 if fault=lifetime.Join(fault,privateErr);fault!=nil{vm.state.endRun();return nil,lifetime.Join(fault,policy.Close())}`,
		"r.fault = fault", "",
		"if state.resolveFailure() == errReturn {", "cause:=state.failure.err; if state.resolveFailure() == errReturn {",
		"state.unwind(state.frames.Len(), state.pc)", "state.unwind(state.frames.Len(), state.pc); if state.cleanup!=nil{return nil,sourcePointContinue,cause}",
		`if e != nil {
					state.raiseRuntimeAt(pc, e, recoverDefault, bytecode.NoopOperand, nil, false)
				}
				break
			}
			val := reg[dst]`, `if e!=nil{return nil,sourcePointContinue,e}
    break
   }
   val:=reg[dst]`)
	edit(p+"xqualification/owners_test.go", "out := root.Handoff()", "out,finishErr:=root.Detach();if finishErr!=nil{t.Error(finishErr)}")
	edit(p+"xqualification/traversal_test.go", "_, _, e := sdk.AcquireGrant(ctx, sdk.Private, s.w.open)", "_,e:=sdk.AcquirePrivate(s.scope,ctx,s.w.open)")
}

// Keep the borrowers untouched. Only the producer knows whether an open
// belongs to its saved operation or creates an independent publication.
func adapt(d string) {
	edit(d+"/fixture/providers.go", "c.open()", "c.open(ctx)", "func (c *cursor) open()", "func (c *cursor) open(ctx context.Context)", "sdk.Acquire(c.ctx,", "sdk.AcquirePrivate(c.ctx,ctx,")
	edit(d+"/fixture/natives.go", "sdk.AcquireGrant(ctx,", "sdk.AcquireGrant(ctx,sdk.Published,", `Add("UNLEASE", func(_`, `Add("UNLEASE", func(ctx`, "lease.Grant.Release()", "lease.Grant.Release(ctx)")
	edit(d+"/own_x2e_alias_test.go", "sdk.Standalone(context.Background())", "sdk.Standalone(context.Background(), 4)")
	edit(d+"/own_x2d_review_test.go",
		"/pkg/own\"", "/pkg/internal/lifetime\"",
		"root, exec := own.Begin(context.Background())", "root:=lifetime.Begin(context.Background(),lifetime.Policy{Limit:4})",
		"ctx, exec := own.Begin(context.Background(), own.WithLimit(1))", "ctx:=lifetime.Begin(context.Background(),lifetime.Policy{Limit:1});exec:=ctx",
		"ctx, exec := own.Begin(context.Background())", "ctx:=lifetime.Begin(context.Background(),lifetime.Policy{Limit:4});exec:=ctx",
		"defer exec.Abort()\n\t\t\tbase", "defer root.End()\n base",
		"defer exec.Abort()\n\t\t\tc, cancel", "defer root.End()\n c,cancel",
		"defer exec.Abort()", "defer exec.End()",
		"sdk.OpenScope(", "scope(",
		"sdk.Acquire(child,", "private(child,", "sdk.Acquire(parent,", "private(parent,", "sdk.Acquire(ctx, l.w", "private(ctx, l.w",
		"err = exec.Abort()", "err=root.End()",
		"var result *own.Result\n\t\t\t\tresult, err = exec.Handoff()\n\t\t\t\tif result != nil {", "result,early:=root.Detach();err=early;{",
		`if err != nil || !w.Before`, `if err != nil || w.Closes()!=3 || w.Active()!=0 || !w.Before`,
		"stillManaged := own.Managed(saved)", `_,attempt:=sdk.Acquire(saved,w.Open("expired"));stillManaged:=!errors.Is(attempt,sdk.ErrExpiredAuthority)`,
		"sdk.AcquireGrant(ctx,", "sdk.AcquireGrant(ctx,sdk.Published,",
		"grant.Release()", "grant.Release(ctx)",
		"var saved sdk.Grant", "var saved sdk.Grant;var issuer context.Context",
		"saved = g", "saved=g;issuer=ctx",
		"early := saved.Release()", "early:=saved.Release(issuer);if early==nil{t.Fatal(\"issuer retained custody\")}",
		"sdk.AcquireCloser(c,", "sdk.Acquire(c,",
		"(*reviewJSON, error)", "(*reviewJSON,func()error,error)",
		`h, _, err := w.Open("managed")(c)`, `h, release, err := w.Open("managed")(c)`,
		"return &reviewJSON{&fixture.Conn{H: h}}, err", "return &reviewJSON{&fixture.Conn{H:h}},release,err",
		`defer output.Close()`, `want:=1;if path=="borrowed"{want=0}
 defer func(){if e:=output.Close();e!=nil||w.App.Attempts()!=0||int(w.Released("managed"))!=want{t.Errorf("post-close %v: %v",e,w.Events())}}()
 if int(w.Opens())!=want{t.Fatal(w.Events())}`,
		"_, end, err := r.ConversionContext(context.Background())", "_,err=vm.MaterializeContext(context.Background(),r,func(context.Context,runtime.Value)(int,error){return 0,nil})",
		"defer end()", "",
		"inner, s := scope(c)", "inner,s:=lifetime.Open(c,true)",
		"sdk.AcquireGrant(inner,", "sdk.AcquireGrant(inner,sdk.Destination,",
		"g.Publish()", "g.Publish(inner)", "s.Commit()", "s.Complete()",
		"if err == nil || w.Active() != 0", "if !errors.Is(err,context.Canceled) || w.Active()!=0")
}
