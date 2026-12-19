package vm_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/MontFerret/ferret/v2/pkg/bytecode"
	r "github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/vm"
	"github.com/MontFerret/ferret/v2/test/spec"
)

func TestJWaitDispatch(t *testing.T) {
	const one = `LET obj = @obs
RETURN WAITFOR EVENT "a" IN obj`
	const three = `LET obj = @obs
RETURN WAITFOR EVENT ALL {
 "a" IN obj
 "b" IN obj
 "c" IN obj
}`
	const two = `LET obj = @obs
RETURN WAITFOR EVENT ANY {
 "a" IN obj
 "b" IN obj
}`
	for _, tc := range []struct {
		name, query string
		op          bytecode.Opcode
	}{
		{"fresh", one, bytecode.OpStream},
		{"loan", one, bytecode.OpStream},
		{"rollback", three, bytecode.OpStreamGroup},
		{"cancel", two, bytecode.OpStreamGroup},
	} {
		t.Run(tc.name, func(t *testing.T) {
			program, err := spec.Compile(tc.query)
			if err != nil {
				t.Fatal(err)
			}
			var emitted bool
			for pc, i := range program.Bytecode {
				if i.Opcode == tc.op || i.Opcode == bytecode.OpStreamIter || i.Opcode == bytecode.OpClose {
					t.Log(pc, i.String())
				}
				if i.Opcode == tc.op {
					emitted = true
				}
			}
			if !emitted {
				t.Fatal("missing dispatch")
			}
			m, err := vm.New(program)
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
			defer cancel()
			w := &jWait{Value: r.String("source"), a: make(chan struct{}), b: make(chan struct{}), mode: tc.name, fault: errors.New("third setup"), cancel: cancel}
			w.loan = &jArm{owner: w, name: "loan"}
			env, err := vm.NewEnvironment([]vm.EnvironmentOption{vm.WithNamespace(spec.Stdlib()), vm.WithParam("obs", w)})
			if err != nil {
				t.Fatal(err)
			}
			res, runErr := m.Run(ctx, env)
			var root r.Value
			if res != nil {
				root = res.Root()
				if e := res.Close(); e != nil {
					t.Error(e)
				}
			}
			if e := m.Close(); e != nil {
				t.Error(e)
			}
			w.mu.Lock()
			t.Logf("grants=%d subscribe=%d physicalStarts=%d peak=%d reads=%d events=%v outstanding=%d root=%v err=%v", w.grants, w.subscribes, w.starts, w.peak, w.reads, w.events, w.live, root, runErr)
			live, order := w.live, slices.Clone(w.order)
			w.mu.Unlock()
			switch tc.name {
			case "loan":
				msg, ok := <-w.loan.Read(t.Context())
				if !ok || msg.Value() != r.Int(7) || len(order) != 0 || root != r.Int(7) || runErr != nil {
					t.Error("loan no longer usable")
				}
			case "fresh":
				if root != r.Int(7) || runErr != nil || !slices.Equal(order, []string{"a"}) || live != 0 {
					t.Error("fresh settlement")
				}
			case "rollback":
				if !errors.Is(runErr, w.fault) || live != 0 || !slices.Equal(order, []string{"b", "a"}) {
					t.Error("require cause and reverse physical rollback")
				}
			case "cancel":
				slices.Sort(order)
				if !errors.Is(runErr, context.Canceled) || live != 0 || !slices.Equal(order, []string{"a", "b"}) {
					t.Error("require both subscription releases on cancellation")
				}
			}
		})
	}
}
