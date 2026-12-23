package vm

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/compiler"
	"github.com/MontFerret/ferret/v2/pkg/diagnostics"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/source"
)

func TestJoinedHostDiagnostic(t *testing.T) {
	type presentation struct {
		kind    diagnostics.Kind
		message string
		label   string
		at      string
	}

	work := errors.New("host failed")
	timeout := runtime.ErrTimeout
	joined := errors.Join(work, timeout)
	wrapped := fmt.Errorf("outer: %w", errors.Join(joined, work))
	argument := runtime.ArgError(runtime.Error(runtime.ErrInvalidType, "expected string"), 0)
	failed := presentation{UncaughtError, "host failed", "", "FAIL"}
	timedOut := presentation{UncaughtError, "operation timed out", "operation timed out here", "FAIL"}

	for _, tc := range []struct {
		host     error
		name     string
		query    string
		ordinary presentation
		managed  presentation
	}{
		{joined, "direct", "RETURN FAIL()", timedOut, failed},
		{wrapped, "wrapped UDF", "FUNC boom() => FAIL()\nRETURN boom()", timedOut, failed},
		{errors.Join(timeout, work), "reversed", "RETURN FAIL()", timedOut, timedOut},
		{errors.Join(work, argument), "argument", "RETURN FAIL(1)",
			presentation{diagnostics.TypeError, "invalid argument type", "argument 1 has incompatible type", "1"}, failed},
		{errors.Join(runtime.ErrModuloByZero, runtime.ErrDivisionByZero), "arithmetic", "RETURN FAIL()",
			presentation{DivideByZero, "division by zero", "attempt to divide by zero", "FAIL"},
			presentation{ModuloByZero, "modulo by zero", "attempt to take modulo by zero", "FAIL"}},
	} {
		program := mustCompileAt(t, compiler.Full, tc.query)
		for _, mode := range []struct {
			name string
			want presentation
			opts []Option
		}{
			{"ordinary", tc.ordinary, nil},
			{"managed", tc.managed, []Option{WithResourceLimit(1)}},
		} {
			t.Run(tc.name+"/"+mode.name, func(t *testing.T) {
				m := mustNewVM(t, program, mode.opts...)
				env := mustNewEnvironment(t, WithFunction("FAIL", func(context.Context, ...runtime.Value) (runtime.Value, error) {
					return runtime.None, tc.host
				}))

				out, err := m.Run(t.Context(), env)
				if closeErr := m.Close(); closeErr != nil {
					t.Fatal(closeErr)
				}

				d, ok := err.(*RuntimeError)
				if out != nil || !ok || d.Cause != tc.host || !errors.Is(err, tc.host) {
					t.Fatalf("lost the host aggregate: result=%v error=%v", out, err)
				}

				want := mode.want
				start := strings.Index(tc.query, want.at)
				span := diagnostics.NewMainErrorSpan(source.Span{Start: start, End: start + len(want.at)}, want.label)
				if d.Kind != want.kind || d.Message != want.message || !slices.Contains(d.Spans, span) {
					t.Errorf("got %s %q %+v, want %s %q %+v", d.Kind, d.Message, d.Spans, want.kind, want.message, span)
				}

				if want.kind == diagnostics.TypeError && d.Note != "argument 1 expects string" {
					t.Errorf("argument detail = %q", d.Note)
				}

				if tc.host == wrapped && (d.Note != "VM stack: boom" || !errors.Is(err, joined) ||
					!slices.Equal(traversalCauses(err), []error{work, timeout, work})) {
					t.Errorf("lost UDF trace or repeated causes: %v", err)
				}
			})
		}
	}
}

func BenchmarkOwnershipJoinedHostFailure(b *testing.B) {
	program := mustCompileAt(b, compiler.Full, "RETURN FAIL()")
	joined := errors.Join(errors.New("host failed"), runtime.ErrTimeout)

	for _, mode := range []struct {
		name string
		opts []Option
	}{
		{"ordinary", nil},
		{"managed", []Option{WithResourceLimit(1)}},
	} {
		b.Run(mode.name, func(b *testing.B) {
			m, err := NewWith(program, mode.opts...)
			if err != nil {
				b.Fatal(err)
			}

			b.Cleanup(func() {
				if err := m.Close(); err != nil {
					b.Error(err)
				}
			})

			env, err := NewEnvironment([]EnvironmentOption{WithFunction("FAIL", func(context.Context, ...runtime.Value) (runtime.Value, error) {
				return runtime.None, joined
			})})
			if err != nil {
				b.Fatal(err)
			}

			ctx := b.Context()
			b.ReportAllocs()
			for b.Loop() {
				out, err := m.Run(ctx, env)
				d, ok := err.(*RuntimeError)
				if out != nil || !ok || d.Cause != joined {
					b.Fatalf("unexpected result=%v error=%v", out, err)
				}
			}
		})
	}
}
