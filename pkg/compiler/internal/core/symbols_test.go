package core_test

import (
	"testing"

	. "github.com/smartystreets/goconvey/convey"

	"github.com/MontFerret/ferret/v2/pkg/bytecode"
	"github.com/MontFerret/ferret/v2/pkg/compiler/internal/core"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

func newSymbolTable() *core.SymbolTable {
	return core.NewSymbolTable(core.NewRegisterAllocator(), nil)
}

func TestSymbolTable_AddConstant(t *testing.T) {
	Convey("SymbolTable should deduplicate scalar constants and runtime.None", t, func() {
		st := newSymbolTable()

		tests := []struct {
			value runtime.Value
			name  string
		}{
			{name: "string", value: runtime.NewString("ferret")},
			{name: "int", value: runtime.NewInt(42)},
			{name: "boolean", value: runtime.True},
			{name: "none", value: runtime.None},
		}

		for _, tt := range tests {
			first := st.AddConstant(tt.value)
			second := st.AddConstant(tt.value)

			So(first, ShouldEqual, second)
			So(st.Constant(first), ShouldEqual, tt.value)
		}

		So(len(st.Constants()), ShouldEqual, len(tests))
	})
}

func TestSymbolTable_AddVariable(t *testing.T) {
	Convey("SymbolTable should reject duplicates in the same scope and allow shadowing", t, func() {
		st := newSymbolTable()

		first, ok := st.DeclareLocal("item", core.TypeInt)
		So(ok, ShouldBeTrue)
		So(first.IsRegister(), ShouldBeTrue)

		duplicate, ok := st.DeclareLocal("item", core.TypeInt)
		So(ok, ShouldBeFalse)
		So(duplicate, ShouldEqual, bytecode.NoopOperand)

		resolved, kind, found := st.Resolve("item")
		So(found, ShouldBeTrue)
		So(kind, ShouldEqual, core.SymbolLocal)
		So(resolved, ShouldEqual, first)

		st.EnterScope()
		shadow, ok := st.DeclareLocal("item", core.TypeString)
		So(ok, ShouldBeTrue)

		resolved, kind, found = st.Resolve("item")
		So(found, ShouldBeTrue)
		So(kind, ShouldEqual, core.SymbolLocal)
		So(resolved, ShouldEqual, shadow)

		st.ExitScope()
		resolved, kind, found = st.Resolve("item")
		So(found, ShouldBeTrue)
		So(kind, ShouldEqual, core.SymbolLocal)
		So(resolved, ShouldEqual, first)
	})
}

func TestSymbolTable_GetConstant(t *testing.T) {
	Convey("SymbolTable should return constant values by operand", t, func() {
		st := newSymbolTable()

		addr := st.AddConstant(runtime.NewString("value"))
		So(addr.IsConstant(), ShouldBeTrue)
		So(st.Constant(addr), ShouldEqual, runtime.NewString("value"))
	})
}

func TestSymbolTable_GetVariable(t *testing.T) {
	Convey("SymbolTable should resolve nearest local, then global, and report missing names", t, func() {
		st := newSymbolTable()

		globalReg := bytecode.NewRegister(100)
		So(st.AssignGlobal("target", core.TypeInt, globalReg), ShouldBeTrue)

		resolved, kind, found := st.Resolve("target")
		So(found, ShouldBeTrue)
		So(kind, ShouldEqual, core.SymbolGlobal)
		So(resolved, ShouldEqual, globalReg)

		localReg := bytecode.NewRegister(10)
		So(st.AssignLocal("target", core.TypeString, localReg), ShouldBeTrue)

		resolved, kind, found = st.Resolve("target")
		So(found, ShouldBeTrue)
		So(kind, ShouldEqual, core.SymbolLocal)
		So(resolved, ShouldEqual, localReg)

		st.EnterScope()
		innerReg := bytecode.NewRegister(11)
		So(st.AssignLocal("target", core.TypeBool, innerReg), ShouldBeTrue)

		resolved, kind, found = st.Resolve("target")
		So(found, ShouldBeTrue)
		So(kind, ShouldEqual, core.SymbolLocal)
		So(resolved, ShouldEqual, innerReg)

		st.ExitScope()
		resolved, kind, found = st.Resolve("target")
		So(found, ShouldBeTrue)
		So(kind, ShouldEqual, core.SymbolLocal)
		So(resolved, ShouldEqual, localReg)

		resolved, kind, found = st.Resolve("missing")
		So(found, ShouldBeFalse)
		So(kind, ShouldEqual, core.SymbolLocal)
		So(resolved, ShouldEqual, bytecode.NoopOperand)
	})
}

func TestSymbolTable_HiddenBindingIdentity(t *testing.T) {
	Convey("SymbolTable should resolve hidden captures by identity without exposing them by name", t, func() {
		st := newSymbolTable()
		st.EnterScope()

		hidden, ok := st.DeclareLocalWithOptions("value", core.TypeInt, core.BindingOptions{
			ID:     core.BindingID(1),
			Hidden: true,
		})
		So(ok, ShouldBeTrue)

		visible, ok := st.DeclareLocalWithOptions("value", core.TypeString, core.BindingOptions{
			ID: core.BindingID(2),
		})
		So(ok, ShouldBeTrue)

		binding, found := st.ResolveBinding("value")
		So(found, ShouldBeTrue)
		So(binding.Register, ShouldEqual, visible)

		binding, found = st.ResolveBindingByID(core.BindingID(1))
		So(found, ShouldBeTrue)
		So(binding.Register, ShouldEqual, hidden)
		So(binding.Hidden, ShouldBeTrue)

		binding, found = st.ResolveBindingByID(core.BindingID(2))
		So(found, ShouldBeTrue)
		So(binding.Register, ShouldEqual, visible)

		visibleVariables := st.VisibleVariables()
		So(visibleVariables, ShouldHaveLength, 1)
		So(visibleVariables[0].ID, ShouldEqual, core.BindingID(2))

		localVariables := st.LocalVariables()
		So(localVariables, ShouldHaveLength, 1)
		So(localVariables[0].ID, ShouldEqual, core.BindingID(2))

		projectedVariables := st.ProjectionVariables()
		So(projectedVariables, ShouldHaveLength, 2)
	})
}

func TestSymbolTable_ProjectionKeepsShadowedMutableBinding(t *testing.T) {
	for _, outer := range []struct {
		bind func(*core.SymbolTable, string, core.ValueType, core.BindingOptions) (bytecode.Operand, bool)
		name string
	}{
		{name: "global", bind: (*core.SymbolTable).DeclareGlobalWithOptions},
		{name: "local", bind: (*core.SymbolTable).DeclareLocalWithOptions},
	} {
		t.Run(outer.name, func(t *testing.T) {
			st := newSymbolTable()
			reg, ok := outer.bind(st, "value", core.TypeInt, core.BindingOptions{ID: 1, Mutable: true})
			if !ok {
				t.Fatal("expected mutable declaration")
			}

			st.EnterScope()
			if _, ok := st.DeclareLocalWithOptions("value", core.TypeString, core.BindingOptions{ID: 2}); !ok {
				t.Fatal("expected shadowing declaration")
			}

			st.EnterScope()
			projected := st.ProjectionVariables()
			if len(projected) != 1 || projected[0].Register != reg || projected[0].ID != 1 || !projected[0].Hidden {
				t.Fatalf("projection = %+v, want one hidden snapshot of binding 1", projected)
			}

			visible, ok := st.ResolveBinding("value")
			if !ok || visible.ID != 2 {
				t.Fatalf("name lookup = %+v, want binding 2", visible)
			}
		})
	}
}

func TestSymbolTable_GetVariableOrConstant(t *testing.T) {
	Convey("SymbolTable should enforce duplicate checks for AssignLocal and AssignGlobal", t, func() {
		st := newSymbolTable()

		firstLocal := bytecode.NewRegister(1)
		secondLocal := bytecode.NewRegister(2)
		So(st.AssignLocal("local", core.TypeInt, firstLocal), ShouldBeTrue)
		So(st.AssignLocal("local", core.TypeString, secondLocal), ShouldBeFalse)

		resolved, kind, found := st.Resolve("local")
		So(found, ShouldBeTrue)
		So(kind, ShouldEqual, core.SymbolLocal)
		So(resolved, ShouldEqual, firstLocal)

		st.EnterScope()
		So(st.AssignLocal("local", core.TypeString, secondLocal), ShouldBeTrue)
		resolved, kind, found = st.Resolve("local")
		So(found, ShouldBeTrue)
		So(kind, ShouldEqual, core.SymbolLocal)
		So(resolved, ShouldEqual, secondLocal)
		st.ExitScope()

		firstGlobal := bytecode.NewRegister(20)
		secondGlobal := bytecode.NewRegister(21)
		So(st.AssignGlobal("global", core.TypeInt, firstGlobal), ShouldBeTrue)
		So(st.AssignGlobal("global", core.TypeBool, secondGlobal), ShouldBeFalse)

		resolved, kind, found = st.Resolve("global")
		So(found, ShouldBeTrue)
		So(kind, ShouldEqual, core.SymbolGlobal)
		So(resolved, ShouldEqual, firstGlobal)
	})
}

// Each mutation must invalidate facts on its own, even if other changes
// normally advance the revision during the same statement.
func TestSymbolTable_RevisionAdvancesOnEveryMutation(t *testing.T) {
	check := func(t *testing.T, st *core.SymbolTable, before uint64) {
		t.Helper()

		if after := st.Revision(); after <= before {
			t.Fatalf("revision = %d after mutation, want more than %d", after, before)
		}
	}

	t.Run("EnterScope", func(t *testing.T) {
		st := newSymbolTable()
		before := st.Revision()
		st.EnterScope()
		check(t, st, before)
	})

	t.Run("AssignLocalWithOptions", func(t *testing.T) {
		st := newSymbolTable()
		before := st.Revision()
		if !st.AssignLocalWithOptions("value", core.TypeInt, bytecode.NewRegister(1), core.BindingOptions{}) {
			t.Fatal("expected local binding")
		}

		check(t, st, before)
	})

	t.Run("AssignGlobalWithOptions", func(t *testing.T) {
		st := newSymbolTable()
		before := st.Revision()
		if !st.AssignGlobalWithOptions("value", core.TypeInt, bytecode.NewRegister(1), core.BindingOptions{}) {
			t.Fatal("expected global binding")
		}

		check(t, st, before)
	})

	t.Run("SetBindingType", func(t *testing.T) {
		st := newSymbolTable()
		if _, ok := st.DeclareLocal("value", core.TypeString); !ok {
			t.Fatal("expected declaration")
		}

		binding, ok := st.ResolveBinding("value")
		if !ok {
			t.Fatal("expected binding")
		}

		before := st.Revision()
		st.SetBindingType(binding, core.TypeInt)
		check(t, st, before)

		if resolved, ok := st.ResolveBinding("value"); !ok || resolved.Type != core.TypeInt {
			t.Fatalf("name lookup = %+v, want type %v", resolved, core.TypeInt)
		}
	})

	declareRow := func(t *testing.T, st *core.SymbolTable) {
		t.Helper()

		st.EnterScope()

		if _, ok := st.DeclareLocalWithOptions("row", core.TypeInt, core.BindingOptions{ID: 1}); !ok {
			t.Fatal("expected row declaration")
		}
	}

	for _, tc := range []struct {
		expire func(*core.SymbolTable)
		name   string
	}{
		{(*core.SymbolTable).ExitScope, "ExitScope"},
		{(*core.SymbolTable).ReplaceRowScope, "ReplaceRowScope"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			st := newSymbolTable()
			declareRow(t, st)

			before := st.Revision()
			tc.expire(st)
			check(t, st, before)

			if binding, ok := st.ResolveBinding("row"); ok {
				t.Fatalf("expired row still resolves to %+v", binding)
			}
		})
	}

	for _, tc := range []struct {
		restore func(*core.ScopeProjection)
		name    string
	}{
		{(*core.ScopeProjection).PrepareArrayRestore, "PrepareArrayRestore"},
		{func(p *core.ScopeProjection) { p.RestoreFromObject(bytecode.NewRegister(20)) }, "RestoreFromObject"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			registers := core.NewRegisterAllocator()
			st := core.NewSymbolTable(registers, nil)
			declareRow(t, st)
			projection := core.NewScopeProjection(registers, core.NewEmitter(), st, core.NewTypeTracker(), st.ProjectionVariables())
			st.ExitScope()
			st.EnterScope()

			before := st.Revision()
			tc.restore(projection)
			check(t, st, before)

			if binding, ok := st.ResolveBinding("row"); !ok || binding.ID != 1 {
				t.Fatalf("name lookup = %+v, want the restored binding 1", binding)
			}
		})
	}
}
