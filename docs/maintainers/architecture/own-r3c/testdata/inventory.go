// Run from the Ferret root. Walk the selected build, excluding tests and overlays.
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

const mod = "github.com/MontFerret/ferret/v2"
const rt = mod + "/pkg/runtime"

type pkg struct {
	ImportPath, Dir, Export string
	GoFiles                 []string
}

func check(err error) {
	if err != nil {
		panic(err)
	}
}

func short(p *types.Package) string {
	if p.Path() == rt {
		return ""
	}

	return p.Name()
}

func main() {
	cmd := exec.Command("go", "list", "-mod=readonly", "-export", "-deps", "-json", ".", "./pkg/...", "./uapi/...")
	cmd.Stderr = os.Stderr
	data, err := cmd.Output()
	check(err)
	dec := json.NewDecoder(bytes.NewReader(data))
	all := map[string]pkg{}
	var packages []pkg
	for dec.More() {
		var p pkg
		check(dec.Decode(&p))
		all[p.ImportPath] = p
		if p.ImportPath == mod || strings.HasPrefix(p.ImportPath, mod+"/") {
			packages = append(packages, p)
		}
	}

	fs := token.NewFileSet()
	imp := importer.ForCompiler(fs, "gc", func(path string) (io.ReadCloser, error) { return os.Open(all[path].Export) })
	r, err := imp.Import(rt)
	check(err)
	scope := r.Scope()
	var defs, sites []string
	methods := map[string]bool{}
	for _, name := range scope.Names() {
		o, ok := scope.Lookup(name).(*types.TypeName)
		if !ok || !o.Exported() {
			continue
		}

		switch t := o.Type().Underlying().(type) {
		case *types.Interface:
			t.Complete()
			var members []string
			for m := range t.NumMethods() {
				fn := t.Method(m)
				methods[fn.Name()] = true
				members = append(members, fn.Name()+strings.TrimPrefix(types.TypeString(fn.Type(), short), "func"))
			}

			if len(members) == 0 {
				members = append(members, types.TypeString(t, short))
			}

			defs = append(defs, fmt.Sprintf("%s\tinterface\t%s", name, strings.Join(members, " | ")))
		case *types.Signature:
			defs = append(defs, fmt.Sprintf("%s\tcallback\t%s", name, types.TypeString(t, short)))
		}
	}

	root, err := os.Getwd()
	check(err)
	for _, p := range packages {
		var files []*ast.File
		for _, name := range p.GoFiles {
			f, err := parser.ParseFile(fs, filepath.Join(p.Dir, name), nil, parser.SkipObjectResolution)
			check(err)
			files = append(files, f)
		}

		if len(files) == 0 {
			continue
		}

		info := types.Info{Selections: map[*ast.SelectorExpr]*types.Selection{}, Uses: map[*ast.Ident]types.Object{}}
		config := types.Config{Importer: imp}
		_, err = config.Check(p.ImportPath, fs, files, &info)
		check(err)
		for _, f := range files {
			ast.Inspect(f, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				if !ok {
					return true
				}

				expr := call.Fun
				switch fun := expr.(type) {
				case *ast.IndexExpr:
					expr = fun.X
				case *ast.IndexListExpr:
					expr = fun.X
				}

				var name, recv string
				switch fn := expr.(type) {
				case *ast.SelectorExpr:
					if sel := info.Selections[fn]; sel != nil {
						if !methods[fn.Sel.Name] {
							return true
						}

						typ := types.TypeString(sel.Recv(), func(p *types.Package) string { return p.Path() })

						obj := sel.Obj()
						if (obj.Pkg() == nil || obj.Pkg().Path() != rt) && !strings.Contains(typ, rt+".") && !strings.Contains(typ, mod+"/pkg/vm/internal/data.") {
							return true
						}

						name = fn.Sel.Name
						recv = types.TypeString(sel.Recv(), func(p *types.Package) string { return p.Name() })
					} else if obj, ok := info.Uses[fn.Sel].(*types.Func); ok && obj.Pkg().Path() == rt && methodsInHelper(obj.Name()) {
						name = obj.Name()
						recv = "runtime"
					}
				case *ast.Ident:
					if obj, ok := info.Uses[fn].(*types.Func); ok && obj.Pkg().Path() == rt && methodsInHelper(obj.Name()) {
						name = obj.Name()
						recv = "runtime"
					}
				}

				if name != "" {
					pos := fs.Position(call.Pos())
					file, err := filepath.Rel(root, pos.Filename)
					check(err)
					sites = append(sites, fmt.Sprintf("%s\t%s\t%s:%d", name, recv, file, pos.Line))
				}

				return true
			})
		}
	}

	sort.Strings(sites)
	fmt.Println("type\tkind\texpanded method set or signature")
	for _, s := range defs {
		fmt.Println(s)
	}

	fmt.Println("call\tstatic receiver or package\tsite")
	for _, s := range sites {
		fmt.Println(s)
	}

	fmt.Fprintf(os.Stderr, "%d packages, %d declarations, %d call sites\n", len(packages), len(defs), len(sites))
}

func methodsInHelper(name string) bool {
	switch name {
	case "ForEach", "ForEachIter", "OpenCursor", "OpenScopedCursor", "OpenStream", "OpenScopedStream", "BuildCollection", "Copy", "CloneOrCopy", "SafeClone", "CursorProviderOf", "ToList", "ToMap", "DefaultQueryOne", "DefaultQueryOneWith", "DefaultQueryCount", "DefaultQueryCountWith", "DefaultQueryExists", "DefaultQueryExistsWith":
		return true
	}

	return false
}
