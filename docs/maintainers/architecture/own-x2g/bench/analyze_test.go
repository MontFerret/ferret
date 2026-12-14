package main

import (
	"bytes"
	"fmt"
	"os/exec"
	"slices"
	"strings"
	"testing"
)

const evidence = "bf7fc3f25af78b77f440b6dac0f16007ea09a05f:docs/maintainers/architecture/own-x2f/evidence/"

func pinned(t *testing.T, name string) []byte {
	t.Helper()
	out, err := exec.Command("git", "show", evidence+name).Output()
	if err != nil {
		t.Fatalf("pinned X2f evidence %s is required: %v", name, err)
	}
	return out
}

// The generalized analyzer must reproduce X2f's committed summaries from
// X2f's committed raw samples, for the full campaign and for a focused one.
func TestReproducesX2fSummaries(t *testing.T) {
	for _, name := range []string{"samples.txt:summary.tsv", "focus/constant-F.txt:focus/constant-F.tsv", "review/reuse-N.txt:review/reuse-N.tsv"} {
		raw, want, _ := strings.Cut(name, ":")
		var got bytes.Buffer
		summarize(bytes.NewReader(pinned(t, raw)), &got, nil, x2f())
		if !bytes.Equal(got.Bytes(), pinned(t, want)) {
			t.Errorf("%s does not reproduce %s", raw, want)
		}
	}
}

func campaign(arms []string, drop string, ns func(arm string, round int) float64) string {
	var b strings.Builder
	b.WriteString("arms " + strings.Join(arms, " ") + "\n")
	for i, id := range arms {
		sum := strings.Repeat(string(rune('a'+i)), 64)
		if of, ok := strings.CutPrefix(id, "dup="); ok {
			sum = strings.Repeat(string(rune('a'+slices.Index(arms, of))), 64)
		}
		b.WriteString("binary " + id + " " + sum + "\n")
	}
	for r := 1; r <= rounds; r++ {
		for i, id := range order(r, arms) {
			fmt.Fprintf(&b, "round %d arm %d %s t\n", r, i+1, id)
			for _, row := range inventory(id) {
				if id+" "+row == drop && r == 3 {
					continue
				}
				fmt.Fprintf(&b, "Benchmark%s-2 100 %g ns/op 64 B/op 1 allocs/op\n", row, ns(id, r))
			}
			b.WriteString("PASS\n")
		}
	}
	return b.String()
}

func TestPairsWithinRounds(t *testing.T) {
	arms := []string{"X", "G", "NX", "NG", "B0", "dup=G"}
	// The candidate is 10% faster in every round while both drift together.
	log := campaign(arms, "", func(arm string, round int) float64 {
		v := 100 + float64(round)
		if arm == "G" || arm == "dup=G" {
			v *= 0.9
		}
		return v
	})
	var out bytes.Buffer
	analyze(strings.NewReader(log), &out, []string{"G/X", "G/dup=G", "G/B0"})
	for _, want := range []string{"G/X\tVM/constant\t16\t-10.00\t-10.00\t-10.00", "G/dup=G\tVM/constant\t16\t0.00\t0.00\t0.00", "G/B0\tEngine/fresh\t16\t-10.00"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("missing %q in\n%s", want, out.String())
		}
	}
	if strings.Contains(out.String(), "G/B0\tCount/scan8") || strings.Contains(out.String(), "B0\tVM/fixed1\t") {
		t.Error("B0 reported a row outside its limited inventory")
	}
}

func TestRejectsBrokenCampaigns(t *testing.T) {
	arms := []string{"X", "G", "dup=G"}
	flat := func(string, int) float64 { return 100 }
	for name, log := range map[string]string{
		"missing row":      campaign(arms, "G VM/constant", flat),
		"wrong order":      strings.Replace(campaign(arms, "", flat), "round 1 arm 1 X", "round 1 arm 1 G", 1),
		"false duplicate":  strings.Replace(campaign(arms, "", flat), "binary dup=G "+strings.Repeat("b", 64), "binary dup=G "+strings.Repeat("c", 64), 1),
		"shared candidate": strings.Replace(campaign(arms, "", flat), "binary G "+strings.Repeat("b", 64), "binary G "+strings.Repeat("a", 64), 1),
		"truncated":        campaign(arms, "", flat)[:4000],
	} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("%s accepted", name)
				}
			}()
			analyze(strings.NewReader(log), new(bytes.Buffer), nil)
		}()
	}
}
