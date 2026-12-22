package vm

import (
	"slices"
	"strings"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/bytecode"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

// At the common checkpoint the publication comes from different opening
// sites, while two possible cursor producers share one site and generation.
func TestOwnershipFlowJoin(t *testing.T) {
	const query = `LET picked = @left ? leftx('L') : rightx('R')
		LET src = @left ? @a : @b
		LET rows = (FOR y IN src
			LET v = (FOR x IN @loan LIMIT 1
				LET n = count(@inner)
				RETURN markx('join', picked))
			RETURN markx('resume', v[0]))
		RETURN markx('after', rows[0])`
	for _, side := range []string{"L", "R"} {
		t.Run(side, func(t *testing.T) {
			flowLevels(t, query, 3, func(t *testing.T, p *flowProbe, m *flowModel) {
				chosen, other := "leftx", "rightx"
				src, unselected := "a", "b"
				if side == "R" {
					chosen, other = other, chosen
					src, unselected = unselected, src
				}

				pub := m.open(side, flowPublished, bytecode.OpHCall, chosen)
				outer := m.open(src, flowPrivate, bytecode.OpIter, "src")
				m.open("loan", flowLoan, bytecode.OpIter, "@loan")
				row := m.save()
				scan := m.open("inner", flowPrivate, bytecode.OpHCall, "count")
				m.record("EOF", scan)
				m.resume(row)
				m.mark("join")
				m.mark("resume")
				m.record("EOF", outer)
				m.resume(flowBoundary{})
				m.mark("after")

				lent := &flowCursor{rows: 4}
				loan := &flowSource{Value: runtime.String("loan"), probe: p, loan: lent}
				p.succeed(t, m, runtime.String(side), nil, WithParam("left", runtime.Boolean(side == "L")),
					WithFunction("leftx", p.keep), WithFunction("rightx", p.keep),
					WithParam("loan", loan), p.rows("a", 1), p.rows("b", 1), p.rows("inner", 1))

				if _, _, err := lent.Next(t.Context()); err != nil {
					t.Fatalf("lender lost its cursor: %v", err)
				}

				wrong := pub
				wrong.site = m.site(bytecode.OpHCall, other)
				rejectFlowSurvivor(t, m, p.trace, "join", pub, wrong)
				wrong = outer
				wrong.producer = unselected
				rejectFlowSurvivor(t, m, p.trace, "join", outer, wrong)
			})
		})
	}
}

// Miswire the actual backing actions of two test producers. Both variants
// return 5, both backing handles are released once, and neither leaks. Only
// the correct one keeps the outer backing alive through the trigger.
func TestOwnershipFlowBalancedRelease(t *testing.T) {
	const query = `RETURN WAITFOR EVENT 'a' IN @a TRIGGER (
		LET v = (WAITFOR EVENT 'b' IN @b)
		markx('resume')
	)`
	for _, mode := range []string{"correct", "swapped"} {
		t.Run(mode, func(t *testing.T) {
			flowLevels(t, query, 2, func(t *testing.T, p *flowProbe, m *flowModel) {
				m.wait("a")
				outer := m.save()
				m.wait("b")
				m.resume(outer)
				m.mark("resume")
				m.resume(flowBoundary{})
				m.success()

				observe := func(name string, target int) EnvironmentOption {
					if mode == "swapped" {
						target = 1 - target
					}

					return flowSubscription(name, func() runtime.Stream {
						p.issue(name)
						s := newStrictObservable(runtime.NewValueMessage(runtime.Int(5)))

						return &traversalSubscription{s.stream, func() error { return p.issued[target].Close() }}
					})
				}
				root, panicValue, err := p.run(t, t.Context(), observe("a", 0), observe("b", 1))
				if err != nil || panicValue != nil || root != runtime.Int(5) || len(p.reports) != 0 {
					t.Fatalf("control did not finish normally: root=%v panic=%v err=%v reports=%v", root, panicValue, err, p.reports)
				}

				if len(p.issued) != 2 || p.issued[0].closes != 1 || p.issued[1].closes != 1 || len(p.trace) != len(m.want) {
					t.Fatalf("unbalanced control: %v", p.trace)
				}

				if mode == "correct" {
					p.verify(t, m)

					return
				}

				err = m.check(p.trace)
				if err == nil || !strings.Contains(err.Error(), "got release a#1") || !strings.Contains(err.Error(), "want release b#2") {
					t.Fatalf("expected wrong release, got %v, trace %v", err, p.trace)
				}

				t.Logf("balanced counts rejected: %v", err)
			})
		})
	}
}

// Change just one field in a single observed snapshot. Event identities,
// depths and the entire release history still agree with the contract.
func rejectFlowSurvivor(t *testing.T, m *flowModel, trace []flowStep, action string, original, replaced flowID) {
	t.Helper()

	i := slices.IndexFunc(trace, func(s flowStep) bool { return s.action == action && slices.Contains(s.live, original) })
	if i < 0 {
		t.Fatalf("missing survivor %s at %s", original, action)
	}

	wrong := slices.Clone(trace)
	wrong[i].live = slices.Clone(trace[i].live)
	wrong[i].live[slices.Index(trace[i].live, original)] = replaced
	err := m.check(wrong)
	if err == nil || !strings.Contains(err.Error(), "survivors") {
		t.Fatalf("expected survivor mismatch, got %v", err)
	}

	t.Logf("equal-depth substitution rejected: %v", err)
}
