//go:build go1.24

package heap_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"runtime/pprof"
	"testing"
	"weak"

	fr "github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/vm"
)

const rows = 128
const amount = 8 << 20

type (
	probe struct {
		t      *testing.T
		name   string
		base   runtime.MemStats
		refs   []weak.Pointer[byte]
		calls  int
		size   int
		closes int
		held   context.Context
	}

	key    struct{}
	invoke func(context.Context, ...fr.Value) (fr.Value, error)
)

// TestRoots runs in a dedicated process. The ordinary trials collect no profiles.
func TestRoots(t *testing.T) {
	values := "(FOR i IN 1..128 RETURN BLOBX(i))"
	ordinary(t, "result", "RETURN "+values)

	if historical() {
		historicalControl(t)

		return
	}

	ordinary(t, "scratch", "RETURN DROPX("+values+", 2, 3, 4, 5)")
	ordinary(t, "frame", "FUNC consume(x) => DROPX(x)\nRETURN consume("+values+")")
	ordinary(t, "param", "RETURN DROPX(@data)")
	ordinary(t, "binding", "RETURN BOUNDX()")
	ordinary(t, "context", "RETURN HOLDX()")
	additional(t)
}

func newProbe(t *testing.T, name string, count int) *probe {
	return &probe{t: t, name: name, refs: make([]weak.Pointer[byte], 0, count)}
}

//go:noinline
func (p *probe) blob(size int) fr.Binary {
	data := make(fr.Binary, size)
	if size > 0 {
		data[0] = 7
		p.refs = append(p.refs, weak.Make(&data[0]))
	}

	return data
}

// Sample before inspecting weak references. A positive weak count only
// describes the sampled collections. It does not imply indefinite retention.
func (p *probe) sample(phase string) {
	runtime.GC()
	runtime.GC()

	var stats runtime.MemStats
	runtime.ReadMemStats(&stats)

	if phase == "base" {
		p.base = stats
	}

	live := 0
	for _, ref := range p.refs {
		if ref.Value() != nil {
			live++
		}
	}

	delta := func(x, y uint64) int64 { return int64(x) - int64(y) }
	fmt.Printf("HEAP\t%s\t%s\t%d\t%d\t%d\t%d\t%d\t%d\t%d\t%d\t%d\n",
		p.name, phase, delta(stats.HeapAlloc, p.base.HeapAlloc), delta(stats.HeapObjects, p.base.HeapObjects),
		delta(stats.HeapInuse, p.base.HeapInuse), delta(stats.HeapSys, p.base.HeapSys), delta(stats.HeapReleased, p.base.HeapReleased),
		len(p.refs), live, p.calls, p.closes)

	dir := os.Getenv("X1A1_PROFILE")
	if dir == "" || (phase != "open" && phase != "idle" && phase != "closed" && phase != "clear-registers" && phase != "clear-parent") {
		return
	}

	file, err := os.Create(filepath.Join(dir, p.name+"-"+phase+".pprof"))
	check(p.t, err)
	check(p.t, pprof.WriteHeapProfile(file))
	check(p.t, file.Close())
}

func check(t *testing.T, err error) {
	t.Helper()

	if err != nil {
		t.Fatal(err)
	}
}

func verifyList(t *testing.T, v fr.Value, size int) {
	list := v.(fr.List)
	n, err := list.Length(context.Background())
	check(t, err)

	if n != rows {
		t.Fatal(n)
	}

	for i := range rows {
		item, err := list.At(context.Background(), fr.Int(i))
		check(t, err)

		b := item.(fr.Binary)
		if len(b) != size || (size > 0 && b[0] != 7) {
			t.Fatal("payload", i, len(b))
		}
	}
}

// No callback captures the parameter or payload list. The binding case
// deliberately captures its own payload so cache retention is visible.
func (p *probe) environment(size int) (*vm.Environment, context.Context) {
	ctx := context.Background()
	opts := []vm.EnvironmentOption{
		bind("BLOBX", func(_ context.Context, _ ...fr.Value) (fr.Value, error) {
			p.calls++

			return p.blob(p.size / rows), nil
		}),
		bind("DROPX", func(_ context.Context, args ...fr.Value) (fr.Value, error) {
			if p.name == "param" {
				if len(args[0].(fr.Binary)) != size {
					p.t.Fatal("parameter")
				}
			} else {
				verifyList(p.t, args[0], size/rows)
			}

			if p.name == "scratch" && len(args) != 5 {
				p.t.Fatal("arity")
			}

			return fr.Int(7), nil
		}),
	}

	switch p.name {
	case "param":
		opts = append(opts, vm.WithParam("data", p.blob(size)))
	case "binding":
		value := p.blob(size)
		opts = append(opts, bind("BOUNDX", func(_ context.Context, _ ...fr.Value) (fr.Value, error) {
			if len(value) != size {
				p.t.Fatal("binding")
			}

			runtime.KeepAlive(value)

			return fr.Int(7), nil
		}))
	case "context":
		ctx = context.WithValue(ctx, key{}, p.blob(size))
		opts = append(opts, bind("HOLDX", func(c context.Context, _ ...fr.Value) (fr.Value, error) {
			if len(c.Value(key{}).(fr.Binary)) != size {
				p.t.Fatal("context")
			}

			p.held = c

			return fr.Int(7), nil
		}))
	}

	env, err := vm.NewEnvironment(opts)
	check(p.t, err)

	return env, ctx
}

func ordinary(t *testing.T, name, query string) {
	p := newProbe(t, name, rows)
	machine := compile(t, query)
	run := func(size int) *observation {
		env, ctx := p.environment(size)
		p.size = size
		p.calls = 0
		result := machine.run(ctx, env)
		switch name {
		case "result", "original":
			verifyList(t, result.root(), size/rows)
		default:
			if result.root() != fr.Int(7) {
				t.Fatal(name, result.root())
			}
		}

		if (name == "result" || name == "original" || name == "frame" || name == "scratch") && p.calls != rows {
			t.Fatalf("%s calls %d", name, p.calls)
		}

		return result
	}

	check(t, run(0).close())
	p.held = nil
	p.sample("base")
	result := run(amount)
	p.sample("open")
	check(t, result.close())

	if !historical() {
		p.sample("closed")
		runtime.KeepAlive(result)
	}

	result = nil
	machine.park()
	p.sample("idle")
	machine.resume()
	if name == "original" {
		machine.clear()
		p.sample("clear-registers")
	}

	p.held = nil
	p.sample("host-drop")
	check(t, run(0).close())
	p.held = nil
	p.sample("reuse")
	machine.dispose()
	p.sample("disposed")
	runtime.KeepAlive(machine)
}
