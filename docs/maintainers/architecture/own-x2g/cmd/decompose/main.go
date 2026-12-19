// Command decompose times pieces of one empty scope, in isolation, in a
// fresh copy of the final candidate. It is a diagnostic. Its clocks come
// from a different executable than the campaign's and include work the
// scopes-disabled control also does, so they are not campaign results and
// do not partition the campaign premium.
//
// Usage: go run ./cmd/decompose WORK-DIRECTORY
package main

import (
	"os"
	"os/exec"
	"path/filepath"
)

const source = `package lifetime

import (
	"context"
	"testing"
)

var escaped context.Context

// The helper shape: a heap scope handed to an unknown callee, then ended.
func BenchmarkDecomposeHeapScope(b *testing.B) {
	r := Begin(context.Background(), Policy{Limit: 1})
	for b.Loop() {
		c, s := Open(r, false)
		escaped = c
		var err error
		s.Finish(&err)
	}
}

// The same lookup, initialization and end on storage that does not escape.
func BenchmarkDecomposeStackScope(b *testing.B) {
	r := Begin(context.Background(), Policy{Limit: 1})
	for b.Loop() {
		var s Boundary
		s.Enter(r, nil, false)
		var err error
		s.Finish(&err)
	}
}

// The context lookup alone.
func BenchmarkDecomposeLookup(b *testing.B) {
	var ctx context.Context = Begin(context.Background(), Policy{Limit: 1})
	for b.Loop() {
		if lookup(ctx).r == nil {
			b.Fatal("no authority")
		}
	}
}

// What the scopes-disabled control still pays: the end of an absent scope.
func BenchmarkDecomposeAbsentScope(b *testing.B) {
	for b.Loop() {
		var s *Boundary
		var err error
		s.Finish(&err)
	}
}

// A 48-byte pointer-bearing allocation alone.
func BenchmarkDecomposeAllocation48(b *testing.B) {
	for b.Loop() {
		escaped = &Boundary{}
	}
}

// The 64-byte class X2f's scope occupied.
type former struct {
	Boundary
	pad uintptr
}

func BenchmarkDecomposeAllocation64(b *testing.B) {
	for b.Loop() {
		escaped = &former{}
	}
}
`

func must(e error) {
	if e != nil {
		panic(e)
	}
}

func run(dir string, args ...string) {
	c := exec.Command(args[0], args[1:]...)
	c.Dir = dir
	c.Stdout = os.Stdout
	c.Stderr = os.Stderr
	must(c.Run())
}

func main() {
	root, e := filepath.Abs(os.Args[1])
	must(e)
	dir := filepath.Join(root, "decompose-G")
	must(os.Mkdir(dir, 0755))
	run(root, "cp", "-a", "G/.", dir)
	must(os.WriteFile(filepath.Join(dir, "pkg/internal/lifetime/decompose_test.go"), []byte(source), 0644))
	run(dir, "go", "test", "-run", "^$", "-bench", "^BenchmarkDecompose", "-benchmem", "-benchtime=300ms", "-count=8", "-cpu=2", "./pkg/internal/lifetime")
}
