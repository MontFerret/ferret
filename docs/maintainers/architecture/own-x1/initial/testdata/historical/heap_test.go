package ownx1_test

import (
	"context"
	"runtime"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/compiler"
	"github.com/MontFerret/ferret/v2/pkg/file"
	fr "github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/vm"
)

func heap() int64 {
	runtime.GC()
	runtime.GC()

	var m runtime.MemStats
	runtime.ReadMemStats(&m)

	return int64(m.HeapAlloc)
}

func TestHeapRegisters(t *testing.T) {
	prog, err := compiler.New(compiler.WithOptimizationLevel(compiler.O1)).Compile(file.NewSource("heap", "FOR i IN 1..128 RETURN BLOBX(i)"))
	if err != nil {
		t.Fatal(err)
	}

	size := 0
	calls := 0
	env, err := vm.NewEnvironment([]vm.EnvironmentOption{vm.WithFunction("BLOBX", func(_ context.Context, _ ...fr.Value) (fr.Value, error) {
		calls++
		return make(fr.Binary, size), nil
	})})
	if err != nil {
		t.Fatal(err)
	}

	machine := vm.New(prog)
	run := func() {
		calls = 0

		if _, err := machine.Run(context.Background(), env); err != nil || calls != 128 {
			t.Fatalf("calls=%d err=%v", calls, err)
		}
	}
	run()
	base := heap()
	size = 65536
	run()
	discarded := heap()
	size = 0
	run()
	reused := heap()
	runtime.KeepAlive(machine)

	t.Logf("heap bytes base=%d after_discard=%+d after_reuse=%+d", base, discarded-base, reused-base)
}
