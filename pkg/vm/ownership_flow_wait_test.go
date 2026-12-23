package vm

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"

	"github.com/MontFerret/ferret/v2/pkg/bytecode"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

// The two factories run concurrently. Give each a turn to finish commit
// before allowing the next factory to return. The first arm to deliver a
// message is independent of declaration order and commit order.
func TestOwnershipFlowGroup(t *testing.T) {
	for _, mode := range []string{"ANY", "ALL"} {
		for _, order := range [][2]string{{"a", "b"}, {"b", "a"}} {
			t.Run(mode+"/"+order[0]+"-first", func(t *testing.T) {
				value, want := "v", runtime.Int(2)
				if mode == "ALL" {
					value, want = "v[0]*10 + v[1]", 12
				}

				query := "LET v = (WAITFOR EVENT " + mode + " { 'a' IN @a WHEN markx('between') 'b' IN @b } TRIGGER (markx('ready'))) RETURN markx('joined'," + value + ")"
				flowLevels(t, query, 2, func(t *testing.T, p *flowProbe, m *flowModel) {
					var b flowID
					for _, name := range order {
						arm := m.open(name, flowPrivate, bytecode.OpStreamGroup, "EVENT "+mode)
						if name == "b" {
							b = arm
						}
					}

					m.mark("ready")
					if mode == "ALL" {
						m.release(b)
						m.mark("between")
					}

					m.resume(flowBoundary{})
					m.mark("joined")
					synctest.Test(t, func(t *testing.T) {
						p.succeed(t, m, want, nil, flowGroupArms(p, mode, order[0])...)
					})
				})
			})
		}
	}
}

// A catch inside the trigger must leave the wait ready to read. A failure
// escaping its predicate instead retires both operations before fallback.
func TestOwnershipFlowWaitRecovery(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		want       runtime.Int
	}{
		{"inside", `TRIGGER (LET v = (FOR x IN @inner RETURN failx())? markx('resume'))`, 5},
		{"outside", `WHEN (FOR x IN @inner RETURN failx()) == [] TRIGGER () ON ERROR RETURN markx('fallback', 9)`, 9},
	} {
		t.Run(tc.name, func(t *testing.T) {
			query := "LET e = (WAITFOR EVENT 'tick' IN @watch " + tc.body + ") RETURN markx('out', e)"
			flowLevels(t, query, 2, func(t *testing.T, p *flowProbe, m *flowModel) {
				work, cursor, stream := errors.New("work"), errors.New("cursor"), errors.New("stream")
				p.onClose = func(id flowID) error {
					if id.producer == "inner" {
						return cursor
					}

					if tc.name == "outside" {
						return stream
					}

					return nil
				}

				m.wait("watch")
				wait := m.save()
				m.cursor("inner")
				m.mark("fail")
				m.resume(wait)
				m.mark("report")

				reports := []error{cursor}
				if tc.name == "inside" {
					m.mark("resume")
					m.resume(flowBoundary{})
				} else {
					m.resume(flowBoundary{})
					m.mark("report")
					reports = append(reports, stream)
					m.mark("fallback")
				}

				m.mark("out")
				p.succeed(t, m, tc.want, reports, p.rows("inner", 1), p.events("watch", runtime.NewValueMessage(runtime.Int(5))), flowFailure(p, work))
			})
		})
	}
}

// At capacity a loan can still be read. A fresh subscription must be
// refused before its factory starts. Both paths preserve the surrounding row.
func TestOwnershipFlowWaitTimeout(t *testing.T) {
	const query = `LET pub = keepx('P')
		LET rows = (FOR x IN @outer
			LET v = (WAITFOR EVENT 'tick' IN @watch TIMEOUT 1s
				ON TIMEOUT RETURN markx('timeout', pub))
				ON ERROR RETURN markx('refused', 8)
			RETURN markx('resume', v))
		RETURN markx('out', rows[0])`
	for _, tc := range []struct {
		name  string
		limit int
	}{
		{"fresh", 3},
		{"loan", 2},
		{"refused", 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			flowLevels(t, query, tc.limit, func(t *testing.T, p *flowProbe, m *flowModel) {
				m.open("P", flowPublished, bytecode.OpHCall, "keepx")
				outer := m.cursor("outer")
				row := m.save()
				m.mark("grant")
				var want runtime.Value = runtime.String("P")
				if tc.name == "refused" {
					m.mark("refused")
					want = runtime.Int(8)
				} else {
					if tc.name == "loan" {
						m.open("watch", flowLoan, bytecode.OpStream, "@watch")
					} else {
						m.wait("watch")
					}

					m.resume(row)
					m.mark("timeout")
				}

				m.mark("resume")
				m.record("EOF", outer)
				m.resume(flowBoundary{})
				m.mark("out")
				synctest.Test(t, func(t *testing.T) {
					stream := &flowStream{queue: make(chan runtime.Message)}
					watch := &waitDeclaration{runtime.String("watch"), func(context.Context) (runtime.StreamGrant, error) {
						p.record("grant", flowID{frame: p.frame()})
						if tc.name == "loan" {
							stream.flowTicket = p.issue("watch")

							return runtime.BorrowedStream(stream), nil
						}

						return runtime.FreshStream(func(context.Context) (runtime.Stream, error) {
							stream.flowTicket = p.issue("watch")

							return stream, nil
						}), nil
					}}
					p.succeed(t, m, want, nil, p.rows("outer", 1), WithParam("watch", watch))
					if tc.name != "refused" && (stream.reader == nil || stream.reader.Err() == nil) {
						t.Fatal("timed-out reader still active or never started")
					}
				})
			})
		})
	}
}

// Each trigger publishes a host resource. A destination belongs to the
// builder until population succeeds. Publications survive the retry.
func TestOwnershipFlowWaitRetry(t *testing.T) {
	const query = `LET rows = (FOR x IN @outer
		LET e = (WAITFOR EVENT 'tick' IN @watch
			WHEN markx('accepted', reverse(@src)[0] == 7)
			TRIGGER (keepx('H')) ON ERROR RETRY 1 OR RETURN 9)
		RETURN markx('resume', e))
		RETURN markx('out', rows[0])`
	for _, failAt := range []string{"write", "close"} {
		t.Run(failAt, func(t *testing.T) {
			flowLevels(t, query, 6, func(t *testing.T, p *flowProbe, m *flowModel) {
				work, rollback, closeErr := errors.New("write"), errors.New("rollback"), errors.New("subscription")
				writes := 0
				src := &constructionList{runtime.NewArrayWith(runtime.Int(7)), runtime.ManagedDestination(func(context.Context) (runtime.List, error) {
					dst := p.issue("destination")
					list := &hookedDestination{runtime.NewArray(1), func(context.Context) error {
						writes++
						if writes == 1 && failAt == "write" {
							return work
						}

						return nil
					}}

					return &builtList{list, dst.Close}, nil
				})}
				p.onClose = func(id flowID) error {
					if writes == 1 {
						if id.producer == "destination" {
							return rollback
						}

						if id.producer == "watch" {
							return closeErr
						}
					}

					return nil
				}

				var reports []error
				outer := m.cursor("outer")
				row := m.save()
				for attempt := range 2 {
					m.wait("watch")
					m.open("H", flowPublished, bytecode.OpHCall, "keepx")
					build := m.save()
					dst := m.open("destination", flowPrivate, bytecode.OpHCall, "reverse")
					if attempt == 0 && failAt == "write" {
						m.resume(build)
						m.mark("report")
						m.resume(row)
						m.mark("report")
						reports = []error{rollback, closeErr}

						continue
					}

					m.publish(dst)
					m.mark("accepted")
					m.resume(row)
				}

				m.mark("resume")
				m.record("EOF", outer)
				m.resume(flowBoundary{})
				m.mark("out")
				p.succeed(t, m, runtime.Int(5), reports, p.rows("outer", 1), WithParam("src", src), p.events("watch", runtime.NewValueMessage(runtime.Int(5))))
				if writes != 2 {
					t.Fatalf("destination writes = %d, want 2", writes)
				}
			})
		})
	}
}

func flowGroupArms(p *flowProbe, mode, first string) []EnvironmentOption {
	ready := make(chan struct{})
	a, b := make(chan runtime.Message, 1), make(chan runtime.Message, 1)
	b <- runtime.NewValueMessage(runtime.Int(2))
	p.onClose = func(id flowID) error {
		if mode == "ALL" && id.producer == "b" {
			a <- runtime.NewValueMessage(runtime.Int(1))
		}

		return nil
	}

	arm := func(name string, queue chan runtime.Message) EnvironmentOption {
		return flowSubscription(name, func() runtime.Stream {
			if name == first {
				defer close(ready)
			} else {
				<-ready
				synctest.Wait()
			}

			return &flowStream{flowTicket: p.issue(name), queue: queue}
		})
	}

	return []EnvironmentOption{arm("a", a), arm("b", b)}
}

func flowSubscription(name string, open func() runtime.Stream) EnvironmentOption {
	return WithParam(name, &waitDeclaration{runtime.String(name), func(context.Context) (runtime.StreamGrant, error) {
		return runtime.FreshStream(func(context.Context) (runtime.Stream, error) {
			return open(), nil
		}), nil
	}})
}
