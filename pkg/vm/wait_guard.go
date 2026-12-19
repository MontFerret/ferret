package vm

import (
	"context"

	"github.com/MontFerret/ferret/v2/pkg/bytecode"
	"github.com/MontFerret/ferret/v2/pkg/internal/ownership"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/vm/internal/data"
)

func (s *execState) openWait(ctx context.Context, pc int, dst bytecode.Operand, source runtime.Observable, subscription runtime.Subscription) error {
	if err := ownership.Cancellation(ctx); err != nil {
		return err
	}

	scope := &ownership.StreamScope{CursorScope: ownership.CursorScope{Context: ctx, Permit: s.execution.OwnershipPermit()}}
	opened, err := runtime.OpenScopedStream(scope, ctx, source, subscription)
	if err != nil {
		return streamSetupFailure(ctx, err, scope.Rollback())
	}

	s.guardWait(pc, dst, data.NewManagedStream(opened))

	return ownership.Cancellation(ctx)
}

func (s *execState) openGroupWait(ctx context.Context, pc int, dst bytecode.Operand, names, options runtime.Value) error {
	descriptors, err := coerceStreamGroupDescriptors(ctx, s.registers[dst], names, options)
	if err != nil {
		return err
	}

	// Bind on the VM goroutine, before any setup worker can use the permit.
	group, err := openStreamGroup(ctx, s.execution.OwnershipPermit(), descriptors)
	if err != nil {
		return err
	}

	s.guardWait(pc, dst, group)

	return nil
}

func (s *execState) guardWait(pc int, dst bytecode.Operand, stream waitStream) {
	s.guards = append(s.guards, resourceGuard{wait: stream, depth: s.frames.Len(), start: pc, reg: dst})
	s.writeBorrowedRegister(dst, stream)
}

func (s *execState) readWait(dst bytecode.Operand, stream data.StreamIterable, reader data.IteratorState) bool {
	if len(s.guards) == 0 {
		return false
	}

	g := &s.guards[len(s.guards)-1]
	if g.depth != s.frames.Len() || g.wait != stream {
		return false
	}

	g.reader = reader
	g.reg = dst
	s.writeBorrowedRegister(dst, reader)

	return true
}

func (s *execState) takeWait(value runtime.Value) waitStream {
	if len(s.guards) == 0 {
		return nil
	}

	g := &s.guards[len(s.guards)-1]
	if value == nil || g.wait == nil || g.depth != s.frames.Len() || (g.wait != value && g.reader != value) {
		return nil
	}

	if payload := s.stopReaders(g); payload != nil {
		panic(payload)
	}

	return s.popGuard().wait
}

func (s *execState) stopReaders(g *resourceGuard) any {
	switch reader := g.reader.(type) {
	case *data.ClosableIterator:
		// OpenedStream's cursor only cancels the local read. Settlement
		// and any release failure belong to the guard's stream.
		_ = reader.Close()
	case *data.StreamGroupIterator:
		payload := reader.StopReaders()
		if payload != nil && s.execution.readerPanicPC == 0 {
			// A late Read panic belongs to the group, even if the VM has
			// moved to a handler or unwound the frame that opened it.
			s.execution.readerPanicPC = s.toRuntimePC(g.start)
		}

		return payload
	}

	return nil
}

// Revoke admission before joining terminal readers. If work already
// panicked, preserve its payload. Otherwise propagate a Read panic that
// raced cancellation or early exit.
func (s *execState) stopWaitReaders() any {
	s.execution.permit.Revoke()

	var payload any
	for i := len(s.guards) - 1; i >= 0; i-- {
		if p := s.stopReaders(&s.guards[i]); payload == nil {
			payload = p
		}
	}

	return payload
}
