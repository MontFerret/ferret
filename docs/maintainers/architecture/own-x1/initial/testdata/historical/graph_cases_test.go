package ownx1_test

import "testing"

func TestGraphLiveReturn(t *testing.T) {
	for _, tc := range []struct {
		mode         string
		open, visits int
	}{
		{"R", 1024, 0}, {"P", 1, 0}, {"G", 1, 10000},
	} {
		p, result := graphRun(tc.mode, 1024, 10000, 0)
		if p.open != tc.open || p.stopped || result.visits != tc.visits || result.read() != 1024 {
			t.Fatalf("%s open=%d stopped=%t visits=%d value=%d", tc.mode, p.open, p.stopped, result.visits, result.read())
		}

		result.close()
		result.close()

		if !p.stopped || p.open != 0 || p.releases != 1024 || result.read() != -1 {
			t.Fatal("invalid final state", tc.mode)
		}
	}

	p, empty := graphRun("G", 0, 10000, 0)
	if empty.visits != 0 || !p.stopped || empty.read() != 0 {
		t.Fatal("empty batch should bypass tracing")
	}

	empty.close()
}

func TestGraphSharedCycle(t *testing.T) {
	p := &graphProvider{}
	a, b := p.acquire(0), p.acquire(0)
	nodes := []graphNode{
		{edges: []int{1, 2}},
		{view: a, edges: []int{3}},
		{edges: []int{3}},
		{view: a, edges: []int{0}},
	}

	result := p.handoff("G", []*graphLease{a, b}, nodes)
	if result.visits != 4 || p.open != 1 || result.read() != 1 || b.use() != -1 {
		t.Fatal("alias or cycle miscount")
	}

	result.close()

	if !p.stopped || p.releases != 2 {
		t.Fatal("undrained cycle")
	}
}

func TestGraphOpaque(t *testing.T) {
	for _, mode := range []string{"R", "P", "G"} {
		p := &graphProvider{}
		a, b := p.acquire(0), p.acquire(0)
		nodes := []graphNode{{opaque: true, edges: []int{1}}, {view: b}}
		var exports []*graphLease

		if mode == "P" {
			exports = []*graphLease{b}
		}

		result := p.handoff(mode, []*graphLease{a, b}, nodes, exports...)
		if result.read() != 2 || (mode == "G" && result.visits != 1) || (mode != "P" && p.open != 2) {
			t.Fatal("opaque edge", mode)
		}

		result.close()

		if p.releases != 2 || !p.stopped {
			t.Fatal("incomplete cleanup", mode)
		}
	}
}

// An undeclared mutation after selection violates the G and P assumptions.
// This test passes when the harness detects the resulting stale view.
func TestGraphHiddenMutation(t *testing.T) {
	for _, mode := range []string{"R", "P", "G"} {
		p := &graphProvider{}
		a := p.acquire(0)
		result := p.handoff(mode, []*graphLease{a}, []graphNode{{}})
		result.nodes[0].view = a

		if live := result.read() > 0; live != (mode == "R") {
			t.Fatal("unexpected liveness after mutation", mode)
		}

		result.close()

		if !p.stopped || p.releases != 1 {
			t.Fatal("incomplete cleanup", mode)
		}
	}
}

func TestGraphIndependentExport(t *testing.T) {
	p := &graphProvider{}
	a := p.acquire(0)
	worker := a.export()
	result := p.handoff("P", []*graphLease{a}, []graphNode{{view: a}}, a)
	result.close()

	if p.stopped || p.open != 1 || worker.use() != 1 {
		t.Fatal("shutdown while worker still holds an export")
	}

	worker.drop()

	if !p.stopped || p.releases != 1 || a.use() != -1 {
		t.Fatal("final worker release")
	}
}
