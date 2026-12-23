package vm

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/bytecode"
	"github.com/MontFerret/ferret/v2/pkg/compiler"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

func TestOwnershipFlowWaitHandler(t *testing.T) {
	checkFlowWaitHandler(t, "RETURN b")
}

// A downstream dataset insertion must move the catch and its cleanup
// together. Both clauses have the same recovery contract as the plain loop.
func TestOwnershipFlowShiftedCatch(t *testing.T) {
	t.Run("sort", func(t *testing.T) { checkFlowWaitHandler(t, "SORT b RETURN b") })
	t.Run("collect", func(t *testing.T) { checkFlowWaitHandler(t, "COLLECT key = b RETURN key") })
}

func TestOwnershipFlowTerminal(t *testing.T) {
	const query = `LET pub = keepx('P')
		RETURN (FOR u IN @outer RETURN WAITFOR EVENT 'tick' IN @watch
			WHEN (FOR b IN @inner RETURN stopx()) == [] TRIGGER ())`
	for _, path := range []string{"rethrow", "cancel", "panic"} {
		t.Run(path, func(t *testing.T) {
			traversalModes(t, func(t *testing.T, level compiler.OptimizationLevel, policy PanicPolicy) {
				p, m := newFlowProbe(t, level, query, 4, policy)
				ctx, cancel := context.WithCancelCause(t.Context())
				defer cancel(nil)

				work, shared := errors.New("work"), errors.New("cursor")
				stream, pub := errors.New("stream"), errors.New("publication")
				p.onClose = func(id flowID) error {
					switch id.producer {
					case "P":
						return pub
					case "watch":
						return stream
					case "inner":
						panic(shared)
					default:
						return shared
					}
				}
				stop := WithFunction("stopx", func(context.Context, ...runtime.Value) (runtime.Value, error) {
					p.record("stop", flowID{frame: p.frame()})
					switch path {
					case "panic":
						panic(work)
					case "cancel":
						cancel(work)

						return nil, ctx.Err()
					default:
						return nil, work
					}
				})

				propagate := path == "panic" && policy == PanicPropagate
				m.open("P", flowPublished, bytecode.OpHCall, "keepx")
				m.cursor("outer")
				m.wait("watch")
				m.cursor("inner")
				m.mark("stop")
				m.failure(propagate)

				value, payload, err := p.run(t, ctx, stop, p.rows("outer", 1), p.rows("inner", 1), p.events("watch", runtime.NewValueMessage(runtime.Int(5))))
				p.verify(t, m)
				want := []error{shared, stream, shared, pub}
				if propagate {
					if value != nil || err != nil || payload != work || len(p.reports) != 1 {
						t.Fatalf("value=%v err=%v panic=%v reports=%v", value, err, payload, p.reports)
					}

					err = p.reports[0]
				} else {
					if value != nil || payload != nil || err == nil || len(p.reports) != 0 {
						t.Fatalf("value=%v err=%v panic=%v reports=%v", value, err, payload, p.reports)
					}

					want = append([]error{work}, want...)
					if path == "cancel" {
						want = append([]error{context.Canceled}, want...)
					}
				}

				var cp *runtime.CleanupPanic
				if !slices.Equal(traversalCauses(err), want) || !errors.As(err, &cp) || cp.Payload != shared || len(cp.Stack) == 0 {
					t.Fatalf("causes=%v want %v, cleanup panic=%v", traversalCauses(err), want, cp)
				}
			})
		})
	}
}

func checkFlowWaitHandler(t *testing.T, clause string) {
	t.Helper()

	for _, tc := range []struct{ name, policy string }{
		{"rethrow", ""},
		{"retry", "ON ERROR RETRY 1 OR RETURN fallbackx('H')"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			query := `LET p = keepx('P')
				FOR b IN @rows
					WAITFOR EVENT 'x' IN @watch TRIGGER (failx()) ` + tc.policy + `
					` + clause + `
				RETURN 7`
			flowLevels(t, query, 3, func(t *testing.T, p *flowProbe, m *flowModel) {
				trigger, cleanup := errors.New("trigger"), errors.New("watch close")
				p.onClose = func(id flowID) error {
					if id.producer == "watch" {
						return cleanup
					}

					return nil
				}
				env := []EnvironmentOption{p.rows("rows", 1), p.events("watch", runtime.NewValueMessage(runtime.Int(5))),
					flowFailure(p, trigger), WithFunction("fallbackx", p.keep)}

				m.open("P", flowPublished, bytecode.OpHCall, "keepx")
				rows := m.cursor("rows")
				row := m.save()
				m.wait("watch")
				m.mark("fail")
				t.Logf("catch=%v handlers=%v", m.program.CatchTable, m.program.Metadata.CleanupHandlers)
				if tc.name == "rethrow" {
					m.failure(false)
					root, payload, err := p.run(t, t.Context(), env...)
					if root != nil || payload != nil || !slices.Equal(traversalCauses(err), []error{trigger, cleanup}) || len(p.reports) != 0 {
						t.Errorf("expected trigger then watch close, no result or report. root=%v panic=%v err=%v reports=%v",
							root, payload, err, p.reports)
					}

					p.verify(t, m)

					return
				}

				m.resume(row)
				m.mark("report")
				m.wait("watch")
				m.mark("fail")
				m.resume(row)
				m.mark("report")
				m.open("H", flowPublished, bytecode.OpHCall, "fallbackx")
				m.record("EOF", rows)
				m.resume(flowBoundary{})
				p.succeed(t, m, runtime.Int(7), []error{cleanup, cleanup}, env...)
			})
		})
	}
}
