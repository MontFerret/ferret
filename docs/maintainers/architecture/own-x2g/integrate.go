package main

import "path/filepath"

// integrate applies the Stage B consumer edits to a generated tree. The VM
// guard is the only consumer that named the old lookup and initializer.
// Its embedded scope now says whether it was entered, so the separate
// pointer to that same storage is dropped from the traversal carrier.
func integrate(x string) {
	edit(filepath.Join(x, "pkg/vm/guard.go"),
		"\t\tscope    *lifetime.Boundary\n\t\tembedded lifetime.Boundary\n", "\t\tembedded lifetime.Boundary\n",
		"func (it *traversal) end() error {\n\th := it.scope\n\tit.Iterator = data.Iterator{}\n\tit.scope = nil\n\treturn h.End()\n}",
		`// scope is the embedded boundary once entered. The scopes-disabled control
// keeps the storage and never enters it.
func (it *traversal) scope() *lifetime.Boundary {
	if it.embedded.Entered() {
		return &it.embedded
	}
	return nil
}

func (it *traversal) end() error {
	it.Iterator = data.Iterator{}
	return it.scope().End()
}`,
		`		if p := lifetime.Lookup(ctx); p != nil {
			if n := len(s.guards); n > 0 {
				p = s.guards[n-1].it.scope
			}
			it.embedded.Init(ctx, p, false)
			it.scope = &it.embedded
		}
		if it.scope == nil {
			return runtime.Error(runtime.ErrInvalidOperation, "unmanaged traversal")
		}
		ctx = it.scope
`, `		var enclosing *lifetime.Boundary
		if n := len(s.guards); n > 0 {
			enclosing = s.guards[n-1].it.scope()
		}
		if !it.embedded.Enter(ctx, enclosing, false) {
			return runtime.Error(runtime.ErrInvalidOperation, "unmanaged traversal")
		}
		ctx = &it.embedded
`)
}
