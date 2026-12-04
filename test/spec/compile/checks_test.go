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
		code   []bytecode.Instruction
		reason string
	}{
		{"exact", []bytecode.Instruction{ret}, ""},
		{"trailing", []bytecode.Instruction{ret, ret}, "expected 1 instruction(s), got 2"},
		{"missing", nil, "expected 1 instruction(s), got 0"},
		{"operand", []bytecode.Instruction{bytecode.NewInstruction(bytecode.OpReturn, bytecode.NewRegister(1))}, "instruction 0"},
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
