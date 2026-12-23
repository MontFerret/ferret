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

			view, ok := errors.AsType[*vm.RuntimeError](failure)
			if !ok {
				t.Fatal("missing runtime diagnostic")
			}

			for _, pair := range []error{
				errors.Join(failure, view), errors.Join(view, failure),
				errors.Join(cached, view, failure), errors.Join(view, cached, failure),
			} {
				projection := wrapDiagnosticError(pair)
				aliases, ok := errors.AsType[apidiagnostics.Diagnostics](projection)
				if !ok || len(aliases) != len(values) || !errors.Is(projection, pair) {
					t.Errorf("duplicate diagnostic after joining typed view: %+v", aliases)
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

func TestReusedNestedDiagnosticViews(t *testing.T) {
	seed, err := spec.Compile("RETURN [@missinga, @missingb]")
	if err != nil {
		t.Fatal(err)
	}

	_, set := spec.Run(seed)
	single := &vm.RuntimeError{Diagnostic: diagnostics.NewUnexpectedError(source.Source{}, "single")}
	run := func(name string, host error, opts ...vm.Option) error {
		t.Helper()
		program, err := spec.Compile("FUNC " + name + "() => FAIL() RETURN " + name + "()")
		if err != nil {
			t.Fatal(err)
		}

		_, err = spec.RunWith(program, opts, vm.WithFunction("FAIL", func(context.Context, ...runtime.Value) (runtime.Value, error) {
			return runtime.None, host
		}))

		return err
	}

	managed := run("innerx", errors.Join(single, set), vm.WithResourceLimit(1))
	ordinary := run("outerx", managed)
	got, ok := errors.AsType[apidiagnostics.Diagnostics](wrapDiagnosticError(ordinary))
	if !ok || len(got) != 3 || got[0].Note != "VM stack: innerx" ||
		!strings.HasSuffix(got[1].Note, "VM stack: outerx") || !strings.HasSuffix(got[2].Note, "VM stack: outerx") {
		t.Fatalf("lost nested traces: %#v", got)
	}
}

func TestReusedDiagnosticAncestor(t *testing.T) {
	cached := &vm.RuntimeError{Diagnostic: diagnostics.NewUnexpectedError(source.Source{}, "cached")}
	parent := diagnostics.NewUnexpectedErrorWith(source.Source{}, "parent", cached)
	caller, err := spec.Compile("FUNC caller() => FAIL() RETURN caller()")
	if err != nil {
		t.Fatal(err)
	}

	_, failure := spec.Run(caller, vm.WithFunction("FAIL", func(context.Context, ...runtime.Value) (runtime.Value, error) {
		return runtime.None, parent
	}))

	view, ok := errors.AsType[*vm.RuntimeError](failure)
	if !ok {
		t.Fatal("missing view")
	}

	for _, input := range []error{errors.Join(parent, failure), errors.Join(parent, view, failure)} {
		got, ok := errors.AsType[apidiagnostics.Diagnostics](wrapDiagnosticError(input))
		if !ok || len(got) != 2 || got[0].Message != "parent" || got[0].Note != "" ||
			got[1].Message != "cached" || got[1].Note != "VM stack: caller" {
			t.Errorf("lost nested view: %#v", got)
		}
	}
}
