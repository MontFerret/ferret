package main

import "testing"

func TestBalancedOrdersControlPositionAndDirection(t *testing.T) {
	for _, names := range [][]string{{"a", "b", "c"}, {"a", "b", "c", "d"}, {"a", "b", "c", "d", "e"}} {
		orders := balancedOrders(names)
		positions := map[string][]int{}
		before := map[[2]string]int{}
		for _, name := range names {
			positions[name] = make([]int, len(names))
		}
		for _, order := range orders {
			seen := map[string]bool{}
			for i, name := range order {
				if seen[name] {
					t.Fatal("repeated treatment", order)
				}
				seen[name] = true
				positions[name][i]++
				for _, later := range order[i+1:] {
					before[[2]string{name, later}]++
				}
			}
			if len(seen) != len(names) {
				t.Fatal("missing treatment", order)
			}
		}
		for name, counts := range positions {
			for _, count := range counts {
				if count != 2 {
					t.Fatal("position imbalance", name, counts)
				}
			}
		}
		for pair, count := range before {
			if count != before[[2]string{pair[1], pair[0]}] {
				t.Fatal("direction imbalance", pair)
			}
		}
	}
}

func TestOverlayRejectsMissingAndAmbiguousAnchors(t *testing.T) {
	for _, source := range []string{"changed source", "anchor and anchor"} {
		if _, err := replaceOnce(source, "anchor", "replacement"); err == nil {
			t.Fatal("unsafe overlay accepted", source)
		}
	}
}

func TestComponentOrderBalancesEveryPair(t *testing.T) {
	names := []string{"a", "b", "c", "d", "e", "f", "g", "h", "i", "j", "k", "l", "m", "n", "o", "p", "q", "r", "s", "t", "u"}
	counts := map[[2]string]int{}
	for _, order := range componentOrders(names) {
		for i, name := range order {
			for _, later := range order[i+1:] {
				counts[[2]string{name, later}]++
			}
		}
	}
	for pair, count := range counts {
		if count != 4 || counts[[2]string{pair[1], pair[0]}] != 4 {
			t.Fatal("component pair imbalance", pair, count)
		}
	}
}

func TestIncompleteBenchmarkEvidenceIsRejected(t *testing.T) {
	complete := benchmarkValues{"BenchmarkControl": {"ns/op": {2}, "B/op": {0}, "allocs/op": {0}}}
	if err := validateBenchmarks(complete, 1, 1); err != nil {
		t.Fatal(err)
	}
	if err := validateBenchmarks(benchmarkValues{}, 1, 1); err == nil {
		t.Fatal("empty evidence accepted")
	}
	delete(complete["BenchmarkControl"], "allocs/op")
	if err := validateBenchmarks(complete, 1, 1); err == nil {
		t.Fatal("missing allocation evidence accepted")
	}
}
