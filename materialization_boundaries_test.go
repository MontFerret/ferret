package ferret_test

import (
	"context"
	"errors"
	"testing"

	"github.com/MontFerret/api"
	"github.com/MontFerret/ferret/v2"
	"github.com/MontFerret/ferret/v2/pkg/compiler"
	"github.com/MontFerret/ferret/v2/pkg/debugger"
	"github.com/MontFerret/ferret/v2/pkg/encoding"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/source"
	"github.com/MontFerret/ferret/v2/pkg/vm"
	"github.com/MontFerret/ferret/v2/uapi"
)

// A missing codec exercises the production handoff without asking legacy
// discovery to distinguish a loan from a fresh result. Successful borrowed
// encoding is qualified on the isolated result until producer activation.
func TestMaterializationOwnershipBoundaries(t *testing.T) {
	for _, level := range []struct {
		native ferret.OptimizationLevel
		raw    compiler.OptimizationLevel
	}{
		{ferret.OptimizationNone, compiler.None}, {ferret.OptimizationBasic, compiler.Basic}, {ferret.OptimizationFull, compiler.Full},
	} {
		for _, boundary := range []string{"raw", "native", "universal", "debug"} {
			if boundary == "debug" && level.raw != compiler.None {
				continue
			}
			for _, origin := range []string{"borrowed", "fresh"} {
				t.Run(level.native.String()+"/"+boundary+"/"+origin, func(t *testing.T) {
					ctx := t.Context()
					var opens, closes int
					p := &terminalResource{Value: runtime.String("handle"), release: func() error { closes++; return nil }, marshal: func() ([]byte, error) { t.Fatal("missing codec accessed value"); return nil, nil }}
					register := func(fns runtime.FunctionDefs) {
						fns.A0().Add("OPEN", func(context.Context) (runtime.Value, error) { opens++; return p, nil })
					}
					query := "RETURN OPEN()"
					wantOpens, wantCloses := 1, 1
					if origin == "borrowed" {
						query = "RETURN @loan"
						wantOpens, wantCloses = 0, 0
					}
					src := source.NewAnonymous(query)
					const missing = "application/x-missing"
					if boundary == "raw" {
						c, err := compiler.New(compiler.WithOptimizationLevel(level.raw))
						if err != nil {
							t.Fatal(err)
						}
						prog, err := c.Compile(ctx, src)
						if err != nil {
							t.Fatal(err)
						}
						machine, err := vm.New(prog)
						if err != nil {
							t.Fatal(err)
						}
						env, err := vm.NewEnvironment([]vm.EnvironmentOption{vm.WithFunctionsRegistrar(register), vm.WithParam("loan", p)})
						if err != nil {
							t.Fatal(err)
						}
						result, err := machine.Run(ctx, env)
						if err != nil {
							t.Fatal(err)
						}
						if err := machine.Close(); err != nil {
							t.Fatal(err)
						}
						if result.Root() != p || closes != 0 {
							t.Fatalf("invalid detached result: %v closes %d", result.Root(), closes)
						}
						if err := result.Close(); err != nil {
							t.Fatal(err)
						}
					} else {
						engine, err := ferret.New(ferret.WithOptimizationLevel(level.native), ferret.WithRuntimeParam("loan", p), ferret.WithFunctionsRegistrar(func(ns runtime.Namespace) { register(ns.Function()) }))
						if err != nil {
							t.Fatal(err)
						}
						defer engine.Close()
						if boundary == "debug" {
							plan, err := engine.CompileDebug(ctx, src)
							if err != nil {
								t.Fatal(err)
							}
							defer plan.Close()
							session, err := plan.NewDebugSession(ctx, ferret.WithOutputContentType(missing))
							if err != nil {
								t.Fatal(err)
							}
							defer session.Close()
							if _, err := session.Start(ctx); err != nil {
								t.Fatal(err)
							}
							event, err := session.Continue(ctx)
							if !errors.Is(err, encoding.ErrCodecNotFound) || event == nil || event.Reason != debugger.ReasonCompleted {
								t.Fatalf("completion %v %v", event, err)
							}
						} else {
							var out api.Output
							if boundary == "native" {
								out, err = engine.Run(ctx, src, ferret.WithOutputContentType(missing))
							} else {
								out, err = uapi.Wrap(engine, "test").Run(ctx, api.NewSource(src.Name(), src.Content()), api.WithOutputContentType(missing))
							}
							if err != nil {
								t.Fatal(err)
							}
							if data, err := out.Collect(ctx); !errors.Is(err, encoding.ErrCodecNotFound) || data != nil {
								t.Fatalf("collect %v %v", data, err)
							}
							if err := out.Close(); err != nil {
								t.Fatal(err)
							}
						}
					}
					if opens != wantOpens || closes != wantCloses {
						t.Fatalf("opens=%d closes=%d, want %d/%d", opens, closes, wantOpens, wantCloses)
					}
				})
			}
		}
	}
}

func TestDetachedResultsSurviveVMReuse(t *testing.T) {
	ctx := t.Context()
	c, err := compiler.New()
	if err != nil {
		t.Fatal(err)
	}
	prog, err := c.Compile(ctx, source.NewAnonymous("RETURN OPEN()"))
	if err != nil {
		t.Fatal(err)
	}
	machine, err := vm.New(prog)
	if err != nil {
		t.Fatal(err)
	}
	var releases [2]int
	var opens int
	env, err := vm.NewEnvironment([]vm.EnvironmentOption{vm.WithFunctionsRegistrar(func(f runtime.FunctionDefs) {
		f.A0().Add("OPEN", func(context.Context) (runtime.Value, error) {
			i := opens
			opens++
			return &terminalResource{Value: runtime.NewInt(i), release: func() error { releases[i]++; return nil }}, nil
		})
	})})
	if err != nil {
		t.Fatal(err)
	}
	first, err := machine.Run(ctx, env)
	if err != nil {
		t.Fatal(err)
	}
	second, err := machine.Run(ctx, env)
	if err != nil {
		t.Fatal(err)
	}
	if err := machine.Close(); err != nil {
		t.Fatal(err)
	}
	if opens != 2 || releases != [2]int{} || first.Root().String() != "0" || second.Root().String() != "1" {
		t.Fatalf("opens %d releases %v roots %v %v", opens, releases, first.Root(), second.Root())
	}
	if err := second.Close(); err != nil || releases != [2]int{0, 1} {
		t.Fatalf("second close %v releases %v", err, releases)
	}
	if err := first.Close(); err != nil || releases != [2]int{1, 1} {
		t.Fatalf("first close %v releases %v", err, releases)
	}
}
