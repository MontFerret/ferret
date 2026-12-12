package workloads

import (
	"context"
	"runtime"
	"testing"

	ferret "github.com/MontFerret/ferret/v2"
	"github.com/MontFerret/ferret/v2/pkg/compiler"
	ferretruntime "github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/source"
	"github.com/MontFerret/ferret/v2/pkg/stdlib"
	"github.com/MontFerret/ferret/v2/pkg/vm"
)

const (
	retentionQuery = `RETURN FOR i IN 1..@n LET r = OPEN(i) RETURN USE(r)`
	spikeResources = 100_000
)

type heapSample struct {
	bytes   uint64
	objects uint64
}

// liveHeap returns the heap that survives two forced collections.
func liveHeap() heapSample {
	runtime.GC()
	runtime.GC()

	var ms runtime.MemStats

	runtime.ReadMemStats(&ms)

	return heapSample{bytes: ms.HeapAlloc, objects: ms.HeapObjects}
}

func (h heapSample) since(base heapSample) (bytes, objects int64) {
	return int64(h.bytes) - int64(base.bytes), int64(h.objects) - int64(base.objects)
}

// TestRetention reports how much heap a long-lived machine and a pooled plan
// keep alive between executions: in steady state, and after one execution
// that opened many resources. Lines that start with #retention are collected
// by the runner.
func TestRetention(t *testing.T) {
	t.Run("vm", retentionVM)
	t.Run("engine", retentionEngine)
}

func retentionVM(t *testing.T) {
	ctx := context.Background()
	stats := &Stats{}

	c, err := compiler.New()
	if err != nil {
		t.Fatal(err)
	}

	program, err := c.Compile(ctx, source.NewAnonymous(retentionQuery))
	if err != nil {
		t.Fatal(err)
	}

	machine, err := vm.New(program)
	if err != nil {
		t.Fatal(err)
	}

	environment := func(n int) *vm.Environment {
		env, err := vm.NewEnvironment([]vm.EnvironmentOption{
			vm.WithNamespace(stdlib.New()),
			vm.WithFunctionsRegistrar(stats.Register),
			vm.WithParam("n", ferretruntime.NewInt(n)),
		})
		if err != nil {
			t.Fatal(err)
		}

		return env
	}

	small, spike := environment(10), environment(spikeResources)

	run := func(env *vm.Environment, times int) {
		for i := 0; i < times; i++ {
			result, err := machine.Run(ctx, env)
			if err != nil {
				t.Fatal(err)
			}

			if err := result.Close(); err != nil {
				t.Fatal(err)
			}
		}
	}

	run(small, 1000)

	base := liveHeap()
	done := 0

	for _, checkpoint := range []int{50_000, 100_000, 200_000} {
		run(small, checkpoint-done)
		done = checkpoint

		bytes, objects := liveHeap().since(base)
		t.Logf("#retention vm     steady-state after %6d runs of 10 resources: %+8d B %+6d objects", checkpoint, bytes, objects)
	}

	before := liveHeap()

	run(spike, 1)
	run(small, 100)

	bytes, objects := liveHeap().since(before)
	t.Logf("#retention vm     after one run of %d resources and 100 small runs: %+9d B %+6d objects", spikeResources, bytes, objects)
	t.Logf("#retention vm     opened=%d leaked=%d extra-close=%d", stats.Opened.Load(), stats.Leaked(), stats.Extra.Load())

	runtime.KeepAlive(machine)

	if err := machine.Close(); err != nil {
		t.Fatal(err)
	}
}

func retentionEngine(t *testing.T) {
	ctx := context.Background()
	stats := &Stats{}

	eng, err := ferret.New(ferret.WithFunctionsRegistrar(func(ns ferretruntime.Namespace) {
		stats.Register(ns.Function())
	}))
	if err != nil {
		t.Fatal(err)
	}

	plan, err := eng.Compile(ctx, ferret.NewAnonymousSource(retentionQuery))
	if err != nil {
		t.Fatal(err)
	}

	run := func(n, times int) {
		for i := 0; i < times; i++ {
			session, err := plan.NewSession(ctx, ferret.WithSessionRuntimeParam("n", ferretruntime.NewInt(n)))
			if err != nil {
				t.Fatal(err)
			}

			output, err := session.Run(ctx)
			if err != nil {
				t.Fatal(err)
			}

			if _, err := output.Collect(ctx); err != nil {
				t.Fatal(err)
			}

			if err := output.Close(); err != nil {
				t.Fatal(err)
			}

			if err := session.Close(); err != nil {
				t.Fatal(err)
			}
		}
	}

	run(10, 1000)

	base := liveHeap()

	run(10, 20_000)

	bytes, objects := liveHeap().since(base)
	t.Logf("#retention engine steady-state after %6d sessions of 10 resources: %+8d B %+6d objects", 20_000, bytes, objects)

	before := liveHeap()

	run(spikeResources, 1)
	run(10, 100)

	bytes, objects = liveHeap().since(before)
	t.Logf("#retention engine after one session of %d resources and 100 small sessions: %+9d B %+6d objects", spikeResources, bytes, objects)
	t.Logf("#retention engine opened=%d leaked=%d extra-close=%d", stats.Opened.Load(), stats.Leaked(), stats.Extra.Load())

	runtime.KeepAlive(plan)

	if err := plan.Close(); err != nil {
		t.Fatal(err)
	}

	if err := eng.Close(); err != nil {
		t.Fatal(err)
	}
}
