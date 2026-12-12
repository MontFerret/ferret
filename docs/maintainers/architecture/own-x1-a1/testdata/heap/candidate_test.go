package heap_test

import (
	"context"
	"io"
	"runtime"
	"testing"

	fr "github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/vm"
)

// One provider with subordinate data for A. All openings share its lifetime.
type provider struct {
	p       *probe
	payload []fr.Binary
}

func (v *provider) Close() error {
	for _, b := range v.payload {
		v.p.release(b)
	}

	v.payload = nil

	return nil
}

func (p *probe) release(b fr.Binary) {
	if len(b) > 0 && b[0] != 7 {
		p.t.Fatal("release payload")
	}

	p.closes++
}

func managed(t *testing.T) {
	captures(t, false)
	captures(t, true)

	if vm.XMode != "A" {
		expired(t)
	}
}

func captures(t *testing.T, publish bool) {
	name := "private"
	if publish {
		name = "published"
	}

	p := newProbe(t, name, rows)
	m := compile(t, "RETURN DROPX((FOR i IN 1..128 RETURN CAPX(i)))")
	size := 0
	open := func() (fr.Value, func() error, error) {
		payload := p.blob(size)

		return fr.Int(7), func() error {
			p.release(payload)

			return nil
		}, nil
	}
	capture := func(ctx context.Context, s vm.XScope, _ ...fr.Value) (fr.Value, error) {
		p.calls++
		if vm.XMode == "A" {
			if publish {
				service := vm.XDomain(ctx, func() io.Closer { return &provider{p: p} }).(*provider)
				service.payload = append(service.payload, p.blob(size))
			} else {
				p.release(p.blob(size))
			}

			return fr.Int(7), nil
		}

		v, a, err := s.Open(open)
		if err != nil {
			return nil, err
		}

		if publish {
			return v, s.Publish(a)
		}

		return v, s.Settle(a)
	}

	env, err := vm.NewEnvironment([]vm.EnvironmentOption{
		vm.XFunction("CAPX", vm.MayAcquire, capture),
		bind("DROPX", func(_ context.Context, _ ...fr.Value) (fr.Value, error) {
			return fr.Int(7), nil
		}),
	})
	check(t, err)

	run := func() *observation {
		p.calls, p.closes = 0, 0
		r := m.run(context.Background(), env)
		if r.root() != fr.Int(7) || p.calls != rows || (publish && p.closes != 0) || (!publish && p.closes != rows) {
			t.Fatal(name, p.calls, p.closes, r.root())
		}

		return r
	}
	closeResult := func(r *observation) {
		check(t, r.close())

		if p.closes != rows {
			t.Fatal(name, p.closes)
		}
	}

	closeResult(run())
	p.sample("base")
	empty := run()
	p.sample("empty-pending")
	closeResult(empty)
	p.sample("empty-drained")
	size = amount / rows
	r := run()
	p.sample("open")
	closeResult(r)
	p.sample("closed")
	runtime.KeepAlive(r)
	m.park()
	p.sample("idle")
	m.dispose()
}

// The host keeps ONLY a scope. Verify denial separately from reachability.
func expired(t *testing.T) {
	p := newProbe(t, "expired", 1)
	m := compile(t, "RETURN HOLDX()")
	var held vm.XScope
	env, err := vm.NewEnvironment([]vm.EnvironmentOption{
		vm.XFunction("HOLDX", vm.MayAcquire, func(_ context.Context, s vm.XScope, _ ...fr.Value) (fr.Value, error) {
			held = s

			return fr.Int(7), nil
		}),
	})
	check(t, err)
	check(t, m.run(context.Background(), env).close())
	held = nil
	p.sample("base")
	result := m.run(context.WithValue(context.Background(), key{}, p.blob(amount)), env)
	if result.root() != fr.Int(7) || held == nil {
		t.Fatal("scope")
	}

	deny := func() {
		_, _, err := held.Open(func() (fr.Value, func() error, error) {
			t.Fatal("expired factory entered")

			return nil, nil, nil
		})
		if err == nil {
			t.Fatal("expired admission succeeded")
		}
	}

	deny()
	p.sample("open")
	check(t, result.close())
	m.dispose()
	p.sample("idle")
	vm.X1ForgetParent(held)
	deny()
	p.sample("clear-parent")
	runtime.KeepAlive(held)
	held = nil
	p.sample("host-drop")
}
