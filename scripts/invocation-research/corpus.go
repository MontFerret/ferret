package main

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func (c *campaign) corpus() error {
	cmd := exec.Command("git", "rev-parse", "--git-common-dir")
	cmd.Dir = c.root
	common, err := cmd.Output()
	if err != nil {
		return err
	}
	commonPath := strings.TrimSpace(string(common))
	if !filepath.IsAbs(commonPath) {
		commonPath = filepath.Join(c.root, commonPath)
	}
	siblings := filepath.Dir(filepath.Dir(commonPath))
	corpora := []struct{ name, root, sha, subtree string }{
		{"core", c.root, historical[3].sha, "pkg/stdlib"},
		{"contrib", filepath.Join(siblings, "contrib"), "cc618dbf9eadf7afb92bfeee35d382f75c923342", "modules"},
		{"examples", filepath.Join(siblings, "examples"), "ad586fe6b1476aecf54a7c9cdeb1db3e0f8bfab0", "examples"},
	}
	var rows [][]string
	rows = append(rows, []string{"corpus", "revision", "path", "line", "function", "context_type", "direct_context_methods", "calls_receiving_context", "resource_syntax_hints"})
	var manifests []map[string]string
	for _, corpus := range corpora {
		other := *c
		other.root = corpus.root
		if err := other.snapshot("corpus-"+corpus.name, corpus.sha); err != nil {
			return err
		}
		root := filepath.Join(c.work, "corpus-"+corpus.name)
		err := filepath.WalkDir(filepath.Join(root, corpus.subtree), func(path string, d os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				return nil
			}
			rel, _ := filepath.Rel(root, path)
			if strings.HasSuffix(path, ".fql") {
				data, err := os.ReadFile(path)
				if err != nil {
					return err
				}
				manifests = append(manifests, map[string]string{"corpus": corpus.name, "revision": corpus.sha, "path": rel, "sha256": digest(data)})
				return nil
			}
			if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return nil
			}
			if corpus.name == "contrib" && !strings.Contains(filepath.ToSlash(rel), "/lib/") {
				return nil
			}
			fset := token.NewFileSet()
			file, err := parser.ParseFile(fset, path, nil, 0)
			if err != nil {
				return err
			}
			ast.Inspect(file, func(node ast.Node) bool {
				var name string
				var typ *ast.FuncType
				var body *ast.BlockStmt
				switch fn := node.(type) {
				case *ast.FuncDecl:
					name, typ, body = fn.Name.Name, fn.Type, fn.Body
				case *ast.FuncLit:
					name, typ, body = "<literal>", fn.Type, fn.Body
				default:
					return true
				}
				if typ.Params == nil || len(typ.Params.List) == 0 || body == nil {
					return true
				}
				param := typ.Params.List[0]
				selector, ok := param.Type.(*ast.SelectorExpr)
				if !ok || (selector.Sel.Name != "CallContext" && !(corpus.name == "contrib" && selector.Sel.Name == "Context")) {
					return true
				}
				ctxName := ""
				if len(param.Names) != 0 {
					ctxName = param.Names[0].Name
				}
				methods, calls, resources := map[string]bool{}, map[string]bool{}, map[string]bool{}
				ast.Inspect(body, func(n ast.Node) bool {
					if s, ok := n.(*ast.SelectorExpr); ok {
						if x, ok := s.X.(*ast.Ident); ok && x.Name == ctxName && ctxName != "_" {
							methods[s.Sel.Name] = true
						}
						if strings.Contains(s.Sel.Name, "Acquire") || strings.Contains(s.Sel.Name, "Cursor") || strings.Contains(s.Sel.Name, "Stream") || strings.Contains(s.Sel.Name, "Destination") {
							resources[s.Sel.Name] = true
						}
					}
					if call, ok := n.(*ast.CallExpr); ok {
						for _, arg := range call.Args {
							if id, ok := arg.(*ast.Ident); ok && id.Name == ctxName && ctxName != "_" {
								if id, ok := call.Fun.(*ast.Ident); ok {
									calls[id.Name] = true
								} else if s, ok := call.Fun.(*ast.SelectorExpr); ok {
									calls[s.Sel.Name] = true
								}
							}
						}
					}
					return true
				})
				rows = append(rows, []string{corpus.name, corpus.sha, rel, fmt.Sprint(fset.Position(node.Pos()).Line), name, selector.Sel.Name, sortedKeys(methods), sortedKeys(calls), sortedKeys(resources)})
				return true
			})
			return nil
		})
		if err != nil {
			return err
		}
	}
	f, err := os.Create(filepath.Join(c.out, "corpus.csv"))
	if err != nil {
		return err
	}
	w := csv.NewWriter(f)
	w.WriteAll(rows)
	err = w.Error()
	f.Close()
	if err != nil {
		return err
	}
	data, err := json.MarshalIndent(manifests, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(c.out, "example-files.json"), append(data, '\n'), 0644)
}
