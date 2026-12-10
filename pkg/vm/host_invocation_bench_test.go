package vm

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/compiler"
	"github.com/MontFerret/ferret/v2/pkg/internal/cleanup"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	vmtest "github.com/MontFerret/ferret/v2/pkg/vm/test"
)

// Representative combinations isolate dimensions instead of multiplying them.
func BenchmarkHostInvocation(b *testing.B) {
	type fixture struct {
		name, query, behavior, parent, retention string
		production                               bool
	}
	var cases []fixture
	for _, n := range []int{0, 1, 2, 32, 33, 34, 64, 65, 66, 128, 1024} {
		var q strings.Builder
		for i := 0; i < n; i++ {
			fmt.Fprintf(&q, "LET v%d = PING()\n", i)
		}
		q.WriteString("RETURN @run ? PING() : 1")
		cases = append(cases, fixture{name: fmt.Sprintf("sites/%d", n), query: q.String()})
		cases = append(cases, fixture{name: fmt.Sprintf("loop/%d", n), query: fmt.Sprintf("FOR x IN 1..%d FILTER x <= %d RETURN PING()", max(1, n), n)})
	}
	cases = append(cases, fixture{name: "long-loop", query: "FOR x IN 1..65536 RETURN PING()"})
	for _, behavior := range []string{"borrow", "value", "scope", "private", "failure", "protected", "retry", "recovered"} {
		q := "RETURN PING()"
		if behavior == "borrow" {
			q = "RETURN PING(@resource)"
		}
		if behavior == "protected" {
			q += " ON ERROR RETURN NONE"
		}
		if behavior == "retry" {
			q += " ON ERROR RETRY 1 OR RETURN NONE"
		}
		cases = append(cases, fixture{name: "callback/" + behavior, query: q, behavior: behavior})
	}
	for _, parent := range []string{"cancelable", "value", "canceled"} {
		cases = append(cases, fixture{name: "parent/" + parent, query: "RETURN PING()", behavior: "value", parent: parent})
	}
	for _, retention := range []string{"bounded", "sparse", "complete"} {
		cases = append(cases, fixture{name: "retention/" + retention, query: "FOR x IN 1..128 RETURN PING()", retention: retention})
	}
	cases = append(cases, fixture{name: "production", query: "FOR x IN 1..128 RETURN PING()", production: true})
	cases = append(cases, fixture{name: "sparse-zero", query: "RETURN @run ? [" + strings.Repeat("PING(),", 127) + "PING()] : 0"})
	cases = append(cases, fixture{name: "short-circuit", query: "RETURN @run AND PING()"})
	for _, n := range []int{1, 2} {
		cases = append(cases, fixture{name: fmt.Sprintf("sparse-%d", n), query: "LET a = PING()\n" + map[int]string{1: "", 2: "LET b = PING()\n"}[n] + "RETURN @run ? [" + strings.Repeat("PING(),", 127) + "PING()] : a"})
	}
	for _, c := range cases {
		b.Run(c.name, func(b *testing.B) {
			program := benchmarkCompileCancellationProgram(b, mustNewCompiler(b, compiler.WithOptimizationLevel(compiler.None)), c.query)
			fault := errors.New("private cleanup")
			calls := 0
			var held []runtime.CallContext
			source := &routeSource{}
			borrowed := &benchmarkBorrowedHostValue{Value: runtime.Int(42)}
			env, err := NewEnvironment([]EnvironmentOption{WithParam("run", runtime.False), WithParam("resource", borrowed), WithFunction("PING", func(ctx runtime.CallContext, args ...runtime.Value) (runtime.Value, error) {
				calls++
				switch c.retention {
				case "bounded":
					if len(held) < 8 {
						held = append(held, ctx)
					} else {
						held[calls%8] = ctx
					}
				case "sparse":
					if calls%32 == 0 {
						held = append(held, ctx)
					}
				case "complete":
					held = append(held, ctx)
				}
				switch c.behavior {
				case "borrow":
					return args[0].(*benchmarkBorrowedHostValue).Value, nil
				case "value":
					ctx.Value(routeKey{})
					ctx.Done()
					ctx.Err()
					ctx.Deadline()
				case "scope":
					cleanup.ScopeOf(ctx)
				case "private":
					cursor, e := runtime.OpenCursor(ctx, source)
					if e != nil {
						return nil, e
					}
					if e = cursor.Close(); e != nil {
						return nil, e
					}
				case "failure", "protected":
					return runtime.None, fault
				case "retry":
					if calls%2 == 1 {
						return runtime.None, fault
					}
				case "recovered":
					func() {
						defer func() { _ = recover() }()
						defer func() { cleanup.Unwinding(ctx, fault) }()
						panic(fault)
					}()
				}
				return runtime.Int(1), nil
			})})
			if err != nil {
				b.Fatal(err)
			}
			var options []Option
			if !c.production {
				options = append(options, WithTesting(vmtest.WithBenchmarkMode()))
			}
			vm, err := NewWith(program, options...)
			if err != nil {
				b.Fatal(err)
			}
			defer vm.Close()
			var ctx context.Context = context.Background()
			if c.parent == "cancelable" || c.parent == "canceled" {
				var cancel context.CancelFunc
				ctx, cancel = context.WithCancel(ctx)
				defer cancel()
				if c.parent == "canceled" {
					cancel()
				}
			}
			if c.parent == "value" {
				ctx = context.WithValue(ctx, routeKey{}, 42)
			}
			b.ReportAllocs()
			b.ResetTimer()
			for range b.N {
				calls = 0
				clear(held)
				held = held[:0]
				result, e := vm.Run(ctx, env)
				if c.parent == "canceled" {
					if !errors.Is(e, context.Canceled) {
						b.Fatalf("cancellation=%v", e)
					}
					continue
				}
				if c.behavior == "failure" {
					if !errors.Is(e, fault) {
						b.Fatalf("failure=%v", e)
					}
					continue
				}
				if e != nil {
					b.Fatal(e)
				}
				e = result.Close()
				if c.behavior == "recovered" {
					if !errors.Is(e, fault) {
						b.Fatalf("cleanup=%v", e)
					}
				} else if e != nil {
					b.Fatal(e)
				}
			}
			if borrowed.closes != 0 {
				b.Fatal("borrowed resource closed")
			}
		})
	}
}
