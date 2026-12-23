package uapi

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	apidiagnostics "github.com/MontFerret/api/diagnostics"
	"github.com/MontFerret/ferret/v2/pkg/diagnostics"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/source"
	"github.com/MontFerret/ferret/v2/pkg/vm"
	"github.com/MontFerret/ferret/v2/test/spec"
)

func TestReusedPortableDiagnostics(t *testing.T) {
	caller, err := spec.Compile("FUNC caller() => FAIL() RETURN caller()")
	if err != nil {
		t.Fatal(err)
	}

	for _, query := range []string{"RETURN 1 / @zero", "RETURN [@missinga, @missingb]"} {
		t.Run(query, func(t *testing.T) {
			seed, err := spec.Compile(query)
			if err != nil {
				t.Fatal(err)
			}

			_, cached := spec.Run(seed, vm.WithParam("zero", runtime.ZeroInt))
			before, ok := errors.AsType[apidiagnostics.Diagnostics](wrapDiagnosticError(cached))
			if !ok || len(before) != strings.Count(query, "@") {
				t.Fatalf("unexpected seed: %v", cached)
			}

			left := diagnostics.NewUnexpectedError(source.Source{}, "before")
			right := diagnostics.NewUnexpectedError(source.Source{}, "after")
			host := errors.Join(left, fmt.Errorf("host: %w", cached), right, cached)
			_, failure := spec.Run(caller, vm.WithFunction("FAIL", func(context.Context, ...runtime.Value) (runtime.Value, error) {
				return runtime.None, host
			}))

			first, _ := errors.AsType[*diagnostics.Diagnostic](failure)
			if first != left {
				t.Fatal("changed native diagnostic order")
			}

			result := wrapDiagnosticError(errors.Join(wrapDiagnosticError(failure), cached))
			values, ok := errors.AsType[apidiagnostics.Diagnostics](result)
			if !ok || len(values) != len(before)+2 || values[0].Message != "before" || values[len(values)-1].Message != "after" ||
				!errors.Is(result, host) || !errors.Is(result, left) || !errors.Is(result, cached) || !errors.Is(result, right) {
				t.Fatalf("lost order, identity or multiplicity: %+v", values)
			}

			for i, original := range before {
				got := values[i+1]
				if got.Source != original.Source || got.Message != original.Message || !strings.HasSuffix(got.Note, "VM stack: caller") ||
					len(got.Annotations) != len(original.Annotations)+1 || got.Annotations[0].Message != "called from caller (#1)" ||
					got.Annotations[1] != original.Annotations[0] {
					t.Errorf("member %d: %+v", i, got)
				}
			}

			untouched, ok := errors.AsType[apidiagnostics.Diagnostics](wrapDiagnosticError(cached))
			if !ok || len(untouched) != len(before) {
				t.Fatal("lost the original diagnostics")
			}

			for i, d := range untouched {
				if d.Note != before[i].Note || len(d.Annotations) != len(before[i].Annotations) {
					t.Errorf("host diagnostic %d changed", i)
				}
			}
		})
	}
}
