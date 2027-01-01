package vm

import (
	"context"
	"errors"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/sdk"
)

func TestManagedRollbackDiagnostic(t *testing.T) {
	work, fault := errors.New("open failed"), errors.New("release failed")
	for _, tc := range []struct {
		primary  error
		rollback error
		name     string
		cancel   bool
		panicB   bool
	}{
		{runtime.ErrTimeout, fault, "timeout", false, false},
		{work, runtime.ErrTimeout, "rollback timeout", false, false},
		{runtime.ErrTimeout, fault, "panic", false, true},
		{context.Canceled, fault, "cancel", true, false},
	} {
		for _, level := range optimizationLevels {
			for name, policy := range map[string]PanicPolicy{"recover": PanicRecover, "propagate": PanicPropagate} {
				t.Run(tc.name+"/"+level.String()+"/"+name, func(t *testing.T) {
					var sdkErr error
					var trace string
					var reports int

					m := mustNewVM(t, mustCompileAt(t, level, "RETURN openx()"),
						WithResourceLimit(2), WithPanicPolicy(policy), WithCleanupReporter(func(error) { reports++ }))

					env := mustNewEnvironment(t, WithFunction("openx", func(ctx context.Context, _ ...runtime.Value) (runtime.Value, error) {
						requireManaged(t, sdk.Transfer(ctx, runtime.NewAcquisition(func() error {
							trace += "A"

							return fault
						})))

						req, cancel := context.WithCancelCause(ctx)
						defer cancel(nil)

						_, sdkErr = sdk.Acquire(req, func(context.Context) (int, func() error, error) {
							release := func() error {
								trace += "B"
								if tc.panicB {
									panic(tc.rollback)
								}

								return tc.rollback
							}

							if tc.cancel {
								cancel(runtime.ErrTimeout)

								return 1, release, nil
							}

							return 0, release, tc.primary
						})

						return runtime.None, sdkErr
					}))

					out, err := m.Run(t.Context(), env)
					requireManaged(t, m.Close())

					group, ok := err.(interface{ Unwrap() []error })
					if out != nil || trace != "BA" || reports != 0 || !ok || len(group.Unwrap()) != 2 || group.Unwrap()[1] != fault {
						t.Fatalf("out=%v trace=%s reports=%d err=%v", out, trace, reports, err)
					}

					diag, ok := group.Unwrap()[0].(*RuntimeError)
					if !ok || diag.Cause != sdkErr || diag.Message != tc.primary.Error() ||
						!errors.Is(diag, tc.primary) || !errors.Is(diag, tc.rollback) || !errors.Is(diag, runtime.ErrTimeout) {
						t.Fatalf("lost or misclassified SDK error: %v (SDK %v)", diag, sdkErr)
					}

					var p *runtime.CleanupPanic
					if tc.panicB && (!errors.As(diag, &p) || p.Payload != tc.rollback || len(p.Stack) == 0) {
						t.Fatalf("rollback panic: %+v", p)
					}
				})
			}
		}
	}
}

type nestedGetter struct {
	runtime.Value
	read func(context.Context)
}

func (g *nestedGetter) Get(ctx context.Context, _ runtime.Value) (runtime.Value, error) {
	g.read(ctx)

	return runtime.True, nil
}

func TestManagedNestedAccount(t *testing.T) {
	for _, level := range optimizationLevels {
		for name, policy := range map[string]PanicPolicy{"recover": PanicRecover, "propagate": PanicPropagate} {
			t.Run(level.String()+"/"+name, func(t *testing.T) {
				parent, end, err := sdk.Standalone(t.Context(), 1)
				requireManaged(t, err)
				defer end()
				var trace string
				var starts, inner, outer int
				attempt := func(ctx context.Context, want error) {
					_, err := sdk.Acquire(ctx, func(context.Context) (int, func() error, error) {
						starts++

						return 0, func() error { return nil }, nil
					})
					if !errors.Is(err, want) {
						t.Errorf("at %s: got %v, want %v", trace, err, want)
					}
				}

				obj := &nestedGetter{Value: runtime.String("obj"), read: func(ctx context.Context) {
					trace += "G"
					attempt(context.WithValue(ctx, struct{}{}, 1), sdk.ErrMissingAuthority)
				}}

				env := mustNewEnvironment(t, WithParam("obj", obj), WithFunction("fillx", func(ctx context.Context, _ ...runtime.Value) (runtime.Value, error) {
					trace += "F"
					requireManaged(t, sdk.Transfer(ctx, runtime.NewAcquisition(func() error {
						inner++

						return nil
					})))
					attempt(ctx, sdk.ErrResourceLimit)

					return runtime.True, nil
				}))

				m := mustNewVM(t, mustCompileAt(t, level, "RETURN [@obj.x, fillx(), @obj.y]"),
					WithResourceLimit(1), WithPanicPolicy(policy))
				defer m.Close()

				out, err := m.Run(parent, env)
				requireManaged(t, err)
				defer out.Close()
				requireManaged(t, sdk.Transfer(parent, runtime.NewAcquisition(func() error {
					outer++

					return nil
				})))

				requireManaged(t, end())
				if trace != "GFG" || starts != 0 || outer != 1 || inner != 0 || out.Root() == runtime.None {
					t.Fatalf("trace=%s starts=%d outer=%d inner=%d", trace, starts, outer, inner)
				}

				requireManaged(t, out.Close())
				if inner != 1 {
					t.Fatalf("inner releases=%d", inner)
				}
			})
		}
	}
}
