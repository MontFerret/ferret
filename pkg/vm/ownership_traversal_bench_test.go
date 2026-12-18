package vm_test

import (
	"context"
	"errors"
	"io"
	"strconv"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/compiler"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/source"
	"github.com/MontFerret/ferret/v2/pkg/stdlib"
	"github.com/MontFerret/ferret/v2/pkg/vm"
)

type (
	traversalBenchSource struct {
		runtime.Value
		loan     traversalBenchReader
		values   []runtime.Value
		grants   int
		starts   int
		reads    int
		releases int
		fresh    bool
	}

	traversalBenchReader struct {
		source *traversalBenchSource
		index  int
	}
)

func (s *traversalBenchSource) Copy() runtime.Value { return s }

func (s *traversalBenchSource) Iterate(context.Context) (runtime.Iterator, error) {
	return nil, errors.New("cursor declaration bypassed")
}

func (s *traversalBenchSource) CursorGrant(context.Context) (runtime.CursorGrant, error) {
	s.grants++
	if s.fresh {
		return runtime.FreshCursor(s.open), nil
	}

	s.loan.index = 0

	return runtime.BorrowedCursor(&s.loan), nil
}

func (s *traversalBenchSource) open(context.Context) (runtime.Iterator, error) {
	s.starts++

	return &traversalBenchReader{source: s}, nil
}

func (r *traversalBenchReader) Next(context.Context) (runtime.Value, runtime.Value, error) {
	s := r.source
	s.reads++
	if r.index == len(s.values) {
		return nil, nil, io.EOF
	}

	v := s.values[r.index]
	r.index++

	return v, v, nil
}

func (r *traversalBenchReader) Close() error {
	r.source.releases++

	return nil
}

// Pre-box values and keys to isolate the traversal from per-row host allocations.
// Default FOR bypasses declared fresh factories, so it has no fresh control.
func BenchmarkOwnershipTraversal(b *testing.B) {
	for _, path := range []struct {
		name    string
		managed bool
		fresh   bool
	}{
		{"Loan/Default", false, false},
		{"Loan/Managed", true, false},
		{"Fresh/Default", false, true},
		{"Fresh/Managed", true, true},
	} {
		for _, n := range []int{8, 1024} {
			suffix := path.name + "/" + strconv.Itoa(n)
			if !path.fresh || path.managed {
				b.Run("For/"+suffix, func(b *testing.B) {
					benchmarkTraversal(b, n, path.managed, path.fresh, true)
				})
			}

			b.Run("Count/"+suffix, func(b *testing.B) {
				benchmarkTraversal(b, n, path.managed, path.fresh, false)
			})
		}
	}
}

func benchmarkTraversal(b *testing.B, size int, managed, fresh, loop bool) {
	ctx := context.Background()
	src := &traversalBenchSource{Value: runtime.String("scan"), fresh: fresh, values: make([]runtime.Value, size)}
	src.loan.source = src
	for i := range src.values {
		src.values[i] = runtime.Int(i)
	}

	query := "RETURN count(@src)"
	if loop {
		query = "RETURN (FOR x IN @src RETURN x)"
	}

	c, err := compiler.New(compiler.WithOptimizationLevel(compiler.Full))
	if err != nil {
		b.Fatal(err)
	}

	p, err := c.Compile(ctx, source.NewAnonymous(query))
	if err != nil {
		b.Fatal(err)
	}

	var opts []vm.Option
	if managed {
		opts = append(opts, vm.WithResourceLimit(1))
	}

	m, err := vm.NewWith(p, opts...)
	if err != nil {
		b.Fatal(err)
	}

	b.Cleanup(func() {
		if err := m.Close(); err != nil {
			b.Error(err)
		}
	})

	env, err := vm.NewEnvironment([]vm.EnvironmentOption{vm.WithNamespace(stdlib.New()), vm.WithParam("src", src)})
	if err != nil {
		b.Fatal(err)
	}

	runs := 0
	run := func() {
		runs++
		out, err := m.Run(ctx, env)
		if err != nil {
			b.Fatal(err)
		}

		if loop {
			list := out.Root().(runtime.List)
			n, err := list.Length(ctx)
			if err != nil || n != runtime.Int(size) {
				b.Fatalf("length=%d err=%v", n, err)
			}

			last, err := list.At(ctx, n-1)
			if err != nil || last != runtime.Int(size-1) {
				b.Fatalf("last=%v err=%v", last, err)
			}
		} else if out.Root() != runtime.Int(size) {
			b.Fatalf("count=%v", out.Root())
		}

		want := 0
		if fresh {
			want = runs
		}

		if src.grants != runs || src.starts != want || src.reads != runs*(size+1) || src.releases != want {
			b.Fatalf("runs=%d grants=%d starts=%d reads=%d releases=%d", runs, src.grants, src.starts, src.reads, src.releases)
		}

		if err := out.Close(); err != nil || src.releases != want {
			b.Fatalf("close=%v releases=%d", err, src.releases)
		}
	}

	run()
	b.ReportAllocs()
	for b.Loop() {
		run()
	}
}
