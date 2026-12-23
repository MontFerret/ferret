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
		start    Anchor
		end      Anchor
		handler  Anchor
		loopExit labelID
		rethrow  bool
	}
)

const (
	CatchJumpModeNone CatchJumpMode = iota
	CatchJumpModeKeepResult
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

// PushRethrow records a protected region followed by a guarded CLOSE and
// RETHROW. Its end anchor also marks the start of the cleanup handler.
func (cs *CatchStack) PushRethrow(start, end Anchor) {
	cs.entries = append(cs.entries, catchRegion{start: start, end: end, handler: end, rethrow: true})
}

// PushLoop sends a failure through the same CLOSE and counter resets as BREAK.
func (cs *CatchStack) PushLoop(start, end Anchor, exit Label) {
	cs.entries = append(cs.entries, catchRegion{start: start, end: end, loopExit: exit.id})
}

// Resolve returns inclusive catch ranges in push order and the subset of
// handler positions that perform cleanup before a rethrow.
func (cs *CatchStack) Resolve(emitter *Emitter) ([]bytecode.Catch, []int) {
	var rethrows []int
	table := make([]bytecode.Catch, 0, len(cs.entries))

	for _, region := range cs.entries {
		start := emitter.AnchorPosition(region.start)
		end := emitter.AnchorPosition(region.end) - 1

		if end < start {
			PanicInvariantf("empty catch region at pc %d", start)
		}

		var handler int
		if region.handler.Valid() {
			handler = emitter.AnchorPosition(region.handler)
		} else {
			var ok bool
			handler, ok = emitter.LabelPosition(Label{id: region.loopExit})
			if !ok || handler < start || handler > end {
				PanicInvariantf("missing loop cleanup in catch region at pc %d", start)
			}
		}

		if region.rethrow {
			rethrows = append(rethrows, handler)
		}

		table = append(table, bytecode.Catch{start, end, handler})
	}

	return table, rethrows
}
