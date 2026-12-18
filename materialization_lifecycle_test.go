package ferret_test

import (
	"errors"
	"testing"

	"github.com/MontFerret/ferret/v2"
	"github.com/MontFerret/ferret/v2/pkg/debugger"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/source"
)

type terminalResource struct {
	runtime.Value
	marshal func() ([]byte, error)
	release func() error
}

func (r *terminalResource) ResourceID() uint64           { return 1 }
func (r *terminalResource) MarshalJSON() ([]byte, error) { return r.marshal() }
func (r *terminalResource) Close() error                 { return r.release() }

func TestDetachedTerminalCleanup(t *testing.T) {
	for _, boundary := range []string{"native", "debug"} {
		for _, outcome := range []string{"success", "error", "panic"} {
			for _, cleanup := range []string{"success", "error", "panic"} {
				t.Run(boundary+"/"+outcome+"/"+cleanup, func(t *testing.T) {
					ctx := t.Context()
					primary, secondary := errors.New("marshal"), errors.New("release")
					var opens, reads, closes int
					var reported []error
					engine, err := ferret.New(ferret.WithCleanupErrorReporter(func(err error) {
						reported = append(reported, err)
					}), ferret.WithFunctionsRegistrar(func(ns runtime.Namespace) {
						ns.Function().A0().Add("OPEN", func(runtime.CallContext) (runtime.Value, error) {
							opens++
							return &terminalResource{runtime.String("open"), func() ([]byte, error) {
								reads++
								if closes != 0 {
									t.Fatal("read after release")
								}
								switch outcome {
								case "panic":
									panic(primary)
								case "error":
									return nil, primary
								}
								return []byte("42"), nil
							}, func() error {
								closes++
								switch cleanup {
								case "error":
									return secondary
								case "panic":
									panic(secondary)
								}
								return nil
							}}, nil
						})
					}))
					if err != nil {
						t.Fatal(err)
					}
					t.Cleanup(func() {
						if err := engine.Close(); err != nil {
							t.Error(err)
						}
					})
					plan, err := engine.CompileDebug(ctx, source.NewAnonymous("RETURN OPEN()"))
					if err != nil {
						t.Fatal(err)
					}
					t.Cleanup(func() {
						if err := plan.Close(); err != nil {
							t.Error(err)
						}
					})
					var run func() error
					if boundary == "debug" {
						s, err := plan.NewDebugSession(ctx)
						if err != nil {
							t.Fatal(err)
						}
						t.Cleanup(func() {
							if err := s.Close(); err != nil {
								t.Error(err)
							}
						})
						if event, err := s.Start(ctx); err != nil || event.Reason != debugger.ReasonEntry {
							t.Fatalf("entry %v %v", event, err)
						}
						run = func() error {
							event, err := s.Continue(ctx)
							if event == nil || event.Reason != debugger.ReasonCompleted {
								t.Fatalf("completion %v %v", event, err)
							}
							return err
						}
					} else {
						s, err := plan.NewSession(ctx)
						if err != nil {
							t.Fatal(err)
						}
						t.Cleanup(func() {
							if err := s.Close(); err != nil {
								t.Error(err)
							}
						})
						run = func() error {
							out, err := s.Run(ctx)
							if err != nil {
								t.Fatal(err)
							}
							_, err = out.Collect(ctx)
							closeErr := out.Close()
							if errors.Is(closeErr, secondary) != (cleanup != "success") || errors.Is(closeErr, primary) {
								t.Fatalf("output close %v", closeErr)
							}
							return err
						}
					}
					var caught any
					func() { defer func() { caught = recover() }(); err = run() }()
					if opens != 1 || reads != 1 || closes != 1 {
						t.Fatalf("before session close: opens=%d reads=%d closes=%d", opens, reads, closes)
					}
					if outcome == "panic" {
						if caught != primary {
							t.Fatalf("propagated %v", caught)
						}
						// The panic leaves no error result, so the release
						// failure of the guard that closed the result goes
						// to the cleanup reporter, once.
						if cleanup == "success" {
							if len(reported) != 0 {
								t.Fatalf("reported %v without a cleanup failure", reported)
							}
							return
						}
						if len(reported) != 1 || !errors.Is(reported[0], secondary) {
							t.Fatalf("reported %v, want the release failure once", reported)
						}
						var fault *runtime.CleanupPanic
						if errors.As(reported[0], &fault) != (cleanup == "panic") {
							t.Fatalf("reported %v for cleanup %s", reported[0], cleanup)
						}
						return
					}
					// A failure that has an error result is not reported too.
					if len(reported) != 0 {
						t.Fatalf("returned failure was also reported: %v", reported)
					}
					if caught != nil || errors.Is(err, primary) != (outcome == "error") || errors.Is(err, secondary) != (cleanup != "success") {
						t.Fatalf("err=%v panic=%v", err, caught)
					}
					if outcome == "success" && cleanup == "success" && err != nil {
						t.Fatal(err)
					}
					if cleanup == "panic" {
						var fault *runtime.CleanupPanic
						if !errors.As(err, &fault) || len(fault.Stack) == 0 || fault.Payload != secondary {
							t.Fatalf("cleanup fault %v", err)
						}
					}
				})
			}
		}
	}
}
