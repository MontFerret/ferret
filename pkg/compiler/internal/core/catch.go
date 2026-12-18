package core

import (
	"github.com/MontFerret/ferret/v2/pkg/bytecode"
)

type (
	CatchJumpMode int

	// CatchStack records protected regions as emitter anchors while lowering.
	// Clauses can insert instructions ahead of a region after it is recorded,
	// so regions resolve to catch-table entries only when the program is built.
	CatchStack struct {
		entries []catchRegion
	}

	catchRegion struct {
		start   Anchor
		end     Anchor
		handler Anchor
		// resumeAtEnd sends a caught failure to the region's last instruction
		// instead of a separate handler.
		resumeAtEnd bool
	}
)

const (
	CatchJumpModeNone CatchJumpMode = iota
	CatchJumpModeEnd
)

func NewCatchStack() *CatchStack {
	return &CatchStack{
		entries: make([]catchRegion, 0),
	}
}

// Push records a region that covers the instructions from start up to the
// end boundary and sends a caught failure to the handler boundary. Push a
// region after every region nested in it: lookup takes the first entry that
// covers the failing instruction.
func (cs *CatchStack) Push(start, end, handler Anchor) {
	cs.entries = append(cs.entries, catchRegion{start: start, end: end, handler: handler})
}

// PushResumeAtEnd records a region whose caught failure resumes at the
// region's last instruction.
func (cs *CatchStack) PushResumeAtEnd(start, end Anchor) {
	cs.entries = append(cs.entries, catchRegion{start: start, end: end, resumeAtEnd: true})
}

// Resolve returns the catch table for the emitter's current code, with
// inclusive ranges, in push order.
func (cs *CatchStack) Resolve(emitter *Emitter) []bytecode.Catch {
	table := make([]bytecode.Catch, 0, len(cs.entries))

	for _, region := range cs.entries {
		start := emitter.AnchorPosition(region.start)
		end := emitter.AnchorPosition(region.end) - 1

		if end < start {
			PanicInvariantf("empty catch region at pc %d", start)
		}

		handler := end
		if !region.resumeAtEnd {
			handler = emitter.AnchorPosition(region.handler)
		}

		table = append(table, bytecode.Catch{start, end, handler})
	}

	return table
}
