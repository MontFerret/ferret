package vm

import (
	"context"
	"github.com/MontFerret/ferret/v2/pkg/bytecode"
	"github.com/MontFerret/ferret/v2/pkg/internal/lifetime"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/vm/internal/data"
)

type (
	guard struct {
		depth, start, end int
		reg               bytecode.Operand
		it                *traversal
	}
	traversal struct {
		data.Iterator
		scope *lifetime.Boundary
	}
)

func (it *traversal) Next(context.Context) error { return it.Iterator.Next(it.scope) }

func (it *traversal) end() error {
	h := it.scope
	it.Iterator = data.Iterator{}
	it.scope = nil
	return h.End()
}

// Only structured compiler output with a unique matching close is evaluated.
// Build the interval once, outside normal dispatch.
func traversalEnds(code []bytecode.Instruction) map[int]int {
	var ends map[int]int
	var stack []int
	for pc, inst := range code {
		switch inst.Opcode {
		case bytecode.OpIter:
			stack = append(stack, pc)
		case bytecode.OpClose:
			if len(stack) == 0 {
				continue
			}
			start := stack[len(stack)-1]
			if code[start].Operands[0] != inst.Operands[0] {
				continue
			}
			if ends == nil {
				ends = make(map[int]int)
			}
			ends[start] = pc
			stack = stack[:len(stack)-1]
		}
	}
	return ends
}

func (s *execState) iterate(ctx context.Context, src runtime.Iterable, pc int, dst bytecode.Operand) (err error) {
	end, ok := s.ends[pc]
	if !ok {
		return runtime.Error(runtime.ErrInvalidOperation, "unverified traversal exit")
	}
	it := new(traversal)
	_, it.scope = lifetime.Open(ctx, false)
	if it.scope == nil {
		return runtime.Error(runtime.ErrInvalidOperation, "unmanaged traversal")
	}
	s.guards = append(s.guards, guard{s.frames.Len(), pc, end, dst, it})
	iter, err := src.Iterate(it.scope)
	if err != nil {
		return lifetime.Join(err, s.popGuard())
	}
	it.Iterator = *data.NewIterator(iter)
	s.writeProducedRegister(dst, it)
	return nil
}

func (s *execState) popGuard() error {
	i := len(s.guards) - 1
	it := s.guards[i].it
	s.guards[i] = guard{}
	s.guards = s.guards[:i]
	return it.end()
}

func (s *execState) closeGuard(pc int, dst bytecode.Operand) (bool, error) {
	if n := len(s.guards); n > 0 {
		g := s.guards[n-1]
		if g.depth == s.frames.Len() && g.end == pc && g.reg == dst {
			return true, s.popGuard()
		}
	}
	return false, nil
}

// A recovery may skip CLOSE. Retain only guards spanning the continuation.
func (s *execState) unwind(depth, pc int) {
	for len(s.guards) > 0 {
		g := s.guards[len(s.guards)-1]
		if g.depth < depth || g.depth == depth && pc > g.start && pc <= g.end {
			return
		}
		s.cleanup = lifetime.Join(s.cleanup, s.popGuard())
	}
}
