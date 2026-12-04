package compile

import (
	"strings"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/bytecode"
)

func TestBytecodeExpectationControls(t *testing.T) {
	ret := bytecode.NewInstruction(bytecode.OpReturn, bytecode.NewRegister(0))
	want := &bytecode.Program{Bytecode: []bytecode.Instruction{ret}}
	for _, tc := range []struct {
		name   string
		reason string
		code   []bytecode.Instruction
	}{
		{name: "exact", code: []bytecode.Instruction{ret}},
		{name: "trailing", code: []bytecode.Instruction{ret, ret}, reason: "expected 1 instruction(s), got 2"},
		{name: "missing", reason: "expected 1 instruction(s), got 0"},
		{name: "operand", code: []bytecode.Instruction{bytecode.NewInstruction(bytecode.OpReturn, bytecode.NewRegister(1))}, reason: "instruction 0"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := EqualBytecode(&bytecode.Program{Bytecode: tc.code}, want)
			if tc.reason == "" {
				if err != nil {
					t.Fatal(err)
				}
			} else if err == nil || !strings.Contains(err.Error(), tc.reason) {
				t.Fatalf("got %v, want error containing %q", err, tc.reason)
			}
		})
	}
}

func TestRegisterExpectationControls(t *testing.T) {
	for _, tc := range []struct {
		name string
		inst bytecode.Instruction
		want int
	}{
		{"random destination", bytecode.NewInstruction(bytecode.OpRand, 7), 7},
		{"cell source", bytecode.NewInstruction(bytecode.OpLoadCell, 1, 7), 7},
		{"concat source window", bytecode.NewInstruction(bytecode.OpConcat, 1, 5, 3), 7},
		{"conditional target", bytecode.NewInstruction(bytecode.OpJumpIfEq, 100, 2, 7), 7},
		{"capacity immediate", bytecode.NewInstruction(bytecode.OpLoadArray, 7, 100), 7},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := &bytecode.Program{Bytecode: []bytecode.Instruction{tc.inst}}
			if err := EqualRegisters(p, tc.want); err != nil {
				t.Fatal(err)
			}
			if err := EqualRegisters(p, 0); err == nil {
				t.Fatal("accepted zero as highest register")
			}
		})
	}

	t.Run("empty concat source window", func(t *testing.T) {
		p := &bytecode.Program{
			ISAVersion: bytecode.Version,
			Registers:  8,
			Bytecode: []bytecode.Instruction{
				bytecode.NewInstruction(bytecode.OpConcat, bytecode.NewRegister(0), bytecode.NewRegister(7), 0),
				bytecode.NewInstruction(bytecode.OpReturn, bytecode.NewRegister(0)),
			},
		}
		if err := bytecode.ValidateProgram(p); err != nil {
			t.Fatalf("invalid control program: %v", err)
		}
		if err := EqualRegisters(p, 0); err != nil {
			t.Fatal(err)
		}
		if err := EqualRegisters(p, 7); err == nil {
			t.Fatal("counted the start of an empty CONCAT source window")
		}
	})

	p := &bytecode.Program{Bytecode: []bytecode.Instruction{bytecode.NewInstruction(bytecode.OpReturn, 0)}}
	if err := EqualRegisters(p, int64(1)<<32); err == nil {
		t.Fatal("wide expectation matched R0")
	}
	p.Bytecode[0].Opcode = bytecode.Opcode(255)
	if err := EqualRegisters(p, 0); err == nil || !strings.Contains(err.Error(), "unsupported opcode") {
		t.Fatalf("unrecognized opcode: %v", err)
	}
}
