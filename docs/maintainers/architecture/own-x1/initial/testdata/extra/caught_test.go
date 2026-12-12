package ferret_test

import (
	"context"
	"errors"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/asm"
	"github.com/MontFerret/ferret/v2/pkg/compiler"
	"github.com/MontFerret/ferret/v2/pkg/file"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/vm"
)

func TestCaughtLoop(t *testing.T) {
	for _, level := range []compiler.OptimizationLevel{compiler.O0, compiler.O1} {
		for _, limit := range []string{"", "LIMIT 1"} {
			s := &x1Source{}
			calls := 0
			query := "LET r = (FOR i IN @src " + limit + " RETURN FAILX())? RETURN r"
			p, err := compiler.New(compiler.WithOptimizationLevel(level)).Compile(file.NewAnonymousSource(query))
			x1Check(t, err)
			env, err := vm.NewEnvironment([]vm.EnvironmentOption{vm.WithParam("src", s), vm.WithFunction("FAILX", func(context.Context, ...runtime.Value) (runtime.Value, error) {
				calls++

				return nil, errors.New("fail")
			})})
			x1Check(t, err)
			v, err := vm.New(p).Run(context.Background(), env)
			dis, errDis := asm.Disassemble(p)
			x1Check(t, errDis)
			t.Logf("level=%v limit=%q calls=%d result=%T err=%v closes=%d catch=%v\n%s", level, limit, calls, v, err, s.cursor.closes, p.CatchTable, dis)
			x1Check(t, err)

			want := 1
			if limit != "" {
				want = 0
			}

			if calls != 1 || s.opens != 1 || s.cursor.closes != want {
				t.Fatal("unexpected call, iterator or close count")
			}
		}
	}
}

func TestRebind(t *testing.T) {
	p, err := compiler.New().Compile(file.NewAnonymousSource("RETURN TENANTX()"))
	x1Check(t, err)
	reused := vm.New(p)

	for _, id := range []runtime.Int{1, 2} {
		env, err := vm.NewEnvironment([]vm.EnvironmentOption{vm.WithFunction("TENANTX", func(context.Context, ...runtime.Value) (runtime.Value, error) {
			return id, nil
		})})
		x1Check(t, err)
		a, err := reused.Run(context.Background(), env)
		x1Check(t, err)
		b, err := vm.New(p).Run(context.Background(), env)
		x1Check(t, err)
		t.Logf("requested=%v reused=%v fresh=%v", id, a, b)

		if b != id || a != runtime.Int(1) {
			t.Fatal("historical binding behavior changed")
		}
	}
}
