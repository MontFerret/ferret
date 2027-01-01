package cleanup

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/compiler"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/vm"
)

func TestCancellation(t *testing.T) {
	cause := errors.New("caller stopped")
	ctx, cancel := context.WithCancelCause(t.Context())
	cancel(cause)
	work := errors.Join(ctx.Err(), context.Cause(ctx))
	same := errors.New("release")

	for _, p := range []policy{delay, join, split} {
		t.Run(string(p), func(t *testing.T) {
			var reports []error
			r := route{policy: p, report: func(err error) { reports = append(reports, err) }}
			check(t, r.private(nil, same))
			got := r.failure(work, same)

			switch p {
			case delay:
				assertOrder(t, got, context.Canceled, cause, same, same)
				if len(reports) != 0 {
					t.Fatal("duplicate report")
				}
			case join:
				assertOrder(t, got, context.Canceled, cause, same)
				if !slices.Equal(reports, []error{same}) {
					t.Fatal("missing private fault")
				}
			case split:
				assertOrder(t, got, context.Canceled, cause)
				if got != work || !slices.Equal(reports, []error{same, same}) {
					t.Fatal("cancel changed or an occurrence was lost")
				}
			}

			check(t, r.close())
			t.Logf("canceled=%t cause=%t joinedRelease=%t reports=%d", errors.Is(got, context.Canceled), errors.Is(got, cause), errors.Is(got, same), len(reports))
		})
	}
}

func TestPanicAndReporter(t *testing.T) {
	for _, tc := range []struct {
		sink string
		mode vm.PanicPolicy
	}{
		{"normal", vm.PanicPropagate},
		{"absent", vm.PanicPropagate},
		{"panic", vm.PanicPropagate},
		{"fallback-panic", vm.PanicPropagate},
		{"recover", vm.PanicRecover},
	} {
		t.Run(tc.sink, func(t *testing.T) {
			m := machine(t, compiler.Full, "RETURN FAULTK()", vm.WithPanicPolicy(tc.mode))
			primary, payload := errors.New("work"), errors.New("cleanup")
			last := errors.New("last")
			env := environment(t, vm.WithFunction("FAULTK", func(runtime.CallContext, ...runtime.Value) (runtime.Value, error) {
				panic(primary)
			}))
			var delivered, fallback []error
			r := route{policy: split, fallback: func(err error) {
				fallback = append(fallback, err)
				if tc.sink == "fallback-panic" {
					panic("fallback")
				}
			}}
			if tc.sink != "absent" {
				r.report = func(err error) {
					if tc.sink == "panic" || tc.sink == "fallback-panic" {
						panic("reporter")
					}

					delivered = append(delivered, err)
				}
			}

			var order []int
			first := runtime.NewAcquisition(func() error {
				order = append(order, 1)

				return last
			})
			second := runtime.NewAcquisition(func() error {
				order = append(order, 2)

				panic(payload)
			})

			var caught any
			var failure error
			func() {
				defer func() { caught = recover() }()
				defer func() {
					if p := recover(); p != nil {
						r.propagate(p, second.Close(), first.Close())
					}
				}()

				out, err := m.Run(t.Context(), env)
				if out != nil || err == nil {
					t.Fatal("expected VM failure")
				}

				failure = r.failure(err, second.Close(), first.Close())
			}()

			check(t, second.Close())
			check(t, first.Close())
			if tc.mode == vm.PanicRecover {
				if caught != nil || !errors.Is(failure, primary) || errors.Is(failure, payload) || errors.Is(failure, last) {
					t.Fatalf("recovery=%v panic=%v", failure, caught)
				}
			} else if caught != primary || failure != nil {
				t.Fatalf("panic=%v failure=%v", caught, failure)
			}

			if !slices.Equal(order, []int{2, 1}) {
				t.Fatalf("order=%v", order)
			}

			if tc.sink == "absent" || tc.sink == "panic" || tc.sink == "fallback-panic" {
				delivered, fallback = fallback, delivered
			}

			var fault *runtime.CleanupPanic
			if len(fallback) != 0 || len(delivered) != 2 || delivered[1] != last ||
				!errors.As(delivered[0], &fault) || !errors.Is(delivered[0], payload) ||
				fault.Payload != payload || len(fault.Stack) == 0 {
				t.Fatalf("wrong fault or delivery: %v, other channel=%v", delivered, fallback)
			}

			t.Logf("primaryPreserved=true order=%v diagnosticAttempts=%d", order, len(delivered))
		})
	}
}

func TestReporterAffinity(t *testing.T) {
	private, assigned := errors.New("private"), errors.New("result")
	var calls []string
	bind := func(owner string) *route {
		return &route{policy: split, report: func(err error) {
			if err != private {
				t.Fatal("reported an assigned error")
			}

			calls = append(calls, owner)
		}}
	}

	a := bind("A")
	later := a.private
	b := bind("B")
	check(t, b.private(nil, private))
	check(t, later(nil, private))
	check(t, b.private(nil, nil))
	assertOrder(t, b.close(assigned), assigned)
	check(t, b.close())
	check(t, a.close())

	if !slices.Equal(calls, []string{"B", "A"}) {
		t.Fatalf("reports=%v", calls)
	}

	t.Logf("sinkOrder=%v", calls)
}

func TestOutstandingDiagnostics(t *testing.T) {
	const n = 1024
	for _, p := range []policy{delay, join, split} {
		t.Run(string(p), func(t *testing.T) {
			// Keep one physical duty live at most. The expected sequence
			// belongs to the test observer, outside the policy under test.
			var reports int
			var expected []error
			r := route{policy: p, report: func(err error) {
				if reports >= len(expected) || err != expected[reports] {
					t.Fatal("out-of-order report")
				}

				reports++
			}}
			for range n {
				fault := errors.New("private")
				expected = append(expected, fault)
				h := runtime.NewAcquisition(func() error { return fault })
				check(t, r.private(nil, h.Close()))
			}

			pending := len(r.pending)
			got := r.close()
			if p == delay {
				assertOrder(t, got, expected...)
				if reports != 0 || pending != n {
					t.Fatal("deferred count")
				}
			} else if got != nil || reports != n || pending != 0 {
				t.Fatal("prompt count")
			}

			check(t, r.close())
			t.Logf("faults=%d pendingBeforeClose=%d reports=%d", n, pending, reports)
		})
	}
}
