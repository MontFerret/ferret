package vm

import (
	"context"
	"errors"
	goruntime "runtime"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/MontFerret/ferret/v2/pkg/compiler"
	"github.com/MontFerret/ferret/v2/pkg/internal/ownership"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

func TestManagedWaitCommitOrder(t *testing.T) {
	for _, path := range []string{"failure", "caught", "panic"} {
		t.Run(path, func(t *testing.T) {
			traversalModes(t, func(t *testing.T, level compiler.OptimizationLevel, policy PanicPolicy) {
				checkWaitCommitOrder(t, level, policy, path)
			})
		})
	}
}

// A fail-fast setup can race the caller canceling with its own cause.
// A declaration returning after the abort cannot start a factory. A late
// factory result, by contrast, must be rolled back with its charge intact.
func TestManagedWaitSetupCancellation(t *testing.T) {
	for _, path := range []string{"sibling", "caller after sibling"} {
		t.Run(path, func(t *testing.T) {
			traversalModes(t, func(t *testing.T, level compiler.OptimizationLevel, policy PanicPolicy) {
				ctx, cancel := context.WithCancelCause(t.Context())
				defer cancel(nil)
				work, cause, release := errors.New("setup"), errors.New("caller"), errors.New("rollback")
				running, declaring, declared := make(chan struct{}), make(chan struct{}), make(chan struct{})
				var saved context.Context
				var starts, closes int
				var probe slotProbe
				a := &waitDeclaration{runtime.String("a"), func(ctx context.Context) (runtime.StreamGrant, error) {
					return runtime.FreshStream(func(ctx context.Context) (runtime.Stream, error) {
						close(running)
						<-ctx.Done()
						if path != "sibling" {
							cancel(cause)
						}

						return &waitCanonical{ManagedResource: runtime.NewAcquisition(func() error {
							closes++
							select {
							case <-declared:
							default:
								t.Error("rollback before peer declaration returned")
							}

							if path == "sibling" && !errors.Is(probe.acquire(saved), runtime.ErrAcquisitionLimit) {
								t.Error("refunded before rollback returned")
							}

							return release
						})}, nil
					}), nil
				}}
				b := &waitDeclaration{runtime.String("b"), func(ctx context.Context) (runtime.StreamGrant, error) {
					for _, gate := range []chan struct{}{running, declaring} {
						select {
						case <-gate:
						case <-ctx.Done():
							return runtime.StreamGrant{}, ctx.Err()
						}
					}

					return runtime.StreamGrant{}, work
				}}
				c := &waitDeclaration{runtime.String("c"), func(ctx context.Context) (runtime.StreamGrant, error) {
					close(declaring)
					defer close(declared)
					<-ctx.Done()

					return runtime.FreshStream(func(context.Context) (runtime.Stream, error) {
						starts++

						return nil, errors.New("unexpected start")
					}), nil
				}}
				const query = "RETURN WAITFOR EVENT ANY { 'a' IN srcx() 'b' IN @b 'c' IN @c }"
				m := mustNewVM(t, mustCompileAt(t, level, query), WithResourceLimit(1), WithPanicPolicy(policy),
					WithCleanupReporter(func(err error) { t.Errorf("unexpected report: %v", err) }))
				env := mustNewEnvironment(t, WithParam("b", b), WithParam("c", c),
					WithFunction("srcx", func(ctx context.Context, _ ...runtime.Value) (runtime.Value, error) {
						saved = ctx

						return a, nil
					}))
				out, payload, err := runWithin(t, ctx, m, env)
				requireManaged(t, m.Close())
				want := []error{work, release}
				if path != "sibling" {
					want = []error{work, context.Canceled, cause, release}
				}

				if out != nil || payload != nil || starts != 0 || closes != 1 || probe.starts != 0 ||
					!slices.Equal(traversalCauses(err), want) {
					t.Fatalf("out=%v panic=%v starts=%d closes=%d probe=%d causes=%v want=%v", out, payload, starts, closes, probe.starts, traversalCauses(err), want)
				}
			})
		})
	}
}

func TestManagedWaitSingleCallerCause(t *testing.T) {
	traversalModes(t, func(t *testing.T, level compiler.OptimizationLevel, policy PanicPolicy) {
		ctx, cancel := context.WithCancelCause(t.Context())
		defer cancel(nil)
		cause := errors.New("caller")
		a := &streamGroupSetupObservable{subscribeFn: func(ctx context.Context) (runtime.Stream, error) {
			cancel(cause)

			return nil, context.Cause(ctx)
		}}
		const query = "RETURN WAITFOR EVENT 'a' IN @a"
		m := mustNewVM(t, mustCompileAt(t, level, query), WithResourceLimit(1), WithPanicPolicy(policy))
		out, err := m.Run(ctx, mustNewEnvironment(t, WithParam("a", a)))
		requireManaged(t, m.Close())
		if out != nil || !slices.Equal(traversalCauses(err), []error{cause, context.Canceled}) {
			t.Fatalf("out=%v causes=%v", out, traversalCauses(err))
		}
	})
}

// A provider can return the distinct caller cause directly. Supply the
// missing sentinel once and keep an independent occurrence from rollback.
func TestManagedWaitCallerCause(t *testing.T) {
	traversalModes(t, func(t *testing.T, level compiler.OptimizationLevel, policy PanicPolicy) {
		ctx, cancel := context.WithCancelCause(t.Context())
		defer cancel(nil)
		cause := errors.New("caller")
		entered := make(chan struct{})
		a := &streamGroupSetupObservable{subscribeFn: func(ctx context.Context) (runtime.Stream, error) {
			select {
			case <-entered:
				cancel(cause)
			case <-ctx.Done():
			}

			return nil, context.Cause(ctx)
		}}
		var closes int
		b := &streamGroupSetupObservable{subscribeFn: func(ctx context.Context) (runtime.Stream, error) {
			close(entered)
			<-ctx.Done()

			return &waitCanonical{ManagedResource: runtime.NewAcquisition(func() error {
				closes++

				return cause
			})}, nil
		}}

		const query = "RETURN WAITFOR EVENT ANY { 'a' IN @a 'b' IN @b }"
		m := mustNewVM(t, mustCompileAt(t, level, query), WithResourceLimit(2), WithPanicPolicy(policy),
			WithCleanupReporter(func(err error) { t.Errorf("duplicate report: %v", err) }))
		out, payload, err := runWithin(t, ctx, m, mustNewEnvironment(t, WithParam("a", a), WithParam("b", b)))
		requireManaged(t, m.Close())
		if out != nil || payload != nil || closes != 1 || !slices.Equal(traversalCauses(err), []error{cause, context.Canceled, cause}) {
			t.Fatalf("out=%v panic=%v closes=%d causes=%v", out, payload, closes, traversalCauses(err))
		}
	})
}

// Every provider owns its returned error. The coordinator adds only the
// missing part of caller cancellation, even when several arms echo it.
func TestManagedWaitProviderCancellation(t *testing.T) {
	cause := errors.New("caller")
	first, second := errors.New("first"), errors.New("second")
	for _, tc := range []struct {
		name string
		fail func(context.Context, error) error
		want []error
	}{
		{"cause", func(c context.Context, _ error) error { return context.Cause(c) },
			[]error{cause, cause, context.Canceled}},
		{"sentinel", func(c context.Context, _ error) error { return c.Err() },
			[]error{context.Canceled, context.Canceled, cause}},
		{"joined", func(c context.Context, err error) error { return errors.Join(err, c.Err()) },
			[]error{first, context.Canceled, second, context.Canceled, cause}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			traversalModes(t, func(t *testing.T, level compiler.OptimizationLevel, policy PanicPolicy) {
				ctx, cancel := context.WithCancelCause(t.Context())
				defer cancel(nil)
				var started atomic.Int32
				arm := func(fault error) *waitDeclaration {
					return &waitDeclaration{runtime.String("arm"), func(context.Context) (runtime.StreamGrant, error) {
						return runtime.FreshStream(func(c context.Context) (runtime.Stream, error) {
							if started.Add(1) == 2 {
								cancel(cause)
							}

							<-c.Done()

							return nil, tc.fail(c, fault)
						}), nil
					}}
				}
				const query = "RETURN WAITFOR EVENT ANY { 'a' IN @a 'b' IN @b } ON ERROR RETURN 9"
				m := mustNewVM(t, mustCompileAt(t, level, query), WithResourceLimit(2), WithPanicPolicy(policy))
				env := mustNewEnvironment(t, WithParam("a", arm(first)), WithParam("b", arm(second)))
				out, payload, err := runWithin(t, ctx, m, env)
				requireManaged(t, m.Close())
				if out != nil || payload != nil || !slices.Equal(traversalCauses(err), tc.want) {
					t.Fatalf("out=%v panic=%v causes=%v, want %v", out, payload, traversalCauses(err), tc.want)
				}
			})
		})
	}
}

// A full, unrelated account can never take a producer's handle. An offer
// changes from ErrLimit to ErrOwned only at the real ownership transfer.
// Returning from the factory, or even its last accessor, is not a barrier.
func observeWaitCommit(ctx context.Context, full ownership.Permit, handle runtime.ManagedResource) error {
	for ctx.Err() == nil {
		err := full.Adopt(handle)
		switch err {
		case runtime.ErrAcquisitionOwned:
			return nil
		case runtime.ErrAcquisitionLimit:
			goruntime.Gosched()
		default:
			return errors.New("unexpected disposition while observing stream transfer")
		}
	}

	return ctx.Err()
}

func checkWaitCommitOrder(t *testing.T, level compiler.OptimizationLevel, policy PanicPolicy, path string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	observer, err := ownership.NewExecution(1)
	requireManaged(t, err)
	full := observer.Permit()
	requireManaged(t, full.Adopt(runtime.NewAcquisition(func() error { return nil })))

	work, repeated, panicked := errors.New("setup"), errors.New("close"), errors.New("release panic")
	var (
		running  atomic.Int32
		starts   atomic.Int32
		releases []string
		reports  []error
	)
	stream := func(name string, fault error) *waitCanonical {
		return &waitCanonical{ManagedResource: runtime.NewAcquisition(func() error {
			if running.Load() != 0 {
				t.Error("released before all setup callbacks returned")
			}

			releases = append(releases, name)
			if name == "c" {
				panic(panicked)
			}

			return fault
		})}
	}
	a, b, c := stream("a", repeated), stream("b", repeated), stream("c", nil)
	e := stream("e", context.Canceled)
	entered := make(chan struct{})
	arm := func(name string, after, result *waitCanonical) EnvironmentOption {
		return WithParam(name, &streamGroupSetupObservable{subscribeFn: func(ctx context.Context) (runtime.Stream, error) {
			starts.Add(1)
			running.Add(1)
			defer running.Add(-1)

			if after != nil {
				if err := observeWaitCommit(ctx, full, after); err != nil {
					return nil, err
				}
			}

			switch name {
			case "d":
				select {
				case <-entered:
				case <-ctx.Done():
					return nil, ctx.Err()
				}

				if path == "panic" {
					panic(work)
				}

				return nil, work
			case "e":
				close(entered)
				<-ctx.Done()
			}

			return result, nil
		}})
	}

	query := "RETURN WAITFOR EVENT ANY { 'a' IN @a 'b' IN @b 'c' IN @c 'd' IN @d 'e' IN @e } TRIGGER (emitx())"
	if path == "caught" {
		query += " ON ERROR RETURN 9"
	}
	m := mustNewVM(t, mustCompileAt(t, level, query), WithResourceLimit(5), WithPanicPolicy(policy),
		WithCleanupReporter(func(err error) { reports = append(reports, err) }))
	env := mustNewEnvironment(t, arm("a", b, a), arm("b", nil, b), arm("c", a, c), arm("d", c, nil), arm("e", nil, e),
		WithFunction("emitx", func(context.Context, ...runtime.Value) (runtime.Value, error) {
			t.Error("trigger ran after a failed setup")

			return runtime.None, nil
		}))
	out, payload, err := runWithin(t, ctx, m, env)
	requireManaged(t, m.Close())
	requireManaged(t, observer.Drain())
	if starts.Load() != 5 || running.Load() != 0 || !slices.Equal(releases, []string{"e", "c", "a", "b"}) {
		t.Fatalf("starts=%d running=%d releases=%v", starts.Load(), running.Load(), releases)
	}

	want := []error{context.Canceled, panicked, repeated, repeated}
	var assigned error
	switch {
	case path == "caught":
		requireManaged(t, err)
		if payload != nil || out == nil || out.Root() != runtime.Int(9) || len(reports) != 1 {
			t.Fatalf("out=%v panic=%v reports=%v", out, payload, reports)
		}

		requireManaged(t, out.Close())
		assigned = reports[0]
	case path == "panic" && policy == PanicPropagate:
		if payload != work || out != nil || err != nil || len(reports) != 1 {
			t.Fatalf("out=%v err=%v panic=%v reports=%v", out, err, payload, reports)
		}

		assigned = reports[0]
	default:
		var diag *RuntimeError
		if out != nil || payload != nil || len(reports) != 0 || !errors.As(err, &diag) || len(diag.Spans) == 0 {
			t.Fatalf("out=%v err=%v panic=%v reports=%v", out, err, payload, reports)
		}

		if path != "panic" && diag.Message != work.Error() {
			t.Fatalf("setup diagnostic = %s", diag.Message)
		}

		assigned = err
		want = append([]error{work}, want...)
	}

	var release *runtime.CleanupPanic
	if !errors.As(assigned, &release) || release.Payload != panicked || len(release.Stack) == 0 ||
		!slices.Equal(traversalCauses(assigned), want) {
		t.Fatalf("got %v, want %v with structured release panic", traversalCauses(assigned), want)
	}
}
