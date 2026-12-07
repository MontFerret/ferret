package vm

import (
	"context"
	"errors"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

// Singular WAITFOR (#1136): the stream value and the reading cursor the VM
// derives from it share one release, so the subscription closes exactly once
// on every exit and the result's close reports no duplicate failure.
func TestWaitForSubscriptionClosesOnce(t *testing.T) {
	fault := errors.New("subscription read failed")
	for _, level := range optimizationLevels {
		t.Run(level.String(), func(t *testing.T) {
			for _, tc := range []struct {
				name    string
				query   string
				source  func(cancel context.CancelFunc) *strictObservable
				check   func(t *testing.T, root runtime.Value, err error)
				options []Option
			}{
				{
					name:  "match",
					query: `RETURN WAITFOR EVENT "tick" IN @src`,
					source: func(context.CancelFunc) *strictObservable {
						return newStrictObservable(runtime.NewValueMessage(runtime.Int(5)))
					},
					check: func(t *testing.T, root runtime.Value, err error) {
						if err != nil || root != runtime.Int(5) {
							t.Fatalf("run = %v, %v", root, err)
						}
					},
				},
				{
					name:   "exhaustion",
					query:  `RETURN WAITFOR EVENT "tick" IN @src`,
					source: func(context.CancelFunc) *strictObservable { return newStrictObservable() },
					check: func(t *testing.T, root runtime.Value, err error) {
						if err != nil || root != runtime.None {
							t.Fatalf("run = %v, %v", root, err)
						}
					},
				},
				{
					name:   "timeout with handler",
					query:  `RETURN WAITFOR EVENT "tick" IN @src TIMEOUT 20ms ON TIMEOUT RETURN "timeout"`,
					source: func(context.CancelFunc) *strictObservable { return newOpenStrictObservable(nil) },
					check: func(t *testing.T, root runtime.Value, err error) {
						if err != nil || root != runtime.String("timeout") {
							t.Fatalf("run = %v, %v", root, err)
						}
					},
				},
				{
					name:   "failing timeout",
					query:  `RETURN WAITFOR EVENT "tick" IN @src TIMEOUT 20ms`,
					source: func(context.CancelFunc) *strictObservable { return newOpenStrictObservable(nil) },
					check: func(t *testing.T, root runtime.Value, err error) {
						if root != nil || !errors.Is(err, runtime.ErrTimeout) {
							t.Fatalf("run = %v, %v", root, err)
						}
					},
				},
				{
					name:   "read error",
					query:  `RETURN WAITFOR EVENT "tick" IN @src`,
					source: func(context.CancelFunc) *strictObservable { return newStrictObservable(runtime.NewErrorMessage(fault)) },
					check: func(t *testing.T, root runtime.Value, err error) {
						if root != nil || !errors.Is(err, fault) {
							t.Fatalf("run = %v, %v", root, err)
						}
					},
				},
				{
					name:  "cancellation",
					query: `RETURN WAITFOR EVENT "tick" IN @src`,
					source: func(cancel context.CancelFunc) *strictObservable {
						var source *strictObservable
						source = newOpenStrictObservable(func(ctx context.Context) {
							// The host observes cancellation by ending its stream.
							cancel()
							go func() {
								<-ctx.Done()
								close(source.stream.events)
							}()
						})

						return source
					},
					check: func(t *testing.T, root runtime.Value, err error) {
						if root != nil || !errors.Is(err, context.Canceled) {
							t.Fatalf("run = %v, %v", root, err)
						}
					},
				},
				{
					name:   "recovered read panic",
					query:  `RETURN WAITFOR EVENT "tick" IN @src`,
					source: func(context.CancelFunc) *strictObservable { return newStrictObservable(panicMessage{}) },
					check: func(t *testing.T, root runtime.Value, err error) {
						if root != nil || err == nil {
							t.Fatalf("run = %v, %v; want a recovered fault", root, err)
						}
					},
				},
				{
					name:    "propagated read panic",
					query:   `RETURN WAITFOR EVENT "tick" IN @src`,
					source:  func(context.CancelFunc) *strictObservable { return newStrictObservable(panicMessage{}) },
					options: []Option{WithPanicPolicy(PanicPropagate)},
					check: func(t *testing.T, root runtime.Value, err error) {
						if root != nil || !errors.Is(err, errPanicMessage) {
							t.Fatalf("run = %v, %v; want the original panic payload", root, err)
						}
					},
				},
			} {
				t.Run(tc.name, func(t *testing.T) {
					ctx, cancel := context.WithCancel(t.Context())
					defer cancel()
					source := tc.source(cancel)
					instance := mustNewVM(t, mustCompileAt(t, level, tc.query), tc.options...)
					var root runtime.Value
					var result *Result
					err := func() (err error) {
						defer func() {
							if recovered := recover(); recovered != nil {
								err, _ = recovered.(error)
								if err == nil {
									t.Fatalf("unexpected panic payload %v", recovered)
								}
							}
						}()
						result, err = instance.Run(ctx, mustNewEnvironment(t, WithParam("src", source)))
						if result != nil {
							root = result.Root()
						}

						return err
					}()
					tc.check(t, root, err)

					if source.subscriptions != 1 || source.stream.closeCount() != 1 {
						t.Fatalf("after run: subscriptions = %d, closes = %d; want exactly one release", source.subscriptions, source.stream.closeCount())
					}

					if result != nil {
						if err := result.Close(); err != nil {
							t.Fatalf("result close reported a duplicate release: %v", err)
						}
					}

					if err := instance.Close(); err != nil {
						t.Fatal(err)
					}

					if source.stream.closeCount() != 1 {
						t.Fatalf("after teardown: closes = %d", source.stream.closeCount())
					}
				})
			}
		})
	}
}
