package spec

import (
	"context"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/bytecode"
	"github.com/MontFerret/ferret/v2/pkg/compiler"
	"github.com/MontFerret/ferret/v2/pkg/source"
)

type (
	ProgramBuilder func(name string, c *compiler.Compiler) (*bytecode.Program, error)

	ProgramSource struct {
		Build    ProgramBuilder
		Name     string
		prebuilt bool
	}

	Input struct {
		Expression string
		Source     ProgramSource
	}
)

func NewExpressionInput(expression string) Input {
	return Input{
		Expression: expression,
	}
}

func NewProgramInput(program *bytecode.Program, name ...string) Input {
	var srcName string

	if len(name) > 0 {
		srcName = name[0]
	} else {
		if !program.Source.Empty() {
			srcName = joinExpression(program.Source.Content())
		} else {
			srcName = joinBytecode(program.Bytecode)
		}
	}

	return Input{
		Source: ProgramSource{
			Name: srcName, prebuilt: true,
			Build: func(name string, c *compiler.Compiler) (*bytecode.Program, error) {
				return program, nil
			},
		},
	}
}

func NewProgramSourceInput(source ProgramSource) Input {
	return Input{
		Source: source,
	}
}

func (i Input) Merge(other Input) Input {
	if i.Expression == "" && other.Expression != "" {
		return Input{
			Expression: other.Expression,
		}
	}

	return Input{
		Source: other.Source,
	}
}

func (i Input) String() string {
	if i.Expression != "" {
		return joinExpression(i.Expression)
	}

	if i.Source.Name != "" {
		return i.Source.Name
	}

	return "Anonymous program"
}

func (i Input) ResolveProgram(name string, c *compiler.Compiler) (*bytecode.Program, error) {
	if i.Source.Build != nil {
		return i.Source.Build(name, c)
	}

	return c.Compile(context.Background(), source.New(name, i.Expression))
}

// IsPrebuilt reports whether the input supplies a fixed bytecode program.
func (i Input) IsPrebuilt() bool {
	return i.Source.prebuilt
}

// Origin describes how the input provides its program.
func (i Input) Origin() string {
	switch {
	case i.IsPrebuilt():
		return "prebuilt bytecode"
	case i.Source.Build != nil:
		return "custom program builder"
	default:
		return "direct source"
	}
}

// Resolve distinguishes program fixture setup errors from source diagnostics.
// A custom program builder owns fixture construction, including any compilation
// it performs internally. Only a direct source compilation can satisfy CompileError.
func (i Input) Resolve(t *testing.T, name string, c *compiler.Compiler) (*bytecode.Program, error) {
	t.Helper()
	if i.Source.Build == nil && c == nil {
		t.Fatal("compiler construction: no compiler for direct source")
	}

	p, err := i.ResolveProgram(name, c)
	if i.Source.Build != nil && err != nil {
		t.Fatalf("program fixture construction: %v", err)
	}
	if err == nil && p == nil {
		t.Fatal("program fixture construction returned no program")
	}
	return p, err
}
