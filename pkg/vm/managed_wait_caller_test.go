package vm

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/bytecode"
	"github.com/MontFerret/ferret/v2/pkg/compiler"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/sdk"
)

// The grant precedes admission. Checking only successful opens or the final
// value would miss a retry spent on a full account without ever running work.
func TestManagedWaitCallerRecovery(t *testing.T) {
	for _, call := range []struct {
		name, prefix, work string
		frames             []string
	}{
		{"host", "", "failx()", nil},
		{"udf", "FUNC boom() => failx() ", "boom()", []string{"boom"}},
		{"two frames", "FUNC boom() => failx() FUNC relay() => boom() + 1 ", "relay()", []string{"relay", "boom"}},
	} {
		for _, route := range []struct {
			name, action string
			attempts     int
		}{
			{"fallback", "RETURN fallbackx()", 1},
			{"retry", "RETRY 1 OR RETURN fallbackx()", 2},
		} {
			t.Run(call.name+"/"+route.name, func(t *testing.T) {
				query := call.prefix + `RETURN WAITFOR EVENT 'a' IN @a
					TRIGGER (WAITFOR EVENT 'b' IN @b WHEN ` + call.work + ") ON ERROR " + route.action
				traversalModes(t, func(t *testing.T, level compiler.OptimizationLevel, policy PanicPolicy) {
					p, m := newFlowProbe(t, level, query, 2, policy)
					for range route.attempts {
						m.mark("grant a")
						m.wait("a")
						m.mark("grant b")
						m.wait("b")
						m.mark("read b")

						for _, fn := range call.frames {
							m.call(fn)
						}

						m.mark("fail")
						m.resume(flowBoundary{})
					}

					m.mark("fallback")
					m.open("result", flowPublished, bytecode.OpHCall, "fallbackx")
					fallback := WithFunction("fallbackx", func(ctx context.Context, _ ...runtime.Value) (runtime.Value, error) {
						p.record("fallback", flowID{frame: p.frame()})

						return sdk.Acquire(ctx, func(context.Context) (runtime.Value, func() error, error) {
							return runtime.Int(7), p.issue("result").Close, nil
						})
					})
					p.succeed(t, m, runtime.Int(7), nil, callerWait(t, p, "a"), callerWait(t, p, "b"),
						flowFailure(p, errors.New("work")), fallback)
				})
			})
		}
	}
}

// Release errors from failed work lose their return channel. Each generation
// has a distinct fault, even when the printed messages are identical.
func TestManagedWaitCallerCleanup(t *testing.T) {
	for _, clause := range []string{"WHEN", "TRIGGER"} {
		t.Run(clause, func(t *testing.T) {
			query := `FUNC boom() => failx()
				RETURN WAITFOR EVENT 'a' IN @a ` + clause + ` boom()
					TIMEOUT 1s ON ERROR RETRY 1 OR RETURN markx('fallback', 7)`
			traversalModes(t, func(t *testing.T, level compiler.OptimizationLevel, policy PanicPolicy) {
				p, m := newFlowProbe(t, level, query, 1, policy)
				faults := []error{errors.New("close"), errors.New("close")}
				p.onClose = func(id flowID) error { return faults[id.serial-1] }

				for range 2 {
					m.mark("grant a")
					m.wait("a")
					if clause == "WHEN" {
						m.mark("read a")
					}

					m.call("boom")
					m.mark("fail")
					m.resume(flowBoundary{})
					m.mark("report")
				}

				m.mark("fallback")
				p.succeed(t, m, runtime.Int(7), faults, callerWait(t, p, "a"), flowFailure(p, errors.New("work")))
			})
		})
	}
}

// An inner catch resumes inside A's trigger. A must still read its message,
// and its ordinary close failure must reach A's own handler without a report.
func TestManagedWaitCallerInsideTrigger(t *testing.T) {
	const query = `FUNC boom() => failx()
		RETURN WAITFOR EVENT 'a' IN @a WHEN markx('received')
			TRIGGER (WAITFOR EVENT 'b' IN @b WHEN boom()
				TIMEOUT 1s ON ERROR RETURN markx('inner', 9))
			ON ERROR RETURN markx('outer', 7)`
	traversalModes(t, func(t *testing.T, level compiler.OptimizationLevel, policy PanicPolicy) {
		p, m := newFlowProbe(t, level, query, 2, policy)
		inner, outer := errors.New("secondary"), errors.New("ordinary")
		p.onClose = func(id flowID) error {
			if id.producer == "b" {
				return inner
			}

			return outer
		}

		m.mark("grant a")
		m.wait("a")
		trigger := m.save()
		m.mark("grant b")
		m.wait("b")
		m.mark("read b")
		m.call("boom")
		m.mark("fail")
		m.resume(trigger)
		m.mark("report")
		m.mark("inner")
		m.mark("read a")
		m.mark("received")
		m.resume(flowBoundary{})
		m.mark("outer")
		p.succeed(t, m, runtime.Int(7), []error{inner}, callerWait(t, p, "a"), callerWait(t, p, "b"),
			flowFailure(p, errors.New("work")))
	})
}

// Two successive cleanup handlers cross different call sites. Both releases
// belong to the original failure, in physical order, with its deepest trace.
func TestManagedWaitCallerRethrow(t *testing.T) {
	const query = `FUNC boom() => failx()
		FUNC mid() => WAITFOR EVENT 'b' IN @b TRIGGER boom()
		RETURN WAITFOR EVENT 'a' IN @a TRIGGER mid()`
	traversalModes(t, func(t *testing.T, level compiler.OptimizationLevel, policy PanicPolicy) {
		p, m := newFlowProbe(t, level, query, 2, policy)
		work, inner, outer := errors.New("work"), errors.New("inner"), errors.New("outer")
		p.onClose = func(id flowID) error {
			if id.producer == "b" {
				return inner
			}

			return outer
		}

		m.wait("a")
		m.call("mid")
		m.wait("b")
		m.call("boom")
		m.mark("fail")
		m.failure(false)

		root, payload, err := p.run(t, t.Context(), p.events("a"), p.events("b"), flowFailure(p, work))
		p.verify(t, m)

		var diag *RuntimeError
		if root != nil || payload != nil || len(p.reports) != 0 || !errors.As(err, &diag) ||
			!slices.Equal(traversalCauses(err), []error{work, inner, outer}) {
			t.Fatalf("root=%v panic=%v reports=%v causes=%v", root, payload, p.reports, traversalCauses(err))
		}

		start := -1
		for _, span := range diag.Spans {
			if span.Main {
				start = span.Span.Start
			}
		}

		if diag.Message != work.Error() || start != strings.Index(query, "failx") || diag.Note != "VM stack: mid -> boom" {
			t.Fatalf("lost failure attribution: %s", diag.Format())
		}
	})
}

func callerWait(t *testing.T, p *flowProbe, name string) EnvironmentOption {
	t.Helper()

	return WithParam(name, &waitDeclaration{runtime.String(name), func(context.Context) (runtime.StreamGrant, error) {
		p.record("grant "+name, flowID{frame: p.frame()})

		return runtime.FreshStream(func(context.Context) (runtime.Stream, error) {
			ticket := p.issue(name)
			stream := newStrictObservable(runtime.NewValueMessage(runtime.Int(5))).stream
			var reader context.Context
			stream.onRead = func(ctx context.Context) {
				reader = ctx
				p.record("read "+name, flowID{frame: p.frame()})
			}

			return &traversalSubscription{stream, func() error {
				if reader != nil && reader.Err() != context.Canceled {
					t.Errorf("%s released before reader cancellation", ticket.id)
				}

				return ticket.Close()
			}}, nil
		}), nil
	}})
}
