package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

type (
	testPackage struct {
		Families     map[string]string
		Dir          string
		ImportPath   string
		TestGoFiles  []string
		XTestGoFiles []string
	}

	workloads struct {
		Packages map[string]testPackage
		Module   string
	}
)

func inventory(ctx context.Context, root, suite string, p policy) (workloads, error) {
	var module bytes.Buffer
	if err := runCmd(ctx, root, &module, "go", "list", "-m", "-f", "{{.Path}}"); err != nil {
		return workloads{}, err
	}

	var output bytes.Buffer
	args := append([]string{"list", "-json"}, p.config.packages...)
	if err := runCmd(ctx, root, &output, "go", args...); err != nil {
		return workloads{}, err
	}

	result := workloads{Module: strings.TrimSpace(module.String()), Packages: make(map[string]testPackage)}
	decoder := json.NewDecoder(&output)

	for {
		var pkg testPackage

		err := decoder.Decode(&pkg)
		if errors.Is(err, io.EOF) {
			break
		}

		if err != nil {
			return workloads{}, err
		}

		pkg.Families = make(map[string]string)
		for _, files := range [][]string{pkg.TestGoFiles, pkg.XTestGoFiles} {
			if err := discoverFamilies(root, pkg, files, p); err != nil {
				return workloads{}, err
			}
		}

		if len(pkg.Families) > 0 {
			result.Packages[pkg.ImportPath] = pkg
		}
	}

	return result, nil
}

func discoverFamilies(root string, pkg testPackage, files []string, p policy) error {
	positions := token.NewFileSet()
	declarations := make(map[string]ast.Node)
	imports := make(map[ast.Node]map[string]string)
	methods := make(map[string][]*ast.FuncDecl)
	families := make(map[string]*ast.FuncDecl)

	for _, filename := range files {
		file, err := parser.ParseFile(positions, filepath.Join(pkg.Dir, filename), nil, parser.SkipObjectResolution)
		if err != nil {
			return err
		}

		fileImports := make(map[string]string)
		for _, item := range file.Imports {
			name := filepath.Base(strings.Trim(item.Path.Value, "\""))
			if item.Name != nil {
				name = item.Name.Name
			}

			fileImports[name] = item.Path.Value
		}

		for _, item := range file.Decls {
			switch decl := item.(type) {
			case *ast.FuncDecl:
				if decl.Recv != nil {
					receiver := decl.Recv.List[0].Type
					if ptr, ok := receiver.(*ast.StarExpr); ok {
						receiver = ptr.X
					}
					switch v := receiver.(type) {
					case *ast.IndexExpr:
						receiver = v.X
					case *ast.IndexListExpr:
						receiver = v.X
					}
					if typ, ok := receiver.(*ast.Ident); ok {
						methods[typ.Name] = append(methods[typ.Name], decl)
						imports[decl] = fileImports
					}
					continue
				}

				declarations[decl.Name.Name] = decl
				imports[decl] = fileImports
				if isBenchmark(decl) {
					families[decl.Name.Name] = decl
				}
			case *ast.GenDecl:
				for _, spec := range decl.Specs {
					switch value := spec.(type) {
					case *ast.ValueSpec:
						for _, name := range value.Names {
							declarations[name.Name] = decl
						}
					case *ast.TypeSpec:
						declarations[value.Name.Name] = decl
					}
				}

				imports[decl] = fileImports
			}
		}
	}

	inputDigests := make(map[string]string)
	for name, decl := range families {
		source, err := workloadSource(decl, declarations, imports, methods)
		if err != nil {
			return err
		}

		var inputs []string
		for _, r := range p.Rules {
			if !r.matches(series{Package: pkg.ImportPath, Family: name}) {
				continue
			}

			if r.Phase != "" {
				inputs = append(inputs, "phase="+r.Phase)
			}
			if r.InputImport != "" {
				if _, used := source["import "+r.InputImport]; !used {
					continue
				}
			}
			for _, filename := range r.Inputs {
				if !filepath.IsLocal(filename) {
					return fmt.Errorf("invalid workload input %q", filename)
				}

				hash, found := inputDigests[filename]
				if !found {
					data, err := os.ReadFile(filepath.Join(root, filename))
					if err != nil {
						return err
					}
					hash = digest(data)
					inputDigests[filename] = hash
				}

				inputs = append(inputs, filename+"="+hash)
			}
		}

		slices.Sort(inputs)
		pkg.Families[name] = digest([]any{source, slices.Compact(inputs)})
	}

	return nil
}

func workloadSource(decl ast.Node, declarations map[string]ast.Node, imports map[ast.Node]map[string]string, methods map[string][]*ast.FuncDecl) (map[string]string, error) {
	source := make(map[string]string)
	visited := make(map[ast.Node]bool)
	queue := []ast.Node{decl}
	if main := declarations["TestMain"]; main != nil {
		queue = append(queue, main)
	}

	for len(queue) > 0 {
		item := queue[0]
		queue = queue[1:]
		if visited[item] {
			continue
		}

		visited[item] = true
		var formatted bytes.Buffer
		if err := format.Node(&formatted, token.NewFileSet(), item); err != nil {
			return nil, err
		}

		text := formatted.String()
		source[text] = ""
		ast.Inspect(item, func(child ast.Node) bool {
			id, ok := child.(*ast.Ident)
			if ok {
				if dep := declarations[id.Name]; dep != nil && !visited[dep] {
					queue = append(queue, dep)
					for _, method := range methods[id.Name] {
						queue = append(queue, method)
					}
				}

				if imported := imports[item][id.Name]; imported != "" {
					source[text+" import "+id.Name] = imported
					source["import "+strings.Trim(imported, `"`)] = imported
				}
			}

			return true
		})
	}

	return source, nil
}

func isBenchmark(decl *ast.FuncDecl) bool {
	name, found := strings.CutPrefix(decl.Name.Name, "Benchmark")
	if !found {
		return false
	}

	first, _ := utf8.DecodeRuneInString(name)
	if unicode.IsLower(first) || decl.Type.Results != nil || len(decl.Type.Params.List) != 1 {
		return false
	}

	arg, ok := decl.Type.Params.List[0].Type.(*ast.StarExpr)
	if !ok {
		return false
	}

	switch t := arg.X.(type) {
	case *ast.SelectorExpr:
		return t.Sel.Name == "B"
	case *ast.Ident:
		return t.Name == "B"
	default:
		return false
	}
}

func (p policy) disabled(s series) bool {
	result := false
	for _, r := range p.Rules {
		if r.matches(s) && r.Status != "" && r.Name == "" {
			result = r.Status == "disabled"
		}
	}

	return result
}

func (w workloads) hasDisabled(p policy) bool {
	for _, pkg := range w.Packages {
		for family := range pkg.Families {
			if p.disabled(series{Package: pkg.ImportPath, Family: family}) {
				return true
			}
		}
	}

	return false
}

func (pkg testPackage) enabled(p policy) []string {
	names := make([]string, 0, len(pkg.Families))
	for family := range pkg.Families {
		if !p.disabled(series{Package: pkg.ImportPath, Family: family}) {
			names = append(names, family)
		}
	}

	slices.Sort(names)

	return names
}
