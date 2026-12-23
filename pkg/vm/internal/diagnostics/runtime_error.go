package diagnostics

import (
	"errors"
	"fmt"

	"github.com/MontFerret/ferret/v2/pkg/bytecode"
	"github.com/MontFerret/ferret/v2/pkg/diagnostics"
	"github.com/MontFerret/ferret/v2/pkg/internal/operator"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/source"
	"github.com/MontFerret/ferret/v2/pkg/vm/internal/frame"
)

const vmStackNotePrefix = "VM stack: "

func NewRuntimeError(
	program *bytecode.Program,
	pc int,
	kind diagnostics.Kind,
	message string,
	label string,
	hint string,
	note string,
	cause error,
) *RuntimeError {
	return newRuntimeErrorWithSpec(program, nil, runtimeDiagnosticSpec{
		Cause:   cause,
		Kind:    kind,
		Span:    SpanAt(program, pc-1),
		Hint:    hint,
		Label:   label,
		Message: message,
		Note:    note,
	})
}

func NewRuntimeErrorSet(size int) *RuntimeErrorSet {
	return &RuntimeErrorSet{
		Diagnostics: *diagnostics.NewDiagnostics[*RuntimeError](size),
	}
}

// WrapRuntimeError preserves a joined failure even when its diagnostic
// would normally reduce the cause to a category.
func WrapRuntimeError(program *bytecode.Program, pc int, callStack []frame.TraceEntry, err error, managed bool) error {
	if err == nil {
		return nil
	}

	primary, aggregate := primaryFailure(err)
	if !managed {
		// Ordinary execution classifies the whole host error. In a managed
		// run, later branches can describe rollback of the failed work.
		primary = err
	}

	if runtimeSet, ok := errors.AsType[*RuntimeErrorSet](primary); ok && runtimeSet != nil {
		return traceRuntimeSet(err, runtimeSet, program, callStack)
	}

	if runtimeError, ok := errors.AsType[*RuntimeError](primary); ok {
		return traceRuntimeError(err, runtimeError, program, callStack)
	}

	var wpErrorSet *WarmupErrorSet

	if aggregate == nil && errors.As(primary, &wpErrorSet) {
		if wpErrorSet.Size() == 1 {
			wer := wpErrorSet.First()
			return ToRuntimeError(program, wer.PC+1, nil, wer.Cause)
		}

		errs := NewRuntimeErrorSet(wpErrorSet.Size())

		for _, wer := range wpErrorSet.Errors() {
			// warmup PCs are zero-based instruction indices (no pre-increment),
			// while ToRuntimeError expects a post-increment pc (see pc-1 usage)
			errs.Add(ToRuntimeError(program, wer.PC+1, nil, wer.Cause))
		}

		return errs
	}

	return describeFailure(program, pc, callStack, primary, aggregate)
}

// WrapRuntimeErrorWithCleanup classifies the primary failure independently of
// cleanup. Preserve the entire original error tree on a newly built diagnostic
// even when classification normally reduces the cause to a category.
func WrapRuntimeErrorWithCleanup(program *bytecode.Program, pc int, callStack []frame.TraceEntry, primary, cleanup error, managed bool) error {
	wrapped := WrapRuntimeError(program, pc, callStack, primary, managed)
	if diagnostic, ok := wrapped.(*RuntimeError); ok && diagnostic != primary {
		diagnostic.Cause = primary
	}

	return errors.Join(wrapped, cleanup)
}

func RuntimeErrorFromPanic(program *bytecode.Program, pc int, callStack []frame.TraceEntry, r any) error {
	cause := fmt.Errorf("panic: %v", r)

	if err, ok := r.(error); ok {
		cause = err
	}

	return newRuntimeErrorWithSpec(program, callStack, runtimeDiagnosticSpec{
		Cause:   cause,
		Kind:    diagnostics.UnexpectedError,
		Span:    SpanAt(program, pc-1),
		Hint:    "This indicates an internal VM bug; please report it with the query and stack context",
		Label:   "panic occurred during VM execution",
		Message: "unexpected runtime panic",
		Note:    panicValueNote(r),
	})
}

func ToRuntimeError(program *bytecode.Program, pc int, callStack []frame.TraceEntry, err error) *RuntimeError {
	if err == nil {
		return nil
	}

	primary, aggregate := primaryFailure(err)

	var runtimeError *RuntimeError
	if errors.As(primary, &runtimeError) {
		if aggregate == nil || runtimeError.Diagnostic == nil {
			return runtimeError
		}

		diagnostic := *runtimeError.Diagnostic
		diagnostic.Cause = aggregate

		return &RuntimeError{Diagnostic: &diagnostic}
	}

	return describeFailure(program, pc, callStack, primary, aggregate)
}

// primaryFailure finds the first work branch for managed diagnostics and
// returns the original aggregate, when present, for errors.Is/As in both modes.
func primaryFailure(err error) (error, error) {
	switch e := err.(type) {
	case *operator.ZeroDivisorError:
		// The category and operation identify one failure.
		return err, nil
	case *RuntimeError, *RuntimeErrorSet, *WarmupErrorSet:
		// Diagnostic collections have their own ordering and source locations.
		return err, nil
	case interface{ Unwrap() []error }:
		for _, child := range e.Unwrap() {
			if child != nil {
				primary, _ := primaryFailure(child)

				return primary, err
			}
		}
	case interface{ Unwrap() error }:
		primary, aggregate := primaryFailure(e.Unwrap())
		if aggregate != nil {
			// A reused trace can cover a join. Keep its presentation only
			// when it belongs to the selected work branch.
			switch traced := e.(type) {
			case *tracedError:
				if first, _ := errors.AsType[*RuntimeError](primary); first == traced.original {
					return traced.view, err
				}
			case *tracedErrorSet:
				if first, _ := errors.AsType[*RuntimeErrorSet](primary); first == traced.original {
					return traced.RuntimeErrorSet, err
				}

				// The first branch can also be a member of the traced set.
				if first, ok := errors.AsType[*RuntimeError](primary); ok {
					if view := traced.member(first); view != first {
						return view, err
					}
				}
			}

			// An argument wrapper outside the join still owns the call-site span.
			if matcher, ok := err.(interface{ Is(error) bool }); ok && matcher.Is(runtime.ErrInvalidArgument) {
				if pos, ok, _ := runtime.InvalidArgumentDetails(err); ok {
					primary = runtime.ArgError(primary, pos)
				}
			}

			return primary, err
		}
	}

	return err, nil
}

func describeFailure(program *bytecode.Program, pc int, callStack []frame.TraceEntry, err, aggregate error) *RuntimeError {
	spec := runtimeDiagnosticSpec{
		Cause:   err,
		Kind:    UncaughtError,
		Span:    runtimeErrorSpan(program, pc, err),
		Message: "runtime error",
	}

	structuredErr, hasStructuredErr := runtimeDiagnosticDetails(err)
	destructureErr, hasDestructureErr := errors.AsType[*DestructureError](err)
	spreadErr, hasSpreadErr := errors.AsType[*SpreadError](err)
	var invariantErr *InvariantError
	argPos, hasArg, argCause := runtime.InvalidArgumentDetails(err)

	if hasArg {
		for {
			_, ok, nestedCause := runtime.InvalidArgumentDetails(argCause)
			if !ok {
				break
			}

			argCause = nestedCause
		}
	}

	switch {
	case errors.Is(err, ErrDivisionByZero):
		spec.Kind = DivideByZero
		spec.Message = "division by zero"
		spec.Label = "attempt to divide by zero"
		spec.Hint = "Ensure the denominator is non-zero before division"
		spec.Cause = ErrDivisionByZero
	case errors.Is(err, ErrModuloByZero):
		spec.Kind = ModuloByZero
		spec.Message = "modulo by zero"
		spec.Label = "attempt to take modulo by zero"
		spec.Hint = "Ensure the divisor is non-zero before modulo"
		spec.Cause = ErrModuloByZero
	case errors.Is(err, runtime.ErrTimeout):
		spec.Message = runtime.ErrTimeout.Error()
		spec.Label = "operation timed out here"
		spec.Cause = runtime.ErrTimeout
	case hasDestructureErr:
		spec.Kind = diagnostics.TypeError
		spec.Message = destructureErr.Error()
		spec.Label = destructureErr.Label()
		spec.Note = destructureErr.Note()
		spec.Hint = destructureErr.Hint()
		spec.Cause = runtime.ErrInvalidType
	case hasSpreadErr:
		spec.Kind = diagnostics.TypeError
		spec.Message = spreadErr.Error()
		spec.Label = spreadErr.Label()
		spec.Note = spreadErr.Note()
		spec.Hint = spreadErr.Hint()
		spec.Cause = runtime.ErrInvalidType
	case hasStructuredErr:
		spec.Kind = diagnostics.TypeError
		spec.Message = "invalid type"
		spec.Label = structuredErr.Label()
		spec.Note = structuredErr.Note()
		spec.Hint = structuredErr.Hint()
		spec.Cause = runtime.ErrInvalidType
	case hasArg && (errors.Is(argCause, runtime.ErrInvalidType) || errors.Is(argCause, runtime.ErrInvalidArgumentType)):
		index := argPos + 1
		detail, cause := unwrapRuntimeDetail(argCause)

		spec.Kind = diagnostics.TypeError
		spec.Message = "invalid argument type"
		spec.Label = fmt.Sprintf("argument %d has incompatible type", index)
		spec.Note = argumentDetailNote(index, detail)
		spec.Cause = cause
	case errors.Is(err, runtime.ErrInvalidType):
		detail, cause := unwrapRuntimeDetail(err)

		spec.Kind = diagnostics.TypeError
		spec.Message = "invalid type"
		spec.Label = "value has incompatible type"
		spec.Note = detailNote(detail)
		spec.Cause = cause
	case errors.Is(err, runtime.ErrInvalidArgumentType):
		detail, cause := unwrapRuntimeDetail(err)

		spec.Kind = diagnostics.TypeError
		spec.Message = "invalid argument type"
		spec.Label = "argument has incompatible type"
		spec.Note = detailNote(detail)
		spec.Cause = cause
	case errors.Is(err, runtime.ErrInvalidArgumentNumber):
		detail, cause := unwrapRuntimeDetail(err)

		spec.Kind = ArityError
		spec.Message = "invalid number of arguments"
		spec.Note = detailNote(detail)
		spec.Label = arityLabel(spec.Note)
		spec.Cause = cause
	case errors.Is(err, runtime.ErrInvalidArgument):
		spec.Kind = InvalidArgument
		spec.Message = "invalid argument"

		if hasArg {
			index := argPos + 1
			detail, cause := unwrapRuntimeDetail(argCause)

			spec.Label = fmt.Sprintf("argument %d is invalid", index)
			spec.Note = argumentDetailNote(index, detail)
			spec.Cause = cause
		} else {
			detail, cause := unwrapRuntimeDetail(err)

			spec.Label = "invalid argument"
			spec.Note = detailNote(detail)
			spec.Cause = cause
		}
	case errors.Is(err, ErrMissedParam):
		detail, cause := unwrapRuntimeDetail(err)
		name := detailNote(detail)

		spec.Kind = UnresolvedSymbol
		spec.Message = "missing parameter"
		spec.Cause = cause

		if name == "" {
			spec.Label = "parameter was not provided"
			spec.Hint = "Provide all required parameters before executing this query"
			break
		}

		spec.Label = fmt.Sprintf("parameter '%s' was not provided", name)
		spec.Note = fmt.Sprintf("this query requires parameter '%s'", name)
		spec.Hint = fmt.Sprintf("Provide a value for %s before executing this query", name)
	case errors.Is(err, ErrUnresolvedFunction):
		name := sourceTextAt(program, spec.Span)

		spec.Kind = UnresolvedSymbol
		spec.Message = "unresolved function"
		spec.Label = "function is not registered"
		spec.Note = "function could not be resolved in the current registry"
		spec.Hint = "Register the function before executing this query"
		spec.Cause = ErrUnresolvedFunction

		if name != "" {
			spec.Label = fmt.Sprintf("function '%s' is not registered", name)
			spec.Note = fmt.Sprintf("function '%s' could not be resolved in the current registry", name)
		}
	case errors.Is(err, ErrInvalidFunctionName):
		spec.Kind = UnresolvedSymbol
		spec.Message = "invalid function name"
		spec.Label = "function name is invalid"
		spec.Note = "host call target must resolve to a string function name"
		spec.Hint = "Pass a string function name to the host call"
		spec.Cause = ErrInvalidFunctionName
	case errors.As(err, &invariantErr):
		spec.Kind = diagnostics.UnexpectedError
		spec.Message = "vm invariant violation"
		spec.Label = "internal invariant violated"
		spec.Note = detailNote(invariantErr.Message)
		spec.Hint = "This indicates an internal VM bug; please report it with the query and stack context"
		spec.Cause = invariantErr.Cause
	default:
		detail, cause := unwrapRuntimeDetail(err)

		spec.Message = fallbackRuntimeMessage(err)
		spec.Note = detailNote(detail)
		spec.Cause = cause
	}

	if aggregate != nil {
		spec.Cause = aggregate
	}

	return newRuntimeErrorWithSpec(program, callStack, spec)
}

func runtimeErrorSpan(program *bytecode.Program, pc int, err error) source.Span {
	mainSpan := SpanAt(program, pc-1)

	argPos, ok, _ := runtime.InvalidArgumentDetails(err)
	if !ok {
		return mainSpan
	}

	argSpan := CallArgumentSpanAt(program, pc-1, argPos)
	if argSpan.Start < 0 || argSpan.End < 0 {
		return mainSpan
	}

	return argSpan
}
