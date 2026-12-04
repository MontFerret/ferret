package exec

import (
	"encoding/json"
	"fmt"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/bytecode"
	"github.com/MontFerret/ferret/v2/pkg/bytecode/artifact"
	"github.com/MontFerret/ferret/v2/pkg/compiler"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/vm"
	"github.com/MontFerret/ferret/v2/test/spec"
	specassert "github.com/MontFerret/ferret/v2/test/spec/assert"
)

type (
	RoundTripCodec string

	RoundTrip struct {
		Expected    any
		Fixture     spec.FixtureFactory
		Check       func(*testing.T, *bytecode.Program, *bytecode.Program)
		Input       spec.Input
		Description string
		Codec       RoundTripCodec
		Skip        spec.Skip
		Env         []vm.EnvironmentOption
		native      bool
	}
)

const (
	ProgramJSON         RoundTripCodec = "json"
	MessagePackArtifact RoundTripCodec = "msgpack"
)

// ExpectNative compares a detached, typed result in each artifact variant.
func (c RoundTrip) ExpectNative(want any) RoundTrip {
	c.Expected = want
	c.native = true

	return c
}

func RunRoundTripsWith(t *testing.T, name string, c *compiler.Compiler, cases []RoundTrip, opts ...vm.EnvironmentOption) {
	t.Helper()

	std := spec.Stdlib()
	for _, tc := range cases {
		caseName := name + "/" + tc.name()
		t.Run(caseName, func(t *testing.T) {
			if tc.Skip.Active {
				t.Skip(tc.Skip.Reason)
			}

			if tc.Input.Source.Build != nil {
				t.Log(tc.Input.Origin())
			}
			program, err := tc.Input.Resolve(t, caseName, c)
			if err != nil {
				t.Fatalf("source compilation: %v", err)
			}

			tc.run(t, program, std, opts)
		})
	}
}

func RunRoundTrips(t *testing.T, cases []RoundTrip, opts ...vm.EnvironmentOption) {
	t.Helper()

	sourceCases, programs := partitionPrograms(cases, func(tc RoundTrip) spec.Input { return tc.Input })

	if len(sourceCases) > 0 {
		for _, level := range legacyLevels {
			RunRoundTripsWith(t, "VM/"+level.String(), mustNewCompiler(t, compiler.WithOptimizationLevel(level)), sourceCases, opts...)
		}
	}

	if len(programs) > 0 {
		RunRoundTripsWith(t, "VM/Program", nil, programs, opts...)
	}
}

// RunRoundTripsLevels qualifies source round trips at explicitly selected levels.
func RunRoundTripsLevels(t *testing.T, cases []RoundTrip, levels ...compiler.OptimizationLevel) {
	t.Helper()
	if len(cases) == 0 {
		t.Fatal("source round-trip matrix requires at least one case")
	}

	std := spec.Stdlib()
	spec.RunOptimizationLevels(t, levels, func(c *spec.SourceCompiler) {
		for _, tc := range cases {
			caseName := fmt.Sprintf("VM/source/%s/%s/%s", c.Level(), tc.codec(), tc.name())
			t.Run(caseName, func(t *testing.T) {
				if tc.Skip.Active {
					t.Skip(tc.Skip.Reason)
				}

				program, err := c.Resolve(t, caseName, tc.Input)
				if err != nil {
					t.Fatalf("source compilation: %v", err)
				}

				tc.run(t, program, std, nil)
			})
		}
	})
}

func (c RoundTrip) name() string {
	if c.Description != "" {
		return c.Description
	}

	return c.Input.String()
}

func (c RoundTrip) codec() RoundTripCodec {
	if c.Codec == "" {
		return ProgramJSON
	}

	return c.Codec
}

func (c RoundTrip) run(t *testing.T, program *bytecode.Program, std runtime.Namespace, opts []vm.EnvironmentOption) {
	t.Helper()

	decoded := c.decode(t, program)
	var outputs [2]json.RawMessage
	for i, variant := range []struct {
		program *bytecode.Program
		name    string
	}{
		{name: "original", program: program},
		{name: "decoded", program: decoded},
	} {
		t.Run(variant.name, func(t *testing.T) {
			execution := c.execution(func(data json.RawMessage) { outputs[i] = data })
			spec.AssertProgram(t, variant.program, execution, std, opts)
		})
	}

	if outputs[0] != nil && outputs[1] != nil {
		specassert.Expect(t, specassert.EqualJSON, outputs[0], outputs[1], "original and decoded outputs differ")
	}

	if c.Check != nil {
		c.Check(t, program, decoded)
	}
}

func (c RoundTrip) execution(record func(json.RawMessage)) spec.ExecInfo {
	if c.native {
		return spec.ExecInfo{Outcomes: spec.Outcomes{Result: spec.NewNativeExpectation(c.Expected)}, Env: c.Env, Fixture: c.Fixture}
	}

	result := spec.NewExpectation(func(t *testing.T, actual any, _ ...any) {
		t.Helper()
		encoded := json.RawMessage(actual.(string))
		record(encoded)
		specassert.Expect(t, specassert.EqualJSON, encoded, c.Expected, "program output mismatch")
	})

	return spec.ExecInfo{Outcomes: spec.Outcomes{Result: result}, Env: c.Env, Fixture: c.Fixture, RawOutput: true}
}

func (c RoundTrip) decode(t *testing.T, program *bytecode.Program) *bytecode.Program {
	t.Helper()

	switch c.codec() {
	case ProgramJSON:
		data, err := json.Marshal(program)
		if err != nil {
			t.Fatalf("program JSON marshal: %v", err)
		}

		var decoded bytecode.Program
		if err := json.Unmarshal(data, &decoded); err != nil {
			t.Fatalf("program JSON unmarshal: %v", err)
		}

		return &decoded
	case MessagePackArtifact:
		data, err := artifact.Marshal(program, artifact.WithFormat(artifact.FormatMsgPack))
		if err != nil {
			t.Fatalf("MessagePack artifact marshal: %v", err)
		}

		decoded, err := artifact.Unmarshal(data)
		if err != nil {
			t.Fatalf("MessagePack artifact unmarshal: %v", err)
		}

		return decoded
	default:
		t.Fatalf("unsupported round-trip codec %q", c.Codec)
		return nil
	}
}
