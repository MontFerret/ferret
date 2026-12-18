package vm_test

import (
	"context"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/compiler"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/source"
	"github.com/MontFerret/ferret/v2/pkg/vm"
)

// Time a complete compiled wait, including the trigger barrier, reader shutdown
// and result disposal. Only one ANY arm has an event. Legacy Subscribe always
// opens a fresh stream, so there is no equivalent legacy loan measurement.
func BenchmarkOwnershipWaitFor(b *testing.B) {
	for _, path := range []struct {
		name    string
		managed bool
		loan    bool
	}{
		{"Fresh/Default", false, false},
		{"Fresh/Managed", true, false},
		{"Loan/Managed", true, true},
	} {
		for _, wait := range []struct {
			name, query string
			arms        int
			want        runtime.Int
		}{
			{"Single", "RETURN WAITFOR EVENT 'a' IN @a TRIGGER ()", 1, 5},
			{"Any", "RETURN WAITFOR EVENT ANY { 'a' IN @a 'b' IN @b } TRIGGER ()", 2, 5},
			{"All", "LET v = WAITFOR EVENT ALL { 'a' IN @a 'b' IN @b } TRIGGER () RETURN v[0]*10 + v[1]", 2, 57},
		} {
			b.Run(path.name+"/"+wait.name, func(b *testing.B) {
				ctx := context.Background()
				c, err := compiler.New(compiler.WithOptimizationLevel(compiler.Full))
				if err != nil {
					b.Fatal(err)
				}

				p, err := c.Compile(ctx, source.NewAnonymous(wait.query))
				if err != nil {
					b.Fatal(err)
				}

				var opts []vm.Option
				if path.managed {
					opts = append(opts, vm.WithResourceLimit(wait.arms))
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

				a := newWaitBenchSource(5)
				second := newWaitBenchSource(0)
				if wait.name == "All" {
					second = newWaitBenchSource(7)
				}

				env, err := vm.NewEnvironment([]vm.EnvironmentOption{
					vm.WithParam("a", a.input(path.loan)), vm.WithParam("b", second.input(path.loan)),
				})
				if err != nil {
					b.Fatal(err)
				}

				run := func() {
					out, err := m.Run(ctx, env)
					if err != nil {
						b.Fatal(err)
					}

					if out.Root() != wait.want {
						b.Fatalf("root = %v, want %v", out.Root(), wait.want)
					}

					if err := out.Close(); err != nil {
						b.Fatal(err)
					}
				}

				run()
				b.ReportAllocs()
				for b.Loop() {
					run()
				}

				for _, arm := range []*waitBenchSource{a, second}[:wait.arms] {
					starts, loans := b.N+1, 0
					if path.loan {
						starts, loans = 0, b.N+1
					}

					if arm.starts != starts || arm.releases != starts || arm.loans != loans {
						b.Fatalf("starts=%d releases=%d loans=%d", arm.starts, arm.releases, arm.loans)
					}
				}
			})
		}
	}
}
