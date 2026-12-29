package main

import (
	"path/filepath"
	"strings"
)

// Reuse selected Astra assertions verbatim. Keep the new traversal matrix
// independent of producers that require a preinstalled consumer boundary.
func inherit() {
	const dir = "pkg/xqualification/"
	for _, name := range []string{"owners_test.go", "embedding_test.go", "indirect_test.go", "tail_test.go"} {
		save(dir+name, from("B4", dir+name))
	}
	s := from("B4", dir+"vm_test.go")
	s = s[:strings.Index(s, "func TestVMGuardClock")]
	s = replace(s, "\"github.com/MontFerret/ferret/v2/pkg/engine\"", "")
	v := from("B4", dir+"traversal_test.go")
	save(dir+"vm_test.go", s+v[strings.Index(v, "type view struct"):strings.Index(v, "func scan(")])
	n := dir + "retained_test.go"
	s = replace(from("B4", n), "s.ctx = ctx", `
 return sdk.Declare(ctx,sdk.Private,func(ctx context.Context,o sdk.Offer)(r.Iterator,error){s.ctx=ctx`,
		"return it, err", "return struct{r.Iterator;sdk.Offer}{it,o},err})",
		"_, _, err := sdk.AcquireGrant(ctx, sdk.Private, func(ctx context.Context) (int", `
 return sdk.Declare(ctx,sdk.Private,func(ctx context.Context,o sdk.Offer)(r.Iterator,error){
 _, _, err := sdk.AcquireGrant(ctx, sdk.Private, func(ctx context.Context) (int`,
		"return s, err", "return struct{r.Iterator;sdk.Offer}{s,o},err})")
	save(n, s)
}

func tools(a string) {
	api := strings.ReplaceAll(read(filepath.Join(a, "cmd/api/main.go")), "\"B4\"", "\"X2e\"")
	api = replace(api, "\"catalog_test.go\"}", "\"catalog_test.go\",\"author_test.go\"}",
		"if name == \"catalog_test.go\"", "if name!=\"ordinary_test.go\"",
		"path = \"testdata/partner/\" + name", `path=filepath.Join(os.Args[2],"testdata/partner",name)
 if name=="author_test.go"{path="testdata/author_test.go"}`)
	saveTool("api", api)
	regress := read(filepath.Join(a, "cmd/regress/main.go"))
	regress = replace(regress, `"B0", "B1", "B2", "B3", "B1s", "S1", "S2", "B4"`, `"B0","B1s","B4","F-S3","X2e"`,
		"id+\".log\"", "id+\".jsonl\"",
		"controls, started := 0, 0", "controls,started,top:=0,0,0",
		"failed = append(failed, key)", `if !strings.Contains(v.Test,"/"){top++};failed=append(failed,key)`,
		"control-fail-events leaf-failures", "control-fail-events top-failures leaf-failures",
		"%d %d %s\\n", "%d %d %d %s\\n", "controls, leaves,", "controls,top,leaves,",
		"if i+1 < len(failed) && strings.HasPrefix(failed[i+1], k+\"/\") {", `if slices.ContainsFunc(failed[i+1:],func(x string)bool{return strings.HasPrefix(x,k+"/")}){`)
	saveTool("regress", regress)
}
func saveTool(tool, body string) {
	prev := dst
	dst = filepath.Join(builds, "tools")
	save(tool+".go", body)
	dst = prev
}
