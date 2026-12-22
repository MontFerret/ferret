package vm

import (
	"context"
	"errors"
	"io"
	"slices"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/compiler"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/sdk"
	"github.com/MontFerret/ferret/v2/pkg/stdlib"
)

type (
	flowProbe struct {
		vm      *VM
		onClose func(flowID) error
		issued  []*flowTicket
		trace   []flowStep
		reports []error
	}

	flowTicket struct {
		probe    *flowProbe
		id       flowID
		closedAt int
		closes   int
	}

	flowSource struct {
		runtime.Value
		probe *flowProbe
		loan  *flowCursor
		rows  int
	}

	flowCursor struct {
		*flowTicket
		rows int
		pos  int
	}

	flowStream struct {
		*flowTicket
		reader context.Context
		queue  chan runtime.Message
	}
)

func newFlowProbe(t *testing.T, level compiler.OptimizationLevel, query string, limit int, policy PanicPolicy) (*flowProbe, *flowModel) {
	t.Helper()

	program := mustCompileAt(t, level, query)
	p := &flowProbe{}
	p.vm = mustNewVM(t, program, WithResourceLimit(limit), WithPanicPolicy(policy), WithCleanupReporter(p.report))

	return p, newFlowModel(t, program, query)
}

func (s *flowSource) Copy() runtime.Value { return s }

func (s *flowSource) Iterate(context.Context) (runtime.Iterator, error) {
	return nil, errors.New("managed cursor grant bypassed")
}

func (s *flowSource) CursorGrant(context.Context) (runtime.CursorGrant, error) {
	if s.loan != nil {
		s.loan.flowTicket = s.probe.issue(s.String())

		return runtime.BorrowedCursor(s.loan), nil
	}

	return runtime.FreshCursor(func(context.Context) (runtime.Iterator, error) {
		return &flowCursor{flowTicket: s.probe.issue(s.String()), rows: s.rows}, nil
	}), nil
}

func (c *flowCursor) Next(context.Context) (runtime.Value, runtime.Value, error) {
	if c.closes != 0 {
		return nil, nil, errors.New("read from released cursor")
	}

	if c.pos == c.rows {
		c.probe.record("EOF", c.id)

		return nil, nil, io.EOF
	}

	c.pos++

	return runtime.Int(c.pos), runtime.Int(c.pos - 1), nil
}

func (s *flowStream) Read(ctx context.Context) <-chan runtime.Message {
	s.reader = ctx

	return s.queue
}

func (s *flowStream) Close() error {
	if s.reader != nil && s.reader.Err() == nil {
		s.probe.record("released before reader cancellation", s.id)
	}

	return s.flowTicket.Close()
}

func (h *flowTicket) Close() error {
	p := h.probe
	h.closedAt = p.vm.state.pc - 1
	h.closes++
	p.record("release", h.id)
	if p.onClose != nil {
		return p.onClose(h.id)
	}

	return nil
}

func (p *flowProbe) frame() flowFrame {
	frames := &p.vm.state.frames
	if top := frames.Top(); top != nil {
		return flowFrame{top.FnName, frames.Len()}
	}

	return flowFrame{}
}

// Sample the dispatch location only at the producer. The interpreter
// advances its PC before the callback. The release closure keeps that
// exact ticket even after the frame has gone or the site has reopened.
func (p *flowProbe) issue(name string) *flowTicket {
	id := flowID{producer: name, frame: p.frame(), site: p.vm.state.pc - 1, serial: len(p.issued) + 1}
	h := &flowTicket{probe: p, id: id}
	p.issued = append(p.issued, h)
	p.record("open", id)

	return h
}

// Rebuild the physical survivor list from the producers' individual handles.
// A failed or panicking release consumes a handle. Every attempt is recorded.
func (p *flowProbe) record(action string, id flowID) {
	step := flowStep{action: action, id: id}
	for _, h := range p.issued {
		if h.closes == 0 {
			step.live = append(step.live, h.id)
		}
	}

	p.trace = append(p.trace, step)
}

func (p *flowProbe) report(err error) {
	p.reports = append(p.reports, err)
	p.record("report", flowID{})
}

func (p *flowProbe) rows(name string, n int) EnvironmentOption {
	return WithParam(name, &flowSource{Value: runtime.String(name), probe: p, rows: n})
}

func (p *flowProbe) events(name string, messages ...runtime.Message) EnvironmentOption {
	return flowSubscription(name, func() runtime.Stream {
		q := make(chan runtime.Message, len(messages))
		for _, msg := range messages {
			q <- msg
		}

		close(q)

		return &flowStream{flowTicket: p.issue(name), queue: q}
	})
}

func (p *flowProbe) keep(ctx context.Context, args ...runtime.Value) (runtime.Value, error) {
	return sdk.Acquire(ctx, func(context.Context) (runtime.Value, func() error, error) {
		h := p.issue(args[0].String())

		return sdk.NewHostValue(h), h.Close, nil
	})
}

func (p *flowProbe) mark(_ context.Context, args ...runtime.Value) (runtime.Value, error) {
	p.record(args[0].String(), flowID{frame: p.frame()})
	if len(args) == 1 {
		return runtime.True, nil
	}

	if v, ok := args[1].(*sdk.HostValue[*flowTicket]); ok {
		if v.Target().closes != 0 {
			return nil, errors.New("publication already released")
		}

		return runtime.String(v.Target().id.producer), nil
	}

	return args[1], nil
}

func (p *flowProbe) run(t *testing.T, ctx context.Context, opts ...EnvironmentOption) (runtime.Value, any, error) {
	t.Helper()

	env := mustNewEnvironment(t, append(opts, WithNamespace(stdlib.New()), WithFunction("markx", p.mark), WithFunction("keepx", p.keep))...)
	out, payload, err := runWithin(t, ctx, p.vm, env)
	if out == nil {
		p.record("failed", flowID{})
	} else {
		p.record("returned", flowID{})
	}

	requireManaged(t, p.vm.Close())
	p.record("VM closed", flowID{})
	if out == nil {
		return nil, payload, err
	}

	root := out.Root()
	requireManaged(t, out.Close())
	p.record("disposed", flowID{})
	if out.Root() != runtime.None {
		t.Error("disposed result retained its root")
	}

	requireManaged(t, out.Close())
	p.record("closed again", flowID{})

	return root, payload, err
}

func (p *flowProbe) verify(t *testing.T, m *flowModel) {
	t.Helper()

	if err := m.check(p.trace); err != nil {
		t.Fatalf("%v\n%s\ntrace: %v", err, m.query, p.trace)
	}
}

func (p *flowProbe) succeed(t *testing.T, m *flowModel, want runtime.Value, reports []error, opts ...EnvironmentOption) {
	t.Helper()

	m.success()
	value, payload, err := p.run(t, t.Context(), opts...)
	if err != nil || payload != nil || value != want || !slices.Equal(p.reports, reports) {
		t.Errorf("root=%v want %v, panic=%v err=%v reports=%v want %v", value, want, payload, err, p.reports, reports)
	}

	p.verify(t, m)
}
