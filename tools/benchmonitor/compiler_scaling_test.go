package main

import (
	"bytes"
	"path/filepath"
	"testing"
)

// The suite checks for missing families and differences between samples. A
// consistently missing leaf would pass both checks, so exercise the real Make
// selection once without imposing a timing threshold.
func TestCompilerScalingWarmInventory(t *testing.T) {
	const (
		pkg    = "github.com/MontFerret/ferret/v2/test/benchmarks"
		family = "BenchmarkCompilerScalingWarm"
	)

	ctx := t.Context()
	root := filepath.Join("..", "..")
	file := filepath.Join(root, ".github/benchmark-policy.json")

	p, err := loadPolicy(file)
	if err != nil {
		t.Fatal(err)
	}

	p.config, err = readSuiteConfig(ctx, file, "integration")
	if err != nil {
		t.Fatal(err)
	}

	w, err := inventory(ctx, root, "integration", p)
	if err != nil {
		t.Fatal(err)
	}

	if p.disabled(series{Package: pkg, Family: family}) {
		t.Fatal("compiler scaling is disabled in the integration suite")
	}

	var output bytes.Buffer
	if err := runCmd(ctx, root, &output, "make", "-s", "bench-integration", "BENCH_FILTER="+family, "BENCH_COUNT=1", "BENCH_TIME=1x"); err != nil {
		t.Fatalf("%v\n%s", err, &output)
	}

	rows, err := parseSample(&output, family, "", w)
	if err != nil {
		t.Fatal(err)
	}

	want := map[string]float64{
		"LiteralAddition/n=256/Full":  1028,
		"LiteralAddition/n=500/Full":  2004,
		"LiteralAddition/n=1000/Full": 4004,
		"SumArguments/n=256/Full":     778,
		"SumArguments/n=500/Full":     1510,
		"SumArguments/n=1000/Full":    3010,
	}
	if len(rows) != len(want) {
		t.Fatalf("got %d compiler scaling results, want %d", len(rows), len(want))
	}

	for name, size := range want {
		row, ok := rows[pkg+"#"+family+"/"+name]
		if !ok {
			t.Errorf("missing %s", name)

			continue
		}

		if got := row.Values["src-B"]; len(got) != 1 || got[0] != size {
			t.Errorf("%s source bytes = %v, want %g", name, got, size)
		}

		for _, metric := range metrics {
			if len(row.Values[metric]) != 1 {
				t.Errorf("%s missing %s", name, metric)
			}
		}
	}
}
