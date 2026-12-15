package vm

import (
	"slices"
	"testing"

	b "github.com/MontFerret/ferret/v2/pkg/bytecode"
	"github.com/MontFerret/ferret/v2/pkg/bytecode/artifact"
	"github.com/MontFerret/ferret/v2/pkg/compiler"
	r "github.com/MontFerret/ferret/v2/pkg/runtime"
	src "github.com/MontFerret/ferret/v2/pkg/source"
)

type jVMBorrow struct {
	r.Value
	backing  []byte
	attempts int
}

func (x *jVMBorrow) Close() error {
	x.attempts++
	x.backing = nil
	return nil
}

func TestJVM(t *testing.T) {
	for _, level := range []compiler.OptimizationLevel{compiler.None, compiler.Basic, compiler.Full} {
		for _, q := range []struct{ name, query string }{
			{"alias", "FUNC leafj(a,b) { RETURN [a,b] }\nFUNC forwardj(x) { RETURN leafj(x,x) }\nRETURN forwardj(@item)"},
			{"nested", "RETURN (FOR y IN @outer LET a = (FOR x IN @src LIMIT 1 RETURN STEPX(x))? RETURN CHECKX(a))"},
		} {
			t.Run(q.name+"/"+level.String(), func(t *testing.T) {
				c := mustNewCompiler(t, compiler.WithOptimizationLevel(level))
				p, err := c.Compile(t.Context(), src.NewAnonymous(q.query))
				if err != nil {
					t.Fatal(err)
				}
				t.Logf("regs=%d catches=%v instructions=%v", p.Registers, p.CatchTable, p.Bytecode)
				if q.name == "nested" {
					return
				} // Execution in TestVMGuardClock on G.
				loan := &jVMBorrow{Value: r.Int(4), backing: []byte("open")}
				m := mustNewVM(t, p)
				env, err := NewEnvironment([]EnvironmentOption{WithParam("item", loan)})
				if err != nil {
					t.Fatal(err)
				}
				out, err := m.Run(t.Context(), env)
				if err != nil {
					t.Fatal(err)
				}
				if err := m.Close(); err != nil {
					t.Fatal(err)
				}
				for i := range 2 {
					v, err := out.Root().(r.List).At(t.Context(), r.Int(i))
					if err != nil || v != loan || string(v.(*jVMBorrow).backing) != "open" {
						t.Fatal(i, v, err)
					}
				}
				if err := out.Close(); err != nil {
					t.Fatal(err)
				}
				t.Logf("aliases read=2 close attempts=%d after result=%q", loan.attempts, loan.backing)
				if string(loan.backing) != "open" || loan.attempts != 0 {
					t.Error("borrow consumed")
				}
			})
		}
	}
	inst, reg := b.NewInstruction, b.NewRegister
	load := inst(b.OpLoadConst, reg(0), b.NewConstant(0))
	makeCall := func(rest ...b.Instruction) *b.Program {
		code := append([]b.Instruction{load, inst(b.OpHCall, reg(0))}, rest...)
		p := newTestProgram(3, []r.Value{r.NewString("MAKE")}, code...)
		bindZeroArgHostCalls(p, "MAKE")
		return p
	}
	iter := func(v r.Value) *b.Program {
		return newTestProgram(2, []r.Value{v}, load, inst(b.OpIter, reg(1), reg(0)), inst(b.OpReturn, reg(1)))
	}
	move := inst(b.OpMove, reg(1), reg(0))
	close0 := inst(b.OpClose, reg(0))
	ret1 := inst(b.OpReturn, reg(1))
	for _, row := range []struct {
		name string
		p    *b.Program
	}{
		{"explicit-stale", makeCall(move, inst(b.OpMove, reg(2), reg(0)), close0, ret1)},
		{"explicit-private-simulation", newTestProgram(2, nil)},
		{"explicit-once", makeCall(close0, inst(b.OpLoadZero, reg(1)), ret1)},
		{"explicit-duplicate", makeCall(move, close0, inst(b.OpLoadZero, reg(2)), inst(b.OpReturn, reg(2)))},
		{"iter-probe", iter(&cancellationProbeValue{cooperative: true})},
		{"iter-serializable", iter(r.NewArrayWith(r.Int(7)))},
	} {
		t.Run(row.name, func(t *testing.T) {
			m, err := New(row.p)
			t.Logf("code=%v vm.New=%v ValidateProgram=%v", row.p.Bytecode, err, b.ValidateProgram(row.p))
			if err == nil {
				if e := m.Close(); e != nil {
					t.Fatal(e)
				}
			}
			data, err := artifact.Marshal(row.p)
			if err != nil {
				t.Logf("marshal=%v loader not reached", err)
				return
			}
			loaded, err := artifact.Unmarshal(data)
			t.Logf("marshal=ok loader=%v", err)
			if err == nil {
				if !slices.Equal(row.p.Bytecode, loaded.Bytecode) {
					t.Fatal("changed instructions")
				}
				if len(loaded.Constants) > 0 {
					t.Logf("constant %T -> %T", row.p.Constants[0], loaded.Constants[0])
				}
			}
		})
	}
}
