// Command api checks compiled exports, both method sets and public fields.
// A separate module exercises released author signatures and new cooperation.
package main

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"go/importer"
	"go/token"
	"go/types"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
)

const module = "github.com/MontFerret/ferret/v2"

func must(e error) {
	if e != nil {
		panic(e)
	}
}
func run(dir string, args ...string) []byte {
	cmd := exec.Command("go", args...)
	cmd.Dir = dir
	b, e := cmd.CombinedOutput()
	if e != nil {
		fmt.Print(string(b))
		panic(e)
	}
	return b
}

func exports(dir string) map[string]string {
	out := map[string]string{}
	paths := map[string]string{}
	packages := []string{".", "./pkg/runtime", "./pkg/sdk", "./pkg/module", "./pkg/vm", "./pkg/engine", "./pkg/encoding", "./uapi"}
	raw := run(dir, append([]string{"list", "-export", "-deps", "-json=Export,ImportPath"}, packages...)...)
	d := json.NewDecoder(strings.NewReader(string(raw)))
	for d.More() {
		var x struct{ Export, ImportPath string }
		must(d.Decode(&x))
		paths[x.ImportPath] = x.Export
	}
	imp := importer.ForCompiler(token.NewFileSet(), "gc", func(p string) (io.ReadCloser, error) { return os.Open(paths[p]) })
	for _, path := range packages {
		path = strings.TrimPrefix(path, ".")
		p, e := imp.Import(module + path)
		must(e)
		for _, name := range p.Scope().Names() {
			o := p.Scope().Lookup(name)
			if !o.Exported() {
				continue
			}
			id := path + "." + name
			out[id] = types.ObjectString(o, nil)
			// Result names do not participate in Go function type identity.
			if f, ok := o.(*types.Func); ok {
				sig := f.Signature()
				if sig.TypeParams().Len() == 0 {
					var results []*types.Var
					for v := range sig.Results().Variables() {
						results = append(results, types.NewVar(token.NoPos, nil, "", v.Type()))
					}
					out[id] = types.TypeString(types.NewSignatureType(nil, nil, nil, sig.Params(), types.NewTuple(results...), sig.Variadic()), nil)
				}
			}
			tn, ok := o.(*types.TypeName)
			if !ok {
				continue
			}
			typ := tn.Type()
			if !tn.IsAlias() {
				out[id] = "defined"
			}
			switch u := typ.Underlying().(type) {
			case *types.Struct:
				for i := 0; i < u.NumFields(); i++ {
					v := u.Field(i)
					if v.Exported() {
						out[id+"."+v.Name()] = types.ObjectString(v, nil)
					}
				}
			default:
				out[id] += " " + types.TypeString(u, nil)
			}
			for i, receiver := range []types.Type{typ, types.NewPointer(typ)} {
				set := types.NewMethodSet(receiver)
				for j := 0; j < set.Len(); j++ {
					f := set.At(j)
					if f.Obj().Exported() {
						out[fmt.Sprintf("%s[%d].%s", id, i, f.Obj().Name())] = types.TypeString(f.Type(), nil)
					}
				}
			}
		}
	}
	return out
}

func main() {
	w, e := filepath.Abs(os.Args[1])
	must(e)
	var ref map[string]string
	for _, id := range []string{"alpha", "B0", "B4"} {
		dir := filepath.Join(w, id)
		current := exports(dir)
		h := sha256.New()
		for _, k := range slices.Sorted(maps.Keys(current)) {
			fmt.Fprintln(h, k, current[k])
		}
		fmt.Printf("%s %d entries %x\n", id, len(current), h.Sum(nil))
		if ref == nil {
			ref = current
		}
		exceptions := map[string]bool{"/pkg/vm.Result[1].AdoptValue": true, "/pkg/vm.Result[1].AdoptCloser": true, "/pkg/vm.Materialized.Closers": true}
		for _, k := range slices.Sorted(maps.Keys(ref)) {
			if current[k] == ref[k] {
				continue
			}
			if id != "B4" || !exceptions[k] || current[k] != "" {
				panic(fmt.Sprintf("unexpected change %s: %s -> %s", k, ref[k], current[k]))
			}
			fmt.Println("removed", k, ref[k])
			delete(exceptions, k)
		}
		if id == "B4" && len(exceptions) > 0 {
			panic("missing exceptions")
		}
		for _, k := range slices.Sorted(maps.Keys(current)) {
			if _, ok := ref[k]; !ok {
				if id != "B4" {
					panic(k)
				}
				fmt.Println("added", k, current[k])
			}
		}
		dst := filepath.Join(w, "partner-"+id)
		must(os.MkdirAll(dst, 0755))
		for _, name := range []string{"go.mod", "go.sum", "ordinary_test.go", "catalog_test.go"} {
			path := filepath.Join(dir, name)
			if strings.HasSuffix(name, ".go") {
				if name == "catalog_test.go" && id != "B4" {
					continue
				}
				path = "testdata/partner/" + name
			}
			b, e := os.ReadFile(path)
			must(e)
			if name == "go.mod" {
				b = []byte(strings.Replace(string(b), module, "example.org/partner", 1) + "\nrequire " + module + " v2.0.0-alpha.64\nreplace " + module + " => ../" + id + "\n")
			}
			must(os.WriteFile(filepath.Join(dst, name), b, 0644))
		}
		fmt.Print(string(run(dst, "test", "-v", "-count=1", "./...")))
	}
}
