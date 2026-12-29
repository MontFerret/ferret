//go:build !ownx2c_patched

package bench

import (
	"context"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/runtime"

	"github.com/MontFerret/ferret/v2/docs/maintainers/architecture/own-x2c/experiments/fixture"
	"github.com/MontFerret/ferret/v2/docs/maintainers/architecture/own-x2c/experiments/harness"
	"github.com/MontFerret/ferret/v2/docs/maintainers/architecture/own-x2c/experiments/own"
)

// The density experiment: 128 native operations on the real baseline VM, of
// which the first K acquire. Each candidate does at each operation exactly
// what its mechanism requires there.
const densityQuery = `FOR x IN 1..128 RETURN OP(x)`

type (
	// run carries what a VM would hand to its dispatch for one execution.
	run struct {
		arena *own.Arena
		typed own.Typed
		calls int
	}

	variant struct {
		name    string
		managed bool
		op      func(r *run, k int64) runtime.Function1
	}
)

func keep(v runtime.Value, r *res, err error) (runtime.Value, error) {
	if err != nil {
		return runtime.None, err
	}

	_ = r

	return v, nil
}

var variants = []variant{
	// The released behaviour: the caller's context, no ownership at all.
	{"control", false, func(r *run, _ int64) runtime.Function1 {
		return func(_ context.Context, v runtime.Value) (runtime.Value, error) {
			r.calls++

			return v, nil
		}
	}},
	// A: one execution context; only acquiring operations do anything.
	{"A-execution", true, func(r *run, k int64) runtime.Function1 {
		return func(ctx context.Context, v runtime.Value) (runtime.Value, error) {
			r.calls++

			if x, _ := v.(runtime.Int); int64(x) <= k {
				res, err := own.Acquire(ctx, openRes)

				return keep(v, res, err)
			}

			return v, nil
		}
	}},
	// B1: an acquiring operation works privately in a derived scope and
	// publishes its result.
	{"B1-scope", true, func(r *run, k int64) runtime.Function1 {
		return func(ctx context.Context, v runtime.Value) (runtime.Value, error) {
			r.calls++

			if x, _ := v.(runtime.Int); int64(x) <= k {
				sctx, h := own.OpenScope(ctx)

				res, g, err := own.AcquireGrant(sctx, openRes)
				if err == nil {
					err = g.Publish()
				}

				_ = h.End()

				return keep(v, res, err)
			}

			return v, nil
		}
	}},
	// B2: every operation is bracketed by region marks, as a VM consumer
	// would bracket a traversal.
	{"B2-marks", true, func(r *run, k int64) runtime.Function1 {
		return func(ctx context.Context, v runtime.Value) (runtime.Value, error) {
			r.calls++

			bracket := r.typed.Enter()

			var (
				acquired *res
				err      error
			)

			if x, _ := v.(runtime.Int); int64(x) <= k {
				acquired, err = own.Acquire(ctx, openRes)
			}

			_ = bracket.Capture().End()

			return keep(v, acquired, err)
		}
	}},
	// C1: strict invocation isolation, one derived authority per call.
	{"C1-invocation", true, func(r *run, k int64) runtime.Function1 {
		return func(ctx context.Context, v runtime.Value) (runtime.Value, error) {
			r.calls++

			ictx, inv := own.WithInvocation(ctx)
			defer inv.End()

			if x, _ := v.(runtime.Int); int64(x) <= k {
				res, err := own.Acquire(ictx, openRes)

				return keep(v, res, err)
			}

			return v, nil
		}
	}},
	// C2: strict invocation isolation from a single-use arena.
	{"C2-arena", true, func(r *run, k int64) runtime.Function1 {
		return func(ctx context.Context, v runtime.Value) (runtime.Value, error) {
			r.calls++

			ictx, inv := r.arena.Next(ctx)
			defer inv.End()

			if x, _ := v.(runtime.Int); int64(x) <= k {
				res, err := own.Acquire(ictx, openRes)

				return keep(v, res, err)
			}

			return v, nil
		}
	}},
	// X2T: the authority is a typed argument of the acquiring producer.
	{"X2T-typed", true, func(r *run, k int64) runtime.Function1 {
		return func(ctx context.Context, v runtime.Value) (runtime.Value, error) {
			r.calls++

			if x, _ := v.(runtime.Int); int64(x) <= k {
				res, _, err := own.AcquireTyped(r.typed, ctx, openRes)

				return keep(v, res, err)
			}

			return v, nil
		}
	}},
}

func BenchmarkDensity(b *testing.B) {
	for _, k := range []int64{0, 1, 16, 128} {
		for _, v := range variants {
			if !v.managed && k != 0 {
				continue
			}

			b.Run("k="+itoa3(k)+"/"+v.name, func(b *testing.B) {
				r := &run{}

				m, err := harness.Compile(densityQuery, nil, func(fns runtime.FunctionDefs) {
					fns.A1().Add("OP", v.op(r, k))
				})
				if err != nil {
					b.Fatal(err)
				}

				bg := context.Background()

				b.ReportAllocs()
				b.ResetTimer()

				for i := 0; i < b.N; i++ {
					ctx := bg

					var exec own.Execution

					if v.managed {
						ctx, exec = own.Begin(bg)
						r.typed = exec.Typed()

						if v.name == "C2-arena" {
							r.arena = own.NewArena(ctx)
						}
					}

					raw, err := m.Run(ctx)
					if err != nil {
						b.Fatal(err)
					}

					if v.managed {
						owner, _ := exec.HandoffIfUsed()
						_ = raw.Close()

						if owner != nil {
							_ = owner.Close()
						}
					} else {
						_ = raw.Close()
					}
				}

				b.StopTimer()

				if r.calls != 128*b.N {
					b.Fatalf("%d operations for %d runs", r.calls, b.N)
				}
			})
		}
	}
}

// BenchmarkOrdinary compares resource-free programs under the caller's plain
// context and under an execution context, on the same unmodified VM.
func BenchmarkOrdinary(b *testing.B) {
	queries := []struct{ name, query string }{
		{"native-128", `FOR x IN 1..128 RETURN PROBE(x)`},
		{"capability-128", `LET p = PROVIDER() FOR x IN 1..128 RETURN p.app`},
		{"compound-count-128", `RETURN COUNT(LENT(128))`},
	}

	for _, q := range queries {
		for _, managed := range []bool{false, true} {
			name := q.name + "/plain-context"
			if managed {
				name = q.name + "/execution-context"
			}

			b.Run(name, func(b *testing.B) {
				w := fixture.NewWorld()

				m, err := harness.Compile(q.query, nil, w.Register)
				if err != nil {
					b.Fatal(err)
				}

				bg := context.Background()

				b.ReportAllocs()
				b.ResetTimer()

				for i := 0; i < b.N; i++ {
					ctx := bg

					var exec own.Execution

					if managed {
						ctx, exec = own.Begin(bg)
					}

					raw, err := m.Run(ctx)
					if err != nil {
						b.Fatal(err)
					}

					if managed {
						_, _ = exec.HandoffIfUsed()
					}

					_ = raw.Close()
				}
			})
		}
	}
}

func itoa3(n int64) string {
	s := ""

	for d := int64(100); d > 0; d /= 10 {
		s += string(rune('0' + (n/d)%10))
	}

	return s
}
