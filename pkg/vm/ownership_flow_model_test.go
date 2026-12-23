package vm

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/bytecode"
)

// The model follows the source scenario. It never examines the VM's guards,
// register ownership, catch selection, or the producer log to decide what exits.
type (
	flowFrame struct {
		function string
		depth    int
	}

	flowID struct {
		producer string
		frame    flowFrame
		site     int
		serial   int
	}

	flowStep struct {
		action string
		live   []flowID
		id     flowID
	}

	flowOwner int

	flowBoundary struct {
		frame flowFrame
		saved []flowID
	}

	flowModel struct {
		t       *testing.T
		program *bytecode.Program
		query   string
		frame   flowFrame
		live    []flowID
		owner   map[flowID]flowOwner
		want    []flowStep
	}
)

const (
	flowPrivate flowOwner = iota
	flowPublished
	flowLoan
)

func newFlowModel(t *testing.T, program *bytecode.Program, query string) *flowModel {
	return &flowModel{t: t, program: program, query: query, owner: make(map[flowID]flowOwner)}
}

func (id flowID) String() string {
	name := id.frame.function
	if name == "" {
		name = "main"
	}

	if id.serial == 0 {
		return fmt.Sprintf("%s/%d", name, id.frame.depth)
	}

	return fmt.Sprintf("%s#%d@%d[%s/%d]", id.producer, id.serial, id.site, name, id.frame.depth)
}

func (s flowStep) String() string {
	return fmt.Sprintf("%s %s (live %v)", s.action, s.id, s.live)
}

// Resolve a source anchor to a concrete PC after optimization.
// A missing or ambiguous site invalidates the fixture.
func (m *flowModel) site(op bytecode.Opcode, token string) int {
	m.t.Helper()

	pc := -1
	for i, inst := range m.program.Bytecode {
		if inst.Opcode != op {
			continue
		}

		if i >= len(m.program.Metadata.DebugSpans) {
			m.t.Fatalf("missing source span for %v at %d", op, i)
		}

		span := m.program.Metadata.DebugSpans[i]
		if span.Start < 0 || span.End > len(m.query) || span.Start >= span.End {
			continue
		}

		source := m.query[span.Start:span.End]
		if source != token && !(op == bytecode.OpStreamGroup && strings.HasPrefix(source, token+" ")) {
			continue
		}

		if pc >= 0 {
			m.t.Fatalf("ambiguous %v site %q at %d and %d", op, token, pc, i)
		}

		pc = i
	}

	if pc < 0 {
		m.t.Fatalf("missing %v site %q in %s", op, token, m.query)
	}

	return pc
}

func (m *flowModel) open(name string, owner flowOwner, op bytecode.Opcode, token string) flowID {
	id := flowID{producer: name, frame: m.frame, site: m.site(op, token), serial: len(m.owner) + 1}
	m.live = append(m.live, id)
	m.owner[id] = owner
	m.record("open", id)

	return id
}

func (m *flowModel) cursor(name string) flowID {
	return m.open(name, flowPrivate, bytecode.OpIter, "@"+name)
}

func (m *flowModel) wait(name string) {
	m.open(name, flowPrivate, bytecode.OpStream, "@"+name)
}

func (m *flowModel) publish(id flowID) {
	if !slices.Contains(m.live, id) || m.owner[id] != flowPrivate || id.frame != m.frame {
		m.t.Fatalf("invalid model publication of %s from %v", id, m.live)
	}

	m.owner[id] = flowPublished
}

func (m *flowModel) call(function string) {
	m.frame = flowFrame{function, m.frame.depth + 1}
}

func (m *flowModel) save() flowBoundary {
	return flowBoundary{m.frame, slices.Clone(m.live)}
}

// Return, catch, retry and early loop exit all preserve the private duties
// of the continuation. Publications made since entry survive as well.
func (m *flowModel) resume(to flowBoundary) {
	if len(m.live) < len(to.saved) || !slices.Equal(m.live[:len(to.saved)], to.saved) {
		m.t.Fatalf("model lost the continuation's resources %v from %v", to.saved, m.live)
	}

	for i := len(m.live) - 1; i >= len(to.saved); i-- {
		id := m.live[i]
		if m.owner[id] == flowPrivate {
			m.release(id)
		}
	}

	m.frame = to.frame
}

func (m *flowModel) release(id flowID) {
	i := slices.Index(m.live, id)
	if i < 0 || m.owner[id] == flowLoan {
		m.t.Fatalf("invalid model release of %s from %v", id, m.live)
	}

	m.live = slices.Delete(m.live, i, i+1)
	m.record("release", id)
}

func (m *flowModel) drain() {
	for i := len(m.live) - 1; i >= 0; i-- {
		if id := m.live[i]; m.owner[id] == flowPublished {
			m.release(id)
		}
	}
}

func (m *flowModel) success() {
	for _, id := range m.live {
		if m.owner[id] == flowPrivate {
			m.t.Fatalf("model handed off private resource %v", id)
		}
	}

	m.record("returned", flowID{})
	m.record("VM closed", flowID{})
	m.drain()
	m.record("disposed", flowID{})
	m.record("closed again", flowID{})
}

func (m *flowModel) failure(report bool) {
	m.resume(flowBoundary{})
	m.drain()
	if report {
		m.record("report", flowID{})
	}

	m.record("failed", flowID{})
	m.record("VM closed", flowID{})
}

func (m *flowModel) mark(label string) {
	m.record(label, flowID{frame: m.frame})
}

func (m *flowModel) record(action string, id flowID) {
	m.want = append(m.want, flowStep{action: action, id: id, live: slices.Clone(m.live)})
}

func (m *flowModel) check(got []flowStep) error {
	for i, want := range m.want {
		if i >= len(got) {
			return fmt.Errorf("missing step %d: %v", i, want)
		}

		have := got[i]
		if have.action != want.action || have.id != want.id {
			return fmt.Errorf("step %d: got %s, want %s", i, have, want)
		}

		if !slices.Equal(have.live, want.live) {
			return fmt.Errorf("step %d %s: survivors %v, want %v", i, have.action, have.live, want.live)
		}
	}

	if len(got) > len(m.want) {
		return fmt.Errorf("unexpected step %d: %v", len(m.want), got[len(m.want)])
	}

	return nil
}
