package vm

import (
	"context"
	"errors"
	"slices"
	"testing"
	"testing/synctest"

	"github.com/MontFerret/ferret/v2/pkg/compiler"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/sdk"
)

func requireManaged(t testing.TB, err error) {
	t.Helper()

	if err != nil {
		t.Fatal(err)
	}
}

func TestManagedTerminalTailCall(t *testing.T) {
	const query = "FUNC leaf(v) => stopx(v) FUNC forward() { LET x = openx() RETURN leaf(x) } RETURN forward()"
	for _, level := range optimizationLevels {
		t.Run(level.String(), func(t *testing.T) {
			work, repeated, middle := errors.New("work"), errors.New("same"), errors.New("middle")
			reports := 0
			m := mustNewVM(t, mustCompileAt(t, level, query), WithResourceLimit(3),
				WithCleanupReporter(func(error) { reports++ }))
			assertTailCallCandidate(t, m, level, "forward", "leaf", true)
			var live [3][]byte
			var attempts [3]int
			var trace []int
			env := mustNewEnvironment(t, WithFunction("openx", func(ctx context.Context, _ ...runtime.Value) (runtime.Value, error) {
				for index, fault := range []error{repeated, middle, repeated} {
					_, err := sdk.Acquire(ctx, func(context.Context) (int, func() error, error) {
						live[index] = []byte("open")

						return index, func() error {
							attempts[index]++
							live[index] = nil
							trace = append(trace, index)

							return fault
						}, nil
					})
					requireManaged(t, err)
				}

				return sdk.NewHostValue(&live[0]), nil
			}), WithFunction("stopx", func(_ context.Context, args ...runtime.Value) (runtime.Value, error) {
				if string(*args[0].(*sdk.HostValue[*[]byte]).Target()) != "open" || len(trace) != 0 {
					t.Fatal("published backing died before the tail callee read it")
				}

				return nil, work
			}))

			out, err := m.Run(t.Context(), env)
			group, ok := err.(interface{ Unwrap() []error })
			if out != nil || !ok || len(group.Unwrap()) != 4 || !errors.Is(group.Unwrap()[0], work) ||
				!slices.Equal(group.Unwrap()[1:], []error{repeated, middle, repeated}) {
				t.Fatalf("terminal result=%v err=%v", out, err)
			}
			requireManaged(t, m.Close())
			requireManaged(t, m.Close())
			if reports != 0 || !slices.Equal(trace, []int{2, 1, 0}) || attempts != [3]int{1, 1, 1} {
				t.Fatalf("reports=%d trace=%v attempts=%v", reports, trace, attempts)
			}
			for _, data := range live {
				if data != nil {
					t.Fatal("release did not clear backing")
				}
			}
		})
	}
}

func TestManagedWorkPanic(t *testing.T) {
	work, a, b := errors.New("work"), errors.New("a"), errors.New("b")
	for _, tc := range []struct {
		name          string
		policy        PanicPolicy
		clean         bool
		panickingSink bool
	}{
		{name: "recover", policy: PanicRecover},
		{name: "propagate", policy: PanicPropagate},
		{name: "successful cleanup", policy: PanicPropagate, clean: true},
		{name: "panicking sink", policy: PanicPropagate, panickingSink: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var trace string
			var reports []error
			m := mustNewVM(t, mustCompileAt(t, compiler.Full, "RETURN faultx()"), WithResourceLimit(2),
				WithPanicPolicy(tc.policy), WithCleanupReporter(func(err error) {
					if trace != "ba" {
						t.Error("reported before completing the drain")
					}
					reports = append(reports, err)
					if tc.panickingSink {
						panic("reporter failed")
					}
				}))
			env := mustNewEnvironment(t, WithFunction("faultx", func(ctx context.Context, _ ...runtime.Value) (runtime.Value, error) {
				for _, fault := range []error{a, b} {
					requireManaged(t, sdk.Transfer(ctx, runtime.NewAcquisition(func() error {
						trace += fault.Error()
						if tc.clean {
							return nil
						}
						if fault == b {
							panic(b)
						}

						return a
					})))
				}
				panic(work)
			}))
			var out *Result
			var caught any
			var err error
			func() {
				defer func() { caught = recover() }()
				out, err = m.Run(t.Context(), env)
			}()
			requireManaged(t, m.Close())
			requireManaged(t, m.Close())
			if out != nil || trace != "ba" {
				t.Fatalf("out=%v trace=%q", out, trace)
			}
			if tc.policy == PanicPropagate {
				if caught != work || err != nil {
					t.Fatalf("lost work panic: %v, %v", caught, err)
				}
				if tc.clean {
					if len(reports) != 0 {
						t.Fatal("reported a successful drain")
					}
					return
				}
				if len(reports) != 1 || errors.Is(reports[0], work) {
					t.Fatalf("unexpected secondary reports: %v", reports)
				}
				err = reports[0]
			} else if caught != nil || len(reports) != 0 || !errors.Is(err, work) {
				t.Fatalf("caught=%v err=%v reports=%v", caught, err, reports)
			}

			parts := err.(interface{ Unwrap() []error }).Unwrap()
			if tc.policy == PanicRecover {
				if len(parts) != 3 || !errors.Is(parts[0], work) {
					t.Fatalf("missing primary: %v", parts)
				}
				parts = parts[1:]
			}
			var fault *runtime.CleanupPanic
			if len(parts) != 2 || parts[1] != a || !errors.Is(parts[0], b) || !errors.As(parts[0], &fault) ||
				fault.Payload != b || len(fault.Stack) == 0 {
				t.Fatalf("cleanup lost payload, stack, order or identity: %v", parts)
			}
		})
	}
}

func TestManagedPrivateRecovery(t *testing.T) {
	const retry = "RETURN stepx() ON ERROR RETRY 1 OR RETURN 9"
	for _, tc := range []struct {
		name, query string
		calls       int
		want        runtime.Int
		failFirst   bool
	}{
		{"success", retry, 1, 7, false},
		{"retry", retry, 2, 7, true},
		{"caught", "RETURN stepx() ON ERROR RETURN 9", 1, 9, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls, releases, reports int
			var previous context.Context
			fault := errors.New("private release")
			m := mustNewVM(t, mustCompileAt(t, compiler.Full, tc.query), WithResourceLimit(1),
				WithCleanupReporter(func(err error) {
					reports++
					if err != fault || reports != releases || reports != calls {
						t.Error("misrouted or delayed private failure")
					}
				}))
			env := mustNewEnvironment(t, WithFunction("stepx", func(ctx context.Context, _ ...runtime.Value) (runtime.Value, error) {
				if calls != reports {
					t.Fatal("started another attempt before reporting")
				}
				if previous != nil && sdk.Transfer(previous, nil) != sdk.ErrExpiredAuthority {
					t.Fatal("private permit survived operation exit")
				}

				calls++
				err := sdk.WithPrivate(ctx, func(private context.Context) error {
					previous = private
					_, err := sdk.Acquire(private, func(context.Context) (int, func() error, error) {
						return 1, func() error {
							releases++

							return fault
						}, nil
					})
					requireManaged(t, err)
					if calls == 1 && tc.failFirst {
						return errors.New("work failed")
					}

					return nil
				})

				return runtime.Int(7), err
			}))
			out := mustRunResult(t, m, env)
			if out.Root() != tc.want {
				t.Fatalf("got %v, want %v", out.Root(), tc.want)
			}
			requireManaged(t, out.Close())
			requireManaged(t, m.Close())
			if calls != tc.calls || releases != calls || reports != calls {
				t.Fatalf("calls=%d releases=%d reports=%d", calls, releases, reports)
			}
		})
	}
}

func TestManagedRunJoinsWorker(t *testing.T) {
	for _, terminal := range []bool{false, true} {
		synctest.Test(t, func(t *testing.T) {
			wait, rollback := make(chan struct{}), make(chan struct{})
			started := make(chan struct{})
			worker := make(chan error, 1)
			failure := errors.New("terminal")
			var releases string
			m := mustNewVM(t, mustCompileAt(t, compiler.Full, "RETURN pendingx()"), WithResourceLimit(2))
			env := mustNewEnvironment(t, WithFunction("pendingx", func(ctx context.Context, _ ...runtime.Value) (runtime.Value, error) {
				if err := sdk.Transfer(ctx, runtime.NewAcquisition(func() error { releases += "A"; return nil })); err != nil {
					return nil, err
				}
				go func() {
					value, err := sdk.Acquire(ctx, func(context.Context) (int, func() error, error) {
						close(started)
						<-wait

						return 7, func() error {
							releases += "B"
							<-rollback

							return nil
						}, nil
					})
					if value != 0 {
						t.Error("late view escaped")
					}
					worker <- err
				}()
				<-started
				if terminal {
					return nil, failure
				}

				return runtime.Int(7), nil
			}))
			done := make(chan struct{})
			var out *Result
			var runErr error
			go func() {
				out, runErr = m.Run(t.Context(), env)
				close(done)
			}()
			synctest.Wait()
			close(wait)
			synctest.Wait()
			select {
			case <-done:
				t.Fatal("Run completed before rollback")
			default:
			}
			if releases != "B" {
				t.Fatalf("before rollback returned: %q", releases)
			}
			close(rollback)
			<-done
			if !errors.Is(<-worker, sdk.ErrExpiredAuthority) {
				t.Fatal("factory committed after seal")
			}
			if terminal {
				if out != nil || !errors.Is(runErr, failure) || releases != "BA" {
					t.Fatalf("terminal out=%v err=%v trace=%q", out, runErr, releases)
				}
			} else {
				if out.Root() != runtime.Int(7) || runErr != nil || releases != "B" {
					t.Fatalf("successful out=%v err=%v trace=%q", out, runErr, releases)
				}
				requireManaged(t, out.Close())
			}
			requireManaged(t, m.Close())
			if releases != "BA" {
				t.Fatalf("final trace=%q", releases)
			}
		})
	}
}
