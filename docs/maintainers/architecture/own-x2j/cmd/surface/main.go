// Command surface compares compiled packages in both directions toward G.
// The historical inventory loop is adapted from OWN.X2f cmd/api at bf7fc3f2.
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

func exports(dir string, packages []string) (map[string]string, map[string]string) {
	extra := map[string]string{}
	out := map[string]string{}
	paths := map[string]string{}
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
			// Keep constraints and alias targets as a separate view. In particular
			// "defined" in the historical surface alone says nothing about T.
			switch a := typ.(type) {
			case *types.Named:
				for i := 0; i < a.TypeParams().Len(); i++ {
					x := a.TypeParams().At(i)
					extra[fmt.Sprintf("%s[T%d]", id, i)] = types.TypeString(x.Constraint(), nil)
				}
			case *types.Alias:
				extra[id] = types.TypeString(a.Rhs(), nil)
				for i := 0; i < a.TypeParams().Len(); i++ {
					extra[fmt.Sprintf("%s[T%d]", id, i)] = types.TypeString(a.TypeParams().At(i).Constraint(), nil)
				}
			}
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
	return out, extra
}

type delta struct{ Added, Removed, Changed, Same int }

func compare(w io.Writer, before, after map[string]string) delta {
	var d delta
	keys := maps.Clone(before)
	maps.Copy(keys, after)
	fmt.Fprintln(w, "status\tkey\tbefore\tG")
	for _, k := range slices.Sorted(maps.Keys(keys)) {
		a, was := before[k]
		b, now := after[k]
		kind := ""
		switch {
		case !was:
			d.Added++
			kind = "add"
		case !now:
			d.Removed++
			kind = "remove"
		case a != b:
			d.Changed++
			kind = "change"
		default:
			d.Same++
			continue
		}
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\n", kind, k, a, b)
	}
	return d
}

func main() {
	if len(os.Args) != 5 {
		panic("surface OUT alpha P G")
	}
	dir := os.Args[1]
	must(os.MkdirAll(dir, 0755))
	for _, set := range []struct {
		name string
		pkgs []string
	}{
		{"eight", []string{".", "./pkg/runtime", "./pkg/sdk", "./pkg/module", "./pkg/vm", "./pkg/engine", "./pkg/encoding", "./uapi"}},
		{"compat", []string{"./compat/runtime/core"}},
	} {
		fmt.Println(set.name, set.pkgs)
		var surface, details [3]map[string]string
		ids := []string{"alpha", "P", "G"}
		for i, id := range ids {
			surface[i], details[i] = exports(os.Args[2+i], set.pkgs)
			if len(surface[i]) == 0 {
				panic("no exports")
			}
			for j, items := range []map[string]string{surface[i], details[i]} {
				label := set.name + "-" + id
				if j == 1 {
					label += "-typeinfo"
				}
				var output strings.Builder
				h := sha256.New()
				for _, k := range slices.Sorted(maps.Keys(items)) {
					fmt.Fprintln(h, k, items[k])
					fmt.Fprintf(&output, "%s\t%s\n", k, items[k])
				}
				fmt.Printf("%s %d entries %x\n", label, len(items), h.Sum(nil))
				must(os.WriteFile(filepath.Join(dir, label+".tsv"), []byte(output.String()), 0644))
			}
		}
		for _, i := range []int{0, 1} {
			for j, items := range [][3]map[string]string{surface, details} {
				label := set.name + "-" + ids[i] + "-to-G"
				if j == 1 {
					label += "-typeinfo"
				}
				var output strings.Builder
				d := compare(&output, items[i], items[2])
				fmt.Printf("%s %+v\n", label, d)
				must(os.WriteFile(filepath.Join(dir, label+".tsv"), []byte(output.String()), 0644))
			}
		}
	}
}
