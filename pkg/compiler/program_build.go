package compiler

import (
	"github.com/MontFerret/ferret/v2/pkg/bytecode"
	"github.com/MontFerret/ferret/v2/pkg/compiler/internal/optimization"
	"github.com/MontFerret/ferret/v2/pkg/source"
)

func buildProgram(visitor *Visitor, src source.Source, level optimization.Level) (*bytecode.Program, error) {
	var udfs []bytecode.UDF

	if visitor.Session.Program.UDFs != nil {
		udfs = visitor.Session.Program.UDFs.Metadata()
	}

	registers := visitor.Session.Function.Registers.Size()

	for _, udf := range udfs {
		if udf.Registers > registers {
			registers = udf.Registers
		}
	}

	catches, rethrows := visitor.Session.Program.CatchTable.Resolve(visitor.Session.Program.Emitter)
	program := &bytecode.Program{
		ISAVersion: bytecode.Version,
		Functions: bytecode.Functions{
			Host:        visitor.Session.Program.HostFunctions.All(),
			UserDefined: udfs,
		},
		Metadata: bytecode.Metadata{
			CompilerVersion:        Version,
			RethrowHandlers:        rethrows,
			OptimizationLevel:      int(level),
			AggregatePlans:         visitor.Session.Program.AggregatePlans(),
			AggregateSelectorSlots: visitor.Session.Program.Emitter.AggregateSelectorSlots(),
			CallArgumentSpans:      visitor.Session.Program.Emitter.CallArgumentSpans(),
			MatchFailTargets:       visitor.Session.Program.Emitter.MatchFailTargets(),
			ManagedLoops:           visitor.Session.Program.Emitter.ManagedLoops(),
			CleanupHandlers:        visitor.Session.Program.Emitter.CleanupHandlers(),
			DebugSpans:             visitor.Session.Program.Emitter.Spans(),
			DebugPoints:            visitor.Session.Program.ResolveDebugPoints(),
			Labels:                 visitor.Session.Program.Emitter.Labels(),
		},
		Source:     src,
		Bytecode:   visitor.Session.Program.Emitter.Bytecode(),
		Constants:  visitor.Session.Function.Symbols.Constants(),
		CatchTable: catches,
		Registers:  registers,
		Params:     visitor.Session.Program.HostParams.Names(),
	}

	program.Metadata.CleanupHandlers = reachableCleanupHandlers(program)

	if err := optimization.Run(program, level); err != nil {
		return nil, err
	}

	normalizeProgramSpans(program)

	return program, nil
}

// reachableCleanupHandlers keeps the WAITFOR cleanup markers that the catch
// table reaches. Inserting an instruction ahead of an already recorded catch
// entry (for example SORT in a nested FOR) shifts the handler but not the
// entry. The shape recognition these markers replace did not match such a
// handler either, so dropping its marker keeps the program's behavior.
func reachableCleanupHandlers(program *bytecode.Program) []bytecode.CleanupHandler {
	handlers := program.Metadata.CleanupHandlers
	if len(handlers) == 0 {
		return handlers
	}

	probe := *program
	probe.Metadata.ManagedLoops = nil
	kept := make([]bytecode.CleanupHandler, 0, len(handlers))

	for _, handler := range handlers {
		probe.Metadata.CleanupHandlers = []bytecode.CleanupHandler{handler}
		if bytecode.ValidateManagedMetadata(&probe) == nil {
			kept = append(kept, handler)
		}
	}

	return kept
}
