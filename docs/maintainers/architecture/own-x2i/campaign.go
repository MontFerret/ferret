package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// A selection is replayed from the declared command as well as checked
// against the raw log. A screen can name at most six distinct non-held rows.
type selection struct {
	phase, duration string
	arms, subset    []string
	rows            map[string][]string
}

func selectRows(args []string) selection {
	s := selection{phase: args[0], subset: args[1:], rows: make(map[string][]string)}
	switch s.phase {
	case "survey":
		s.arms = []string{"G", "NG", "dup=G", "B0"}
		s.duration = "30ms"
	case "screen":
		s.arms = []string{"G", "C", "dup=C"}
		s.duration = "30ms"
		if len(s.subset) < 2 || len(s.subset) > 6 {
			panic("screen size")
		}
	case "confirm", "followup":
		s.arms = []string{"G", "C", "NG", "dup=C", "NC"}
		s.duration = "150ms"
		if s.phase == "followup" {
			if len(s.subset) != 1 {
				panic("follow-up requires one row")
			}

			s.duration = "600ms"
			if !slices.Contains(append(applications("NG", true), guardrails("NG")...), s.subset[0]) {
				s.arms = []string{"G", "C", "dup=C"}
			}
		}
	default:
		panic("unknown phase")
	}

	if (s.phase == "survey" || s.phase == "confirm") && len(s.subset) != 0 {
		panic("no subset allowed")
	}

	for _, id := range s.arms {
		rows := applications(id, s.phase == "confirm" || s.phase == "followup")
		if s.phase != "survey" {
			rows = append(rows, guardrails(id)...)
		}

		if len(s.subset) == 0 {
			s.rows[id] = rows

			continue
		}

		for _, name := range s.subset {
			if !slices.Contains(rows, name) || slices.Contains(s.rows[id], name) {
				panic("unavailable or duplicate row " + name)
			}

			s.rows[id] = append(s.rows[id], name)
		}
	}

	return s
}

// The inherited X2g fresh-process order rotates after each forward/reverse pair.
func order(round int, arms []string) []string {
	k := ((round - 1) / 2) % len(arms)
	ids := append(slices.Clone(arms[k:]), arms[:k]...)
	if round%2 == 0 {
		slices.Reverse(ids)
	}

	return ids
}

func run(dir string, limit time.Duration, s selection) {
	start := time.Now()
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	defer cancel()
	host()
	fmt.Println("limit", limit, "start", start.UTC().Format(time.RFC3339Nano))
	fmt.Println("phase", strings.Join(append([]string{s.phase}, s.subset...), " "))
	fmt.Println("duration", s.duration, "rounds", rounds)
	fmt.Println("arms", strings.Join(s.arms, " "))
	exes := make(map[string]string)
	for _, id := range s.arms {
		exes[id] = binary(dir, id)
		fmt.Println("binary", id, digest(exes[id]))
		fmt.Println("options", id, strings.Join(options(s.duration, selector(s.rows[id])), " "))
	}

	for r := 1; r <= rounds; r++ {
		b, err := exec.CommandContext(ctx, "sysctl", "-n", "vm.loadavg").Output()
		must(err)
		fmt.Println("load", strings.TrimSpace(string(b)))
		for j, id := range order(r, s.arms) {
			fmt.Println("round", r, "arm", j+1, id, time.Now().UTC().Format(time.RFC3339Nano))
			c := exec.CommandContext(ctx, exes[id], options(s.duration, selector(s.rows[id]))...)
			c.Dir = filepath.Join(dir, base(id)+"-timed")
			c.Stdout = os.Stdout
			c.Stderr = os.Stdout
			must(c.Run())
		}
	}

	fmt.Println("finished", time.Now().UTC().Format(time.RFC3339Nano), time.Since(start))
}
