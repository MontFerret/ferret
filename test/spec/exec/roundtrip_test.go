package exec

import (
	"context"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/bytecode"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/vm"
	"github.com/MontFerret/ferret/v2/test/spec"
)

func TestRunRoundTripsSupportsSourceInput(t *testing.T) {
	RunRoundTrips(t, []RoundTrip{
		{
			Input:    spec.NewExpressionInput("RETURN 1 + 2"),
			Expected: 3,
		},
	})
}

func TestRunRoundTripsAppliesEnvironmentOptionsToBothExecutions(t *testing.T) {
	runRoundTripEnvironmentControl(t)
}

func TestRoundTripExecutesDecodedProgram(t *testing.T) {
	if codec := RoundTripCodec(os.Getenv(matrixControlKey)); codec != "" {
		program := &bytecode.Program{
			ISAVersion: bytecode.Version,
			Registers:  1,
			Constants:  []runtime.Value{runtime.Int(1)},
			Bytecode: []bytecode.Instruction{
				bytecode.NewInstruction(bytecode.OpLoadConst, 0, bytecode.NewConstant(0)),
				bytecode.NewInstruction(bytecode.OpReturn, 0),
			},
		}
		control := RoundTrip{
			Input: spec.NewProgramInput(program, string(codec)),
			Codec: codec,
			Fixture: func(t *testing.T) (spec.Fixture, error) {
				// Decoding precedes fixture setup. Change the test-owned original
				// before its VM is constructed so only the decoded program returns Int.
				if strings.HasSuffix(t.Name(), "/original") {
					program.Constants[0] = runtime.Float(1)
				}
				return spec.Fixture{}, nil
			},
		}.ExpectNative(float64(1))
		RunRoundTrips(t, []RoundTrip{control})
		return
	}

	const failure = "native result: $: expected Float(1, bits 0x3ff0000000000000), got Int(1)"
	for _, codec := range []RoundTripCodec{ProgramJSON, MessagePackArtifact} {
		t.Run(string(codec), func(t *testing.T) {
			log := matrixChild(t, string(codec), "", failure)
			prefix := "VM/Program/" + string(codec)
			if got := matrixLeaves(t, log, "PASS"); !slices.Equal(got, []string{prefix + "/original"}) {
				t.Fatalf("passing leaves = %v, want only %s/original\n%s", got, prefix, log)
			}
			if got := matrixLeaves(t, log, "FAIL"); !slices.Equal(got, []string{prefix + "/decoded"}) {
				t.Fatalf("failing leaves = %v, want only %s/decoded\n%s", got, prefix, log)
			}
			if got := matrixLeaves(t, log, "SKIP"); len(got) != 0 {
				t.Fatalf("unexpected skipped leaves %v\n%s", got, log)
			}
		})
	}
}

func runRoundTripEnvironmentControl(t *testing.T) {
	t.Helper()
	var calls int
	RunRoundTrips(t, []RoundTrip{
		{
			Input:       spec.NewExpressionInput("RETURN [PING(@value), @case_value, @runner_value]"),
			Expected:    []any{7, 5, 6},
			Description: "env options apply to original and decoded programs",
			Env: []vm.EnvironmentOption{
				vm.WithParam("value", runtime.Int(2)),
				vm.WithParam("case_value", runtime.Int(5)),
				vm.WithFunction("PING", func(_ context.Context, args ...runtime.Value) (runtime.Value, error) {
					calls++
					return args[0], nil
				}),
			},
			Fixture: func(*testing.T) (spec.Fixture, error) {
				before := calls
				return spec.Fixture{
					Env: []vm.EnvironmentOption{vm.WithParam("value", runtime.Int(7))},
					After: func(t *testing.T) {
						if got := calls - before; got != 1 {
							t.Errorf("PING calls = %d, want 1", got)
						}
					},
				}, nil
			},
		},
	},
		vm.WithParam("value", runtime.Int(1)),
		vm.WithParam("case_value", runtime.Int(4)),
		vm.WithParam("runner_value", runtime.Int(6)),
	)
}

func TestRunRoundTripsSupportsProgramInput(t *testing.T) {
	prog := &bytecode.Program{
		ISAVersion: bytecode.Version,
		Constants:  []runtime.Value{runtime.NewString("ok")},
		Bytecode: []bytecode.Instruction{
			bytecode.NewInstruction(bytecode.OpLoadConst, bytecode.NewRegister(0), bytecode.NewConstant(0)),
			bytecode.NewInstruction(bytecode.OpReturn, bytecode.NewRegister(0)),
		},
		Registers: 1,
	}

	RunRoundTrips(t, []RoundTrip{
		{
			Input:       spec.NewProgramInput(prog, "prebuilt program"),
			Expected:    "ok",
			Description: "prebuilt programs round trip",
		},
	})
}

func TestArtifactObservationControls(t *testing.T) {
	if control := os.Getenv(matrixControlKey); control != "" {
		query := `RETURN {items: [MARK("left"), MARK("right")]}`
		expected := map[string]any{"items": []any{float64(1), float64(1)}}
		switch control {
		case "typed_trace":
		case "wrong_order":
			query = `RETURN {items: [MARK("right"), MARK("left")]}`
		case "wrong_type":
			expected = map[string]any{"items": []any{int64(1), float64(1)}}
		default:
			t.Fatalf("unknown artifact control %q", control)
		}

		fixture := func(*testing.T) (spec.Fixture, error) {
			var trace []runtime.Value
			return spec.Fixture{
				Env: []vm.EnvironmentOption{vm.WithFunction("MARK", func(_ context.Context, args ...runtime.Value) (runtime.Value, error) {
					if len(args) != 1 {
						return nil, fmt.Errorf("MARK received %d arguments", len(args))
					}
					trace = append(trace, args[0])
					return runtime.Float(1), nil
				})},
				After: func(t *testing.T) {
					if !slices.Equal(trace, []runtime.Value{runtime.String("left"), runtime.String("right")}) {
						t.Errorf("host trace = %v, want [left right]", trace)
					}
				},
			}, nil
		}
		var cases []RoundTrip
		for _, codec := range []RoundTripCodec{ProgramJSON, MessagePackArtifact} {
			tc := RoundTrip{Input: spec.NewExpressionInput(query), Description: "marked pair", Fixture: fixture, Codec: codec}
			cases = append(cases, tc.ExpectNative(expected))
		}
		RunRoundTripsLevels(t, cases, spec.AllOptimizationLevels()...)
		return
	}

	var leaves []string
	for _, level := range []string{"none", "basic", "full"} {
		for _, codec := range []string{"json", "msgpack"} {
			for _, variant := range []string{"original", "decoded"} {
				leaves = append(leaves, "VM/source/"+level+"/"+codec+"/marked_pair/"+variant)
			}
		}
	}
	for _, tc := range []struct{ control, status, reason string }{
		{"typed_trace", "PASS", ""},
		{"wrong_order", "FAIL", "host trace = [right left], want [left right]"},
		{"wrong_type", "FAIL", `$["items"][0]: expected Int(1), got Float(1,`},
	} {
		t.Run(tc.control, func(t *testing.T) {
			log := matrixChild(t, tc.control, "", tc.reason)
			if got := matrixLeaves(t, log, tc.status); !slices.Equal(got, leaves) {
				t.Fatalf("%s leaves = %v, want %v\n%s", tc.status, got, leaves, log)
			}
			for _, leaf := range leaves {
				_, body, found := strings.Cut(log, "=== RUN   TestArtifactObservationControls/"+leaf+"\n")
				body, _, _ = strings.Cut(body, "\n===")
				if !found || !strings.Contains(body, tc.reason) ||
					(strings.Contains(body, "native result:") != (tc.control == "wrong_type")) ||
					(strings.Contains(body, "host trace =") != (tc.control == "wrong_order")) {
					t.Fatalf("unexpected outcome for %s\n%s", leaf, body)
				}
			}
		})
	}
}
