package vm_test

import (
	"context"
	"errors"
	"io"
	"slices"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/bytecode"
	"github.com/MontFerret/ferret/v2/pkg/compiler"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/vm"
	vmtest "github.com/MontFerret/ferret/v2/pkg/vm/test"
	"github.com/MontFerret/ferret/v2/test/spec"
)

type recoveringIterable struct {
	*surfaceProbe
	recover func(context.Context)
}

func (p *recoveringIterable) Iterate(ctx context.Context) (runtime.Iterator, error) {
	p.recover(ctx)
	return emptyIterator{}, nil
}

func TestSuccessfulHostBackedOperationDefersCleanupToResult(t *testing.T) {
	for mode, level := range cleanupLevels() {
		for name, policy := range cleanupPolicies() {
			t.Run(mode+"/"+name, func(t *testing.T) {
				read := errors.New("recovered work")
				fault := &cleanupFault{readPanic: read, releaseErr: errors.New("cursor release")}
				var reports []error
				var calls int
				probe := &recoveringIterable{
					surfaceProbe: &surfaceProbe{},
					recover: func(ctx context.Context) {
						calls++
						recoverPrivateTraversal(t, ctx, fault)
					},
				}
				instance := newCleanupVM(t, "LET items = (FOR value IN @src RETURN value)\nRETURN 42", level,
					vm.WithPanicPolicy(policy), vm.WithCleanupErrorReporter(func(err error) { reports = append(reports, err) }))
				result, err := instance.Run(t.Context(), cleanupEnv(t, probe))
				if err != nil || result == nil || result.Root() != runtime.Int(42) || calls != 1 {
					t.Fatalf("result=%v error=%v calls=%d", result, err, calls)
				}
				got := result.Close()
				if !errors.Is(got, fault.releaseErr) || errors.Is(got, read) ||
					len(errorLeaves(got)) != 1 || len(reports) != 0 || fault.closes != 1 {
					t.Fatalf("cleanup=%v reports=%v attempts=%d", got, reports, fault.closes)
				}
			})
		}
	}
}

func TestSuccessfulHostCleanupSurvivesUnrelatedRetry(t *testing.T) {
	for mode, level := range cleanupLevels() {
		for _, protected := range []bool{false, true} {
			name := "ordinary"
			query := "LET value = STEP()"
			if protected {
				name = "protected"
				query += " ON ERROR RETRY 1 OR RETURN NONE"
			}
			t.Run(mode+"/"+name, func(t *testing.T) {
				release := errors.New("same cleanup occurrence")
				panicked := errors.New("recovered work")
				fault := &cleanupFault{readPanic: panicked, releaseErr: release}
				failed := &cleanupFault{readPanic: errors.New("failed attempt"), releaseErr: errors.New("retry release")}
				var reports []error
				var successes, retries int
				fullQuery := query + "\nLET attempt = RETRYABLE() ON ERROR RETRY 1 OR RETURN NONE\nRETURN value + attempt + STEP()"
				instance := newCleanupVM(t, fullQuery, level, vm.WithCleanupErrorReporter(func(err error) { reports = append(reports, err) }))
				env := cleanupTestEnvironment(t,
					vm.WithFunction("STEP", func(ctx runtime.CallContext, _ ...runtime.Value) (runtime.Value, error) {
						successes++
						recoverPrivateTraversal(t, ctx, fault)
						return runtime.Int(20), nil
					}),
					vm.WithFunction("RETRYABLE", func(ctx runtime.CallContext, _ ...runtime.Value) (runtime.Value, error) {
						retries++
						if retries == 1 {
							recoverPrivateTraversal(t, ctx, failed)
							return runtime.None, errors.New("retry work")
						}
						return runtime.Int(2), nil
					}))
				result, err := instance.Run(t.Context(), env)
				if err != nil || result == nil || result.Root() != runtime.Int(42) || successes != 2 || retries != 2 {
					t.Fatalf("result=%v error=%v successful calls=%d retry calls=%d", result, err, successes, retries)
				}
				closeErr := result.Close()
				got := errorLeaves(closeErr)
				if len(got) != 2 || got[0] != release || got[1] != release || fault.closes != 2 ||
					failed.closes != 1 || len(reports) != 0 {
					t.Fatalf("cleanup=%v reports=%v physical attempts=(%d,%d)", got, reports, fault.closes, failed.closes)
				}
			})
		}
	}
}

func TestSuccessfulHostCallDefersCleanupToDetachedResult(t *testing.T) {
	for mode, level := range cleanupLevels() {
		t.Run(mode, func(t *testing.T) {
			read := errors.New("recovered read panic")
			release := errors.New("cursor release")
			resultRelease := errors.New("result release")
			fault := &cleanupFault{readPanic: read, releaseErr: release}
			owned := &ownedResource{id: 27, closeErr: resultRelease}
			secondRelease := errors.New("second cursor release")
			secondFault := &cleanupFault{readPanic: read, releaseErr: secondRelease}
			secondOwned := &ownedResource{id: 28}
			var calls int
			var reports []error
			instance := newCleanupVM(t, "RETURN STEP() ON ERROR RETRY 1 OR RETURN NONE", level,
				vm.WithCleanupErrorReporter(func(err error) { reports = append(reports, err) }))
			env := cleanupTestEnvironment(t, vm.WithFunction("STEP", func(ctx runtime.CallContext, _ ...runtime.Value) (runtime.Value, error) {
				calls++
				switch calls {
				case 1:
					recoverPrivateTraversal(t, ctx, fault)
					return owned, nil
				case 2:
					recoverPrivateTraversal(t, ctx, secondFault)
					return secondOwned, nil
				default:
					return runtime.Int(42), nil
				}
			}))

			result, err := instance.Run(t.Context(), env)
			if err != nil || result == nil || result.Root() != owned || calls != 1 || fault.closes != 1 || owned.closes.Load() != 0 {
				t.Fatalf("result=%v err=%v calls=%d cursor releases=%d result releases=%d", result, err, calls, fault.closes, owned.closes.Load())
			}
			second, err := instance.Run(t.Context(), env)
			if err != nil || second == nil || second.Root() != secondOwned || secondFault.closes != 1 {
				t.Fatalf("second result=%v error=%v private attempts=%d", second, err, secondFault.closes)
			}
			next, err := instance.Run(t.Context(), env)
			if err != nil || next == nil || next.Root() != runtime.Int(42) || next.Close() != nil || instance.Close() != nil {
				t.Fatalf("subsequent execution inherited cleanup: result=%v err=%v", next, err)
			}
			if owned.closes.Load() != 0 || secondOwned.closes.Load() != 0 {
				t.Fatal("reuse or VM shutdown closed a detached result")
			}
			if got := errorLeaves(second.Close()); len(got) != 1 || got[0] != secondRelease || owned.closes.Load() != 0 || secondOwned.closes.Load() != 1 {
				t.Fatalf("second result cleanup=%v resource attempts=(%d,%d)", got, owned.closes.Load(), secondOwned.closes.Load())
			}
			got := errorLeaves(result.Close())
			if len(got) != 2 || got[0] != release || got[1] != resultRelease || owned.closes.Load() != 1 || len(reports) != 0 {
				t.Fatalf("close leaves=%v closes=%d reports=%v", got, owned.closes.Load(), reports)
			}
			if err := result.Close(); err != nil || result.Root() != runtime.None || owned.closes.Load() != 1 {
				t.Fatalf("repeated close=%v root=%v releases=%d", err, result.Root(), owned.closes.Load())
			}
		})
	}
}

func TestReusableResultClearsSuccessfulHostCleanup(t *testing.T) {
	for mode, level := range cleanupLevels() {
		t.Run(mode, func(t *testing.T) {
			read, release := errors.New("read panic"), errors.New("cursor release")
			fault := &cleanupFault{readPanic: read, releaseErr: release}
			instance := newCleanupVM(t, "RETURN STEP()", level, vm.WithTesting(vmtest.WithBenchmarkMode()))
			var calls int
			env := cleanupTestEnvironment(t, vm.WithFunction("STEP", func(ctx runtime.CallContext, _ ...runtime.Value) (runtime.Value, error) {
				calls++
				if calls == 1 {
					recoverPrivateTraversal(t, ctx, fault)
				}

				return runtime.Int(42), nil
			}))
			first, err := instance.Run(t.Context(), env)
			if err != nil || first == nil || first.Root() != runtime.Int(42) || !errors.Is(first.Close(), release) {
				t.Fatalf("first result=%v error=%v", first, err)
			}
			next, err := instance.Run(t.Context(), env)
			if err != nil || next != first || next.Root() != runtime.Int(42) || next.Close() != nil || fault.closes != 1 {
				t.Fatalf("reusable result=%v error=%v attempts=%d", next, err, fault.closes)
			}
		})
	}
}

func TestSuccessfulHostCleanupSurvivesLaterFailure(t *testing.T) {
	for mode, level := range cleanupLevels() {
		workErr := errors.New("later work fault")
		for _, terminal := range []struct {
			primary error
			name    string
			policy  vm.PanicPolicy
			panics  bool
		}{
			{name: "returned error under recover", primary: workErr, policy: vm.PanicRecover},
			{name: "returned error under propagate", primary: workErr, policy: vm.PanicPropagate},
			{name: "timeout", primary: runtime.ErrTimeout, policy: vm.PanicRecover},
			{name: "recovered panic", primary: workErr, policy: vm.PanicRecover, panics: true},
			{name: "propagating panic", primary: workErr, policy: vm.PanicPropagate, panics: true},
		} {
			t.Run(mode+"/"+terminal.name, func(t *testing.T) {
				read := errors.New("handled read panic")
				release := errors.New("earlier private release")
				teardown := errors.New("later result release")
				fault := &cleanupFault{readPanic: read, releasePanic: release}
				owned := &ownedResource{id: 27, closeErr: teardown}
				var reports []error
				instance := newCleanupVM(t, "LET value = STEP()\nRETURN FINISH(value)", level,
					vm.WithPanicPolicy(terminal.policy), vm.WithCleanupErrorReporter(func(err error) { reports = append(reports, err) }))
				env := cleanupTestEnvironment(t,
					vm.WithFunction("STEP", func(ctx runtime.CallContext, _ ...runtime.Value) (runtime.Value, error) {
						recoverPrivateTraversal(t, ctx, fault)
						return owned, nil
					}),
					vm.WithFunction("FINISH", func(runtime.CallContext, ...runtime.Value) (runtime.Value, error) {
						if terminal.panics {
							panic(terminal.primary)
						}
						return runtime.None, terminal.primary
					}))

				recovered, err := runGuarded(t.Context(), instance, env)
				if terminal.panics && terminal.policy == vm.PanicPropagate {
					if recovered != terminal.primary || err != nil || len(reports) != 1 {
						t.Fatalf("panic=%v error=%v reports=%v", recovered, err, reports)
					}
					err = reports[0]
				} else if recovered != nil || !errors.Is(err, terminal.primary) || len(reports) != 0 || leafIndex(err, terminal.primary) >= leafIndex(err, release) {
					t.Fatalf("panic=%v error=%v reports=%v", recovered, err, reports)
				}
				var closePanic *runtime.CleanupPanic
				if !errors.As(err, &closePanic) || closePanic.Payload != release || len(closePanic.Stack) == 0 ||
					errors.Is(err, read) || leafIndex(err, release) < 0 || leafIndex(err, teardown) <= leafIndex(err, release) ||
					fault.closes != 1 || owned.closes.Load() != 1 || instance.Close() != nil {
					t.Fatalf("error=%v cursor releases=%d result releases=%d", err, fault.closes, owned.closes.Load())
				}
			})
		}
	}
}

func TestSuccessfulHostCleanupFollowsCancellationCauseInAttemptOrder(t *testing.T) {
	for mode, level := range cleanupLevels() {
		t.Run(mode, func(t *testing.T) {
			cause := errors.New("cancellation cause")
			first, second := errors.New("first release"), errors.New("second release")
			firstFault := &cleanupFault{readPanic: errors.New("first read"), releaseErr: first}
			secondFault := &cleanupFault{readPanic: errors.New("second read"), releaseErr: second}
			ctx, cancel := context.WithCancelCause(t.Context())
			defer cancel(nil)

			var reports []error
			instance := newCleanupVM(t, "LET value = STEP()\nRETURN FINISH(value)", level,
				vm.WithCleanupErrorReporter(func(err error) { reports = append(reports, err) }))
			env := cleanupTestEnvironment(t,
				vm.WithFunction("STEP", func(ctx runtime.CallContext, _ ...runtime.Value) (runtime.Value, error) {
					recoverPrivateTraversal(t, ctx, firstFault)
					return runtime.Int(42), nil
				}),
				vm.WithFunction("FINISH", func(ctx runtime.CallContext, _ ...runtime.Value) (runtime.Value, error) {
					recoverPrivateTraversal(t, ctx, secondFault)
					cancel(cause)

					return runtime.None, context.Canceled
				}))

			result, err := instance.Run(ctx, env)
			want := []error{context.Canceled, cause, first, second}
			got := errorLeaves(err)
			if result != nil || !slices.Equal(got, want) || firstFault.closes != 1 || secondFault.closes != 1 || len(reports) != 0 {
				t.Fatalf("result=%v leaves=%v attempts=(%d,%d) reported=%v", result, got, firstFault.closes, secondFault.closes, reports)
			}
		})
	}
}

func TestGroupedWaitReleaseErrorsStayFailures(t *testing.T) {
	const query = "LET obs = @src\nRETURN WAITFOR EVENT ANY { \"test\" IN obs }"
	for mode, level := range cleanupLevels() {
		for name, sentinel := range map[string]error{"eof": io.EOF, "timeout": runtime.ErrTimeout} {
			t.Run(mode+"/"+name, func(t *testing.T) {
				release := errors.Join(sentinel, errors.New("arm release"))
				if sentinel == io.EOF {
					release = io.EOF
				}
				obs := &exhaustedObservable{closeErr: release}
				instance := newCleanupVM(t, query, level)
				result, err := instance.Run(t.Context(), cleanupEnv(t, obs))
				if result != nil {
					_ = result.Close()
				}
				if result != nil || !errors.Is(err, release) || obs.closes.Load() != 1 {
					t.Fatalf("result=%v err=%v closes=%d", result, err, obs.closes.Load())
				}
			})
		}
	}
}

func TestRawVMHostConstantRoutesCleanup(t *testing.T) {
	for name, policy := range cleanupPolicies() {
		t.Run(name, func(t *testing.T) {
			payload, release := errors.New("read panic"), errors.New("cursor release")
			fault := &cleanupFault{readPanic: payload, releaseErr: release}
			program, err := spec.Compile("RETURN [...@src]", compiler.None)
			if err != nil {
				t.Fatal(err)
			}
			constant := bytecode.NewConstant(len(program.Constants))
			program.Constants = append(program.Constants, newFaultList(fault))
			program.Params = nil
			var replacements int
			for i, inst := range program.Bytecode {
				if inst.Opcode == bytecode.OpLoadParam {
					program.Bytecode[i] = bytecode.NewInstruction(bytecode.OpLoadConst, inst.Operands[0], constant)
					replacements++
				}
			}
			if replacements != 1 || len(program.Functions.Host) != 0 {
				t.Fatal("expected bytecode that reaches host code only through the constant")
			}
			fallback := captureStandardLog(t)
			var reports []error
			instance, err := vm.NewWith(program, vm.WithPanicPolicy(policy),
				vm.WithCleanupErrorReporter(func(err error) { reports = append(reports, err) }))
			if err != nil {
				t.Fatal(err)
			}
			defer instance.Close()
			got, err := runGuarded(t.Context(), instance, nil)
			if policy == vm.PanicPropagate {
				if got != payload || err != nil || len(reports) != 1 || !errors.Is(reports[0], release) {
					t.Fatalf("panic=%v err=%v reports=%v", got, err, reports)
				}
			} else if got != nil || !errors.Is(err, payload) || !errors.Is(err, release) || len(reports) != 0 {
				t.Fatalf("panic=%v err=%v reports=%v", got, err, reports)
			}
			if fault.closes != 1 || fallback.Len() != 0 {
				t.Fatalf("closes=%d fallback=%q", fault.closes, fallback.String())
			}
		})
	}
}

func recoverPrivateTraversal(t *testing.T, ctx context.Context, fault *cleanupFault) {
	t.Helper()
	defer func() {
		if got := recover(); got != fault.readPanic {
			t.Fatalf("traversal panic=%v, want %v", got, fault.readPanic)
		}
	}()
	_ = (&surfaceProbe{source: newFaultList(fault)}).traverse(ctx)
}

func cleanupTestEnvironment(t *testing.T, opts ...vm.EnvironmentOption) *vm.Environment {
	t.Helper()
	env, err := vm.NewEnvironment(opts)
	if err != nil {
		t.Fatal(err)
	}
	return env
}
