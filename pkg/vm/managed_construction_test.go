package vm

import (
	"context"
	"errors"
	"os"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"github.com/MontFerret/ferret/v2/pkg/compiler"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/stdlib"
)

// Read each result through its actual file descriptor. Reuse and VM close
// cannot invalidate an outstanding result, even when no slots remain.
func TestManagedConstructionFileLifetime(t *testing.T) {
	traversalModes(t, func(t *testing.T, level compiler.OptimizationLevel, policy PanicPolicy) {
		dir := t.TempDir()
		closes := 0
		src := &constructionList{
			List: runtime.NewArrayWith(runtime.Int(3), runtime.Int(7)),
			grant: runtime.ManagedDestination(func(context.Context) (runtime.List, error) {
				f, err := os.CreateTemp(dir, "reversed-*")
				if err != nil {
					return nil, err
				}

				return &builtList{&fileDestination{runtime.NewArray(2), f}, func() error {
					closes++

					return f.Close()
				}}, nil
			}),
		}
		m := mustNewVM(t, mustCompileAt(t, level, "RETURN collections::reverse(@src)"), WithResourceLimit(1), WithPanicPolicy(policy))
		env := mustNewEnvironment(t, WithNamespace(stdlib.New()), WithParam("src", src))
		first := mustRunResult(t, m, env)
		defer first.Close()
		second := mustRunResult(t, m, env)
		defer second.Close()
		requireManaged(t, m.Close())

		a, b := first.Root().(runtime.List), second.Root().(runtime.List)
		read := func(list runtime.List, index, want runtime.Int) {
			t.Helper()
			if v, err := list.At(t.Context(), index); err != nil || v != want {
				t.Fatalf("read %d = %v, %v, want %d", index, v, err, want)
			}
		}
		read(a, 0, 7)
		read(b, 1, 3)
		requireManaged(t, first.Close())
		requireManaged(t, first.Close())
		if _, err := a.At(t.Context(), 0); !errors.Is(err, os.ErrClosed) || closes != 1 {
			t.Fatalf("first file after disposal = %v, closes = %d", err, closes)
		}

		read(b, 0, 7)
		requireManaged(t, second.Close())
		if _, err := b.At(t.Context(), 0); !errors.Is(err, os.ErrClosed) || closes != 2 {
			t.Fatalf("second file after disposal = %v, closes = %d", err, closes)
		}

		read(src, 0, 3)
	})
}

// A provider can return success after cancellation. Both a rejected commit
// and a rejected publication must roll back before returning to the VM.
func TestManagedConstructionCancellation(t *testing.T) {
	for _, phase := range []string{"open", "publish", "write", "panic", "panic-shared"} {
		t.Run(phase, func(t *testing.T) {
			traversalModes(t, func(t *testing.T, level compiler.OptimizationLevel, policy PanicPolicy) {
				prog := mustCompileAt(t, level, "RETURN reverse(@src) ON ERROR RETURN 9")
				synctest.Test(t, func(t *testing.T) {
					cause := errors.New("caller")
					rollback := cause
					if phase == "panic" {
						rollback = errors.New("rollback")
					}

					ctx, cancel := context.WithTimeoutCause(t.Context(), time.Second, cause)
					defer cancel()
					var opens, writes, releases int
					src := &constructionList{
						List: runtime.NewArrayWith(runtime.Int(7)),
						grant: runtime.ManagedDestination(func(req context.Context) (runtime.List, error) {
							opens++
							if phase == "open" {
								<-req.Done()
							}

							dst := &hookedDestination{runtime.NewArray(1), func(c context.Context) error {
								writes++
								<-c.Done()
								switch phase {
								case "panic", "panic-shared":
									panic(c.Err())
								case "write":
									return c.Err()
								}

								return nil
							}}

							return &builtList{dst, func() error {
								releases++

								return rollback
							}}, nil
						}),
					}
					var reports []error
					m := mustNewVM(t, prog, WithResourceLimit(1), WithPanicPolicy(policy),
						WithCleanupReporter(func(e error) { reports = append(reports, e) }))
					env := mustNewEnvironment(t, WithNamespace(stdlib.New()), WithParam("src", src))
					out, payload, err := runWithin(t, ctx, m, env)
					want := []error{context.DeadlineExceeded, cause, rollback}
					var wantReports []error
					if (phase == "panic" || phase == "panic-shared") && policy == PanicPropagate {
						wantReports = []error{rollback}
						if out != nil || err != nil || payload != context.DeadlineExceeded {
							t.Fatalf("out=%v err=%v panic=%v", out, err, payload)
						}
					} else if out != nil || payload != nil || !slices.Equal(traversalCauses(err), want) {
						t.Fatalf("out=%v panic=%v causes=%v, want %v", out, payload, traversalCauses(err), want)
					}

					if !slices.Equal(reports, wantReports) {
						t.Fatalf("reports=%v, want %v", reports, wantReports)
					}

					wantWrites := 1
					if phase == "open" {
						wantWrites = 0
					}

					if opens != 1 || writes != wantWrites || releases != 1 {
						t.Fatalf("opens = %d, writes = %d, releases = %d", opens, writes, releases)
					}

					env = mustNewEnvironment(t, WithNamespace(stdlib.New()), WithParam("src", runtime.NewArrayWith(runtime.Int(5))))
					next := mustRunResult(t, m, env)
					if v, err := next.Root().(runtime.List).At(t.Context(), 0); err != nil || v != runtime.Int(5) {
						t.Fatalf("reuse = %v, %v", v, err)
					}

					requireManaged(t, next.Close())
					requireManaged(t, m.Close())
					if !slices.Equal(reports, wantReports) {
						t.Fatalf("replayed cleanup failure: %v", reports)
					}
				})
			})
		})
	}
}
