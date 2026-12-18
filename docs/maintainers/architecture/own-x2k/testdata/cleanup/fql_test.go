package cleanup

import (
	"errors"
	"slices"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/compiler"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/sdk"
	"github.com/MontFerret/ferret/v2/pkg/sdk/sdktest"
	"github.com/MontFerret/ferret/v2/pkg/source"
	"github.com/MontFerret/ferret/v2/pkg/vm"
)

func TestPrivateFailure(t *testing.T) {
	const retry = "RETURN STEP() ON ERROR RETRY 1 OR RETURN 9"
	const catch = "RETURN STEP() ON ERROR RETURN 9"

	// These are expectations about externally observable work, independent
	// of the host's implementation. Repeated releases return the same error.
	for _, tc := range []struct {
		name         string
		query        string
		policy       policy
		failFirst    bool
		wantValue    runtime.Int
		wantCalls    int
		wantReports  int
		wantDeferred int
	}{
		{"success", retry, promote, false, 9, 2, 0, 0},
		{"success", retry, delay, false, 7, 1, 0, 1},
		{"success", retry, join, false, 7, 1, 1, 0},
		{"success", retry, split, false, 7, 1, 1, 0},
		{"retry", retry, promote, true, 9, 2, 0, 0},
		{"retry", retry, delay, true, 7, 2, 0, 2},
		{"retry", retry, join, true, 7, 2, 2, 0},
		{"retry", retry, split, true, 7, 2, 2, 0},
		{"catch", catch, promote, true, 9, 1, 0, 0},
		{"catch", catch, delay, true, 9, 1, 0, 1},
		{"catch", catch, join, true, 9, 1, 1, 0},
		{"catch", catch, split, true, 9, 1, 1, 0},
	} {
		t.Run(tc.name+"/"+string(tc.policy), func(t *testing.T) {
			m := machine(t, compiler.Full, tc.query)
			work, release := errors.New("work"), errors.New("private")
			var calls, attempts int
			var reports []error
			r := route{policy: tc.policy, report: func(err error) {
				reports = append(reports, err)
			}}
			step := func(runtime.CallContext, ...runtime.Value) (runtime.Value, error) {
				if tc.wantReports > 0 && len(reports) != calls {
					t.Fatal("diagnostic arrived after the next attempt")
				}

				calls++
				h := runtime.NewAcquisition(func() error {
					attempts++

					return release
				})

				var primary error
				if tc.failFirst && calls == 1 {
					primary = work
				}

				return runtime.Int(7), r.private(primary, h.Close())
			}

			result, err := m.Run(t.Context(), environment(t, vm.WithFunction("STEP", step)))
			if err != nil || result == nil {
				t.Fatalf("run = %v, %v", result, err)
			}

			root := result.Root()
			pending := len(r.pending)
			closed := r.close(result.Close())
			check(t, r.close(result.Close()))
			check(t, m.Close())

			if root != tc.wantValue || calls != tc.wantCalls || attempts != calls ||
				pending != tc.wantDeferred || len(reports) != tc.wantReports {
				t.Fatalf("root=%v calls=%d releases=%d pending=%d reports=%v", root, calls, attempts, pending, reports)
			}

			if !slices.Equal(reports, slices.Repeat([]error{release}, tc.wantReports)) {
				t.Fatalf("reported wrong fault: %v", reports)
			}

			assertOrder(t, closed, slices.Repeat([]error{release}, tc.wantDeferred)...)
			t.Logf("value=%v calls=%d attempts=%d reports=%d atClose=%d", root, calls, attempts, len(reports), pending)
		})
	}
}

// Use the same tail-call shape as X2j. First observe P's real legacy drain.
// Then give the release to P's isolated SDK owner so each alternative can
// receive its error without changing the VM. The VM sees only an opaque loan.
func TestRawFailure(t *testing.T) {
	const query = "FUNC finalj(x) { RETURN FAILJ(x) }\n" +
		"FUNC forwardj() { LET x = MAKEJ() RETURN finalj(x) }\nRETURN forwardj()"

	for _, level := range []compiler.OptimizationLevel{compiler.None, compiler.Basic, compiler.Full} {
		for _, p := range []policy{"P", promote, delay, join, split} {
			t.Run(level.String()+"/"+string(p), func(t *testing.T) {
				m := machine(t, level, query)
				owner := sdktest.NewManagedScope(t, 1)
				work, release := errors.New("callee"), errors.New("release")
				var opened *file
				var view runtime.Value
				var reads int
				var reports []error
				r := route{policy: p, report: func(err error) { reports = append(reports, err) }}
				env := environment(t,
					vm.WithFunction("MAKEJ", func(parent runtime.CallContext, _ ...runtime.Value) (runtime.Value, error) {
						if p == "P" {
							opened = newFile(release)
							view = opened

							return view, nil
						}

						return owner.Invoke(parent, func(c runtime.CallContext) (runtime.Value, error) {
							_, err := sdk.AcquireHost(c, func() (*file, error) {
								opened = newFile(release)

								return opened, nil
							})
							if err != nil {
								return runtime.None, err
							}

							view = &struct{ runtime.Value }{opened}

							return view, nil
						})
					}),
					vm.WithFunction("FAILJ", func(_ runtime.CallContext, args ...runtime.Value) (runtime.Value, error) {
						if len(args) != 1 || args[0] != view || string(opened.body) != "live" {
							t.Fatal("last read failed")
						}

						reads++

						return runtime.None, work
					}),
				)

				result, err := m.Run(t.Context(), env)
				if result != nil || !errors.Is(err, work) || errors.Is(err, release) || reads != 1 {
					t.Fatalf("result=%v err=%v reads=%d", result, err, reads)
				}

				primary := err
				if p == "P" {
					if opened.attempts != 1 || len(opened.body) != 0 {
						t.Fatal("legacy drain did not finish before Run returned")
					}
				} else {
					if opened.attempts != 0 {
						t.Fatal("VM closed the host's private backing")
					}

					err = r.failure(primary, owner.Close())
					check(t, owner.Close())
				}

				check(t, m.Close())
				check(t, m.Close())
				if opened.attempts != 1 || len(opened.body) != 0 || !errors.Is(err, work) {
					t.Fatalf("attempts=%d live=%t err=%v", opened.attempts, len(opened.body) != 0, err)
				}

				switch p {
				case "P", split:
					if err != primary || errors.Is(err, release) {
						t.Fatalf("primary replaced: %v", err)
					}
				default:
					assertOrder(t, err, primary, release)
				}

				wantReports := 0
				if p == split {
					wantReports = 1
				}

				if len(reports) != wantReports {
					t.Fatalf("reports=%v want count=%d", reports, wantReports)
				}

				if p == split {
					assertOrder(t, reports[0], release)
				}

				t.Logf("liveRead=%d attempts=%d primary=%t joinedRelease=%t reports=%d", reads, opened.attempts, errors.Is(err, work), errors.Is(err, release), len(reports))
			})
		}
	}
}

func machine(t *testing.T, level compiler.OptimizationLevel, query string, opts ...vm.Option) *vm.VM {
	t.Helper()
	c, err := compiler.New(compiler.WithOptimizationLevel(level))
	check(t, err)
	program, err := c.Compile(t.Context(), source.NewAnonymous(query))
	check(t, err)
	m, err := vm.NewWith(program, opts...)
	check(t, err)
	t.Cleanup(func() { check(t, m.Close()) })

	return m
}

func environment(t *testing.T, options ...vm.EnvironmentOption) *vm.Environment {
	t.Helper()
	env, err := vm.NewEnvironment(options)
	check(t, err)

	return env
}

func check(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// Only flatten aggregates. A VM diagnostic or cleanup panic is one occurrence.
func assertOrder(t *testing.T, got error, want ...error) {
	t.Helper()
	var leaves []error
	var visit func(error)
	visit = func(err error) {
		if many, ok := err.(interface{ Unwrap() []error }); ok {
			for _, child := range many.Unwrap() {
				visit(child)
			}
		} else if err != nil {
			leaves = append(leaves, err)
		}
	}

	visit(got)
	if !slices.Equal(leaves, want) {
		t.Fatalf("occurrences=%v want=%v", leaves, want)
	}

	for _, cause := range want {
		if !errors.Is(got, cause) {
			t.Fatalf("missing cause %v in %v", cause, got)
		}
	}
}
