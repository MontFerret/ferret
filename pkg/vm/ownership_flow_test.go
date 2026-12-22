package vm

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/bytecode"
	"github.com/MontFerret/ferret/v2/pkg/compiler"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

// The second outer row reuses the same inner opening and cleanup PCs.
func TestOwnershipFlowTraversal(t *testing.T) {
	for _, tc := range []struct {
		name, clause string
		rows, body   int
		eof          bool
	}{
		{"empty", "", 0, 0, true},
		{"exhaust", "", 2, 2, true},
		{"continue", "FILTER markx('check', b > 1)", 2, 1, true},
		{"early", "LIMIT 1", 3, 1, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			query := fmt.Sprintf(`LET rows = (FOR a IN @outer
				LET part = (FOR b IN @inner %s RETURN markx('body', b))
				RETURN markx('resume', a))
				RETURN markx('out', rows[1])`, tc.clause)
			flowLevels(t, query, 2, func(t *testing.T, p *flowProbe, m *flowModel) {
				outer := m.cursor("outer")
				row := m.save()
				for range 2 {
					inner := m.cursor("inner")
					if tc.name == "continue" {
						m.mark("check")
						m.mark("check")
					}

					for range tc.body {
						m.mark("body")
					}

					if tc.eof {
						m.record("EOF", inner)
					}

					m.resume(row)
					m.mark("resume")
				}

				m.record("EOF", outer)
				m.resume(flowBoundary{})
				m.mark("out")
				p.succeed(t, m, runtime.Int(2), nil, p.rows("outer", 2), p.rows("inner", tc.rows))
			})
		})
	}
}

func TestOwnershipFlowRetryClose(t *testing.T) {
	const query = `LET rows = (FOR a IN @outer
		LET item = (FOR b IN @inner RETURN b) ON ERROR RETRY 1 OR RETURN [9]
		RETURN markx('resume', item[0]))
		RETURN markx('out', rows[0])`
	flowLevels(t, query, 2, func(t *testing.T, p *flowProbe, m *flowModel) {
		fault := errors.New("first cursor close")
		p.onClose = func(id flowID) error {
			if id.serial == 2 {
				return fault
			}

			return nil
		}

		outer := m.cursor("outer")
		row := m.save()
		for attempt := range 2 {
			inner := m.cursor("inner")
			m.record("EOF", inner)
			m.resume(row)
			if attempt == 0 {
				m.mark("report")
			}
		}

		m.mark("resume")
		m.record("EOF", outer)
		m.resume(flowBoundary{})
		m.mark("out")
		p.succeed(t, m, runtime.Int(1), []error{fault}, p.rows("outer", 1), p.rows("inner", 1))

		// A fault at CLOSE routes through a prelude back to that same
		// instruction. The empty visit owes nothing. The retry owes a
		// different cursor, even though it uses both PCs again.
		first, next := p.issued[1], p.issued[2]
		stale := next.id
		stale.serial = first.id.serial
		rejectFlowSurvivor(t, m, p.trace, "EOF", next.id, stale)

		pc := first.closedAt
		code := m.program.Bytecode
		if pc < 0 || pc >= len(code) || next.closedAt != pc || code[pc].Opcode != bytecode.OpClose {
			t.Fatalf("expected one CLOSE site, got %d and %d", pc, next.closedAt)
		}

		for _, region := range m.program.CatchTable {
			if region[0] <= pc && pc <= region[1] && region[2] >= 0 && region[2] < len(code)-1 {
				jump := code[region[2]+1]
				if jump.Opcode == bytecode.OpJump && int(jump.Operands[0]) == pc {
					return
				}
			}
		}

		t.Fatalf("no recovery edge back to CLOSE at %d", pc)
	})
}

func TestOwnershipFlowProtectedHost(t *testing.T) {
	const query = `LET rows = (FOR a IN @outer
		LET values = (FOR b IN @inner LET v = failx()? RETURN markx('caught', v == NONE))
		RETURN markx('resume', values[0]))
		RETURN markx('out', rows[0])`
	flowLevels(t, query, 2, func(t *testing.T, p *flowProbe, m *flowModel) {
		m.site(bytecode.OpProtectedHCall, "failx")
		outer := m.cursor("outer")
		row := m.save()
		inner := m.cursor("inner")
		m.mark("fail")
		m.mark("caught")
		m.record("EOF", inner)
		m.resume(row)
		m.mark("resume")
		m.record("EOF", outer)
		m.resume(flowBoundary{})
		m.mark("out")
		p.succeed(t, m, runtime.True, nil, p.rows("outer", 1), p.rows("inner", 1), flowFailure(p, errors.New("work")))
	})
}

func TestOwnershipFlowRecursiveUnwind(t *testing.T) {
	const query = `FUNC scanx(n) => (FOR x IN @src RETURN n > 0 ? scanx(n-1) : failx())
		LET res = (FOR a IN @outer LET v = scanx(2)? RETURN markx('caught', v == NONE))
		RETURN markx('out', res[0])`
	flowLevels(t, query, 4, func(t *testing.T, p *flowProbe, m *flowModel) {
		m.site(bytecode.OpProtectedCall, "scanx")
		outer := m.cursor("outer")
		caller := m.save()
		var inner flowID
		for range 3 {
			m.call("scanx")
			inner = m.cursor("src")
		}

		m.mark("fail")
		m.resume(caller)
		m.mark("caught")
		m.record("EOF", outer)
		m.resume(flowBoundary{})
		m.mark("out")
		p.succeed(t, m, runtime.True, nil, p.rows("outer", 1), p.rows("src", 1), flowFailure(p, errors.New("work")))

		wrong := inner
		wrong.frame.depth--
		rejectFlowSurvivor(t, m, p.trace, "fail", inner, wrong)
	})
}

func TestOwnershipFlowFrameReplacement(t *testing.T) {
	const query = `FUNC leafx(h) => (FOR y IN @inner
			LET value = markx('use', h) RETURN @fault ? failx() : value)
		FUNC forwardx() { LET h = keepx('H') RETURN leafx(h) }
		LET rows = (FOR a IN @outer LET v = forwardx()?
			RETURN markx('resume', v == NONE ? 'caught' : v[0]))
		RETURN markx('out', rows[0])`
	for _, path := range []string{"return", "unwind"} {
		t.Run(path, func(t *testing.T) {
			flowLevels(t, query, 3, func(t *testing.T, p *flowProbe, m *flowModel) {
				level := compiler.OptimizationLevel(m.program.Metadata.OptimizationLevel)
				assertTailCallCandidate(t, p.vm, level, "forwardx", "leafx", true)

				outer := m.cursor("outer")
				caller := m.save()
				m.call("forwardx")
				m.open("H", flowPublished, bytecode.OpHCall, "keepx")
				if level != compiler.None {
					m.resume(caller)
				}

				m.call("leafx")
				inner := m.cursor("inner")
				m.mark("use")
				want := runtime.String("H")
				if path == "unwind" {
					m.mark("fail")
					want = runtime.String("caught")
				} else {
					m.record("EOF", inner)
				}

				m.resume(caller)
				m.mark("resume")
				m.record("EOF", outer)
				m.resume(flowBoundary{})
				m.mark("out")
				p.succeed(t, m, want, nil, p.rows("outer", 1), p.rows("inner", 1),
					WithParam("fault", runtime.Boolean(path == "unwind")), flowFailure(p, errors.New("leaf")))
			})
		})
	}
}

func flowLevels(t *testing.T, query string, limit int, run func(*testing.T, *flowProbe, *flowModel)) {
	t.Helper()

	for _, level := range optimizationLevels {
		t.Run(level.String(), func(t *testing.T) {
			p, m := newFlowProbe(t, level, query, limit, PanicRecover)
			run(t, p, m)
		})
	}
}

func flowFailure(p *flowProbe, work error) EnvironmentOption {
	return WithFunction("failx", func(context.Context, ...runtime.Value) (runtime.Value, error) {
		p.record("fail", flowID{frame: p.frame()})

		return nil, work
	})
}
