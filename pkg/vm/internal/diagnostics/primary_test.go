package diagnostics

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/bytecode"
	"github.com/MontFerret/ferret/v2/pkg/diagnostics"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/source"
)

func TestPrimaryRuntimeDiagnostic(t *testing.T) {
	call, arg := source.Span{Start: 7, End: 15}, source.Span{Start: 13, End: 14}
	program := &bytecode.Program{Source: source.NewAnonymous("RETURN openx(1)")}
	program.Metadata.DebugSpans = []source.Span{call}
	program.Metadata.CallArgumentSpans = [][]source.Span{{arg}}
	work := errors.New("open failed")
	timeout := runtime.ErrTimeout
	badArg := runtime.ArgError(runtime.Error(runtime.ErrInvalidType, "expected string"), 0)
	secondary := ToRuntimeError(nil, 0, nil, timeout)
	_, division := runtime.Divide(t.Context(), runtime.Int(1), runtime.ZeroInt)

	for _, tc := range []struct {
		err     error
		cause   error
		name    string
		message string
		kind    diagnostics.Kind
		span    source.Span
	}{
		{work, work, "ordinary", "open failed", UncaughtError, call},
		{runtime.Error(timeout, "work"), timeout, "normalized timeout", timeout.Error(), UncaughtError, call},
		{badArg, runtime.ErrInvalidType, "normalized argument", "invalid argument type", diagnostics.TypeError, arg},
		{errors.Join(work, timeout), nil, "cleanup timeout", "open failed", UncaughtError, call},
		{errors.Join(work, badArg), nil, "cleanup argument", "open failed", UncaughtError, call},
		{errors.Join(work, secondary), nil, "cleanup diagnostic", "open failed", UncaughtError, call},
		{errors.Join(badArg, timeout), nil, "argument", "invalid argument type", diagnostics.TypeError, arg},
		{runtime.ArgError(errors.Join(runtime.Error(runtime.ErrInvalidType, "expected string"), timeout), 0), nil, "argument around join", "invalid argument type", diagnostics.TypeError, arg},
		{errors.Join(timeout, ErrDivisionByZero), nil, "work timeout", timeout.Error(), UncaughtError, call},
		{division, ErrDivisionByZero, "arithmetic operation", "division by zero", DivideByZero, call},
		{errors.Join(division, timeout), nil, "arithmetic work", "division by zero", DivideByZero, call},
		{errors.Join(runtime.ErrInvalidOperation, ErrDivisionByZero), nil, "arithmetic cleanup", "invalid operation", UncaughtError, call},
		{errors.Join(ErrDivisionByZero, work), nil, "division", "division by zero", DivideByZero, call},
		{errors.Join(ErrModuloByZero, ErrDivisionByZero), nil, "modulo", "modulo by zero", ModuloByZero, call},
		{fmt.Errorf("host: %w", errors.Join(errors.Join(context.Canceled, timeout), work, work)), nil, "wrapped cancellation", context.Canceled.Error(), UncaughtError, call},
	} {
		t.Run(tc.name, func(t *testing.T) {
			result := WrapRuntimeError(program, 1, nil, tc.err, true)
			diag, ok := result.(*RuntimeError)
			if !ok || diag.Kind != tc.kind || diag.Message != tc.message || len(diag.Spans) != 1 || !diag.Spans[0].Main || diag.Spans[0].Span != tc.span {
				t.Fatalf("unexpected diagnostic: %#v (%v)", result, result)
			}

			if tc.span == arg && (diag.Spans[0].Label != "argument 1 has incompatible type" || diag.Note != "argument 1 expects string") {
				t.Fatalf("argument attribution: %s", diag.Format())
			}

			want := tc.cause
			if want == nil {
				want = tc.err
			}

			if diag.Cause != want {
				t.Fatalf("cause %v, want original %v", diag.Cause, want)
			}
		})
	}
}

func TestPrimaryDiagnosticWithCleanup(t *testing.T) {
	primary := ToRuntimeError(nil, 0, nil, runtime.ErrTimeout)
	cleanup := errors.New("release")
	joined := errors.Join(primary, cleanup)
	result := ToRuntimeError(nil, 0, nil, joined)
	if result.Message != primary.Message || result.Cause != joined || !errors.Is(result, cleanup) || primary.Cause != runtime.ErrTimeout {
		t.Fatal("lost the aggregate or rewrote the existing diagnostic")
	}
}
