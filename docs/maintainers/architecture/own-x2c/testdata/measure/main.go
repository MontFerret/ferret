// Run from the bundle. One process per round and one binary across all arms.
package main

import (
	"bytes"
	"flag"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
)

type (
	sample     struct{ ns, bytes, allocations float64 }
	comparison struct {
		name          string
		before, after sample
		p, adj        float64
		pairs         int
	}
)

func check(err error) {
	if err != nil {
		panic(err)
	}
}

func number(v string) float64 { x, e := strconv.ParseFloat(v, 64); check(e); return x }

func median(s []float64) float64 {
	slices.Sort(s)

	return (s[len(s)/2] + s[(len(s)-1)/2]) / 2
}

func center(rows []sample) sample {
	var n, b, a []float64
	for _, s := range rows {
		n = append(n, s.ns)
		b = append(b, s.bytes)
		a = append(a, s.allocations)
	}

	return sample{median(n), median(b), median(a)}
}

// One-sided sign test, excluding ties. Use all predeclared pairs per family.
func probability(a, b []sample) float64 {
	var pos, neg int
	for i, s := range a {
		if b[i].ns > s.ns {
			pos++
		} else if b[i].ns < s.ns {
			neg++
		}
	}

	n := pos + neg
	term := math.Exp2(-float64(n))
	p := 0.
	for i := 0; i <= neg; i++ {
		p += term
		term *= float64(n-i) / float64(i+1)
	}

	return min(1, p)
}

func summarize(rows map[string][]sample, rounds int) string {
	var names []string
	families := map[string][]*comparison{}
	var all []*comparison
	for k, vs := range rows {
		if len(vs) != rounds {
			panic(k)
		}

		names = append(names, k)
	}

	slices.Sort(names)
	var out strings.Builder
	for _, k := range names {
		if strings.HasSuffix(k, "/shared") {
			continue
		}

		a := rows[k]
		if !strings.HasSuffix(k, "/plain") {
			m := center(a)
			fmt.Fprintf(&out, "%s\t\t\t\t%.3f\t%.0f\t%.0f\t\t\t\t\t\t%d\n", k, m.ns, m.bytes, m.allocations, rounds)

			continue
		}

		name := strings.TrimSuffix(k, "/plain")
		b := rows[name+"/shared"]
		if len(b) != len(a) {
			panic(name)
		}

		row := &comparison{name: name, before: center(a), after: center(b), p: probability(a, b), pairs: len(a)}
		family, _, _ := strings.Cut(name, "/")
		families[family] = append(families[family], row)
		all = append(all, row)
	}

	for _, f := range families {
		sort.Slice(f, func(i, j int) bool { return f[i].p < f[j].p })
		prev := 0.
		for i, v := range f {
			prev = max(prev, min(1, v.p*float64(len(f)-i)))
			v.adj = prev
		}
	}

	for _, v := range all {
		a, b := v.before, v.after
		fmt.Fprintf(&out, "%s\t%.3f\t%.0f\t%.0f\t%.3f\t%.0f\t%.0f\t%+.3f\t%+.2f\t%+.2f\t%.6g\t%.6g\t%d\n", v.name, a.ns, a.bytes, a.allocations, b.ns, b.bytes, b.allocations, b.ns-a.ns, 100*(b.ns/a.ns-1), 100*(a.ns/b.ns-1), v.p, v.adj, v.pairs)
	}

	return out.String()
}

const columns = "case\tbase_ns\tbase_B\tbase_alloc\tstudy_ns\tstudy_B\tstudy_alloc\tdelta_ns\ttime_pct\tthroughput_pct\tp\tholm\tpairs\n"

// Check all cells from disk, including ABBA order and pairing by round.
func verify(dir string) {
	for phase, count := range map[string]int{"screen": 56, "confirm": 40, "explain": 38} {
		rounds := 16
		if phase == "screen" {
			rounds = 8
		}

		path := filepath.Join(dir, phase)
		raw, err := os.ReadFile(path + ".tsv")
		check(err)
		rows := map[string][]sample{}
		lines := strings.Split(strings.TrimSpace(string(raw)), "\n")[1:]
		if len(lines) != count*rounds {
			panic("missing samples")
		}

		for i, line := range lines {
			f := strings.Fields(line)
			round := i / count
			order := "forward"
			if round%4 == 1 || round%4 == 2 {
				order = "backward"
			}

			if len(f) != 7 || f[0] != strconv.Itoa(round+1) || f[1] != order || len(rows[f[2]]) != round || number(f[3]) <= 0 {
				panic(line)
			}

			rows[f[2]] = append(rows[f[2]], sample{number(f[4]), number(f[5]), number(f[6])})
		}

		want, err := os.ReadFile(path + "-summary.tsv")
		check(err)
		if string(want) != columns+summarize(rows, rounds) {
			panic("summary mismatch: " + phase)
		}

		fmt.Println(phase, len(lines), "samples verified")
	}
}

func main() {
	lab := flag.String("lab", "", "prepared baseline module")
	out := flag.String("out", "", "output directory")
	explain := flag.Bool("explain", false, "attribution controls only")
	checkOnly := flag.Bool("verify", false, "recompute saved tables without benchmarking")
	flag.Parse()
	if *checkOnly {
		verify(*out)
		return
	}

	if *lab == "" || *out == "" {
		panic("supply -lab and -out")
	}

	check(os.MkdirAll(*out, 0755))
	bin, err := filepath.Abs(filepath.Join(*lab, "study.test"))
	check(err)
	check(os.Setenv("GOMAXPROCS", "1"))
	check(os.Setenv("GOGC", "100"))
	check(os.Setenv("GOWORK", "off"))
	check(os.Setenv("CGO_ENABLED", "0"))
	check(os.Unsetenv("BACKWARD"))
	check(os.Unsetenv("CONFIRM"))
	cmd := exec.Command("go", "test", "-c", "-o", bin)
	cmd.Dir = *lab
	cmd.Stderr = os.Stderr
	check(cmd.Run())
	fmt.Println(runtime.Version(), runtime.GOOS, runtime.GOARCH)
	phases, bench := []string{"screen", "confirm"}, "BenchmarkStudy"
	if *explain {
		phases, bench = []string{"explain"}, "BenchmarkExplain"
	}

	for _, phase := range phases {
		rounds, duration := 8, "100ms"
		if *explain {
			rounds = 16
		}

		if phase == "confirm" {
			rounds, duration = 16, "200ms"
			check(os.Setenv("CONFIRM", "yes"))
		}

		raw := new(bytes.Buffer)
		fmt.Fprintln(raw, "round\torder\tcase\titers\tns\tbytes\tallocs")
		rows := map[string][]sample{}
		for i := range rounds {
			cmd := exec.Command(bin, "-test.run=^$", "-test.bench=^"+bench+"$", "-test.benchmem", "-test.benchtime="+duration, "-test.cpu=1")
			cmd.Env = os.Environ()
			order := "forward"
			if i%4 == 1 || i%4 == 2 {
				order = "backward"
				cmd.Env = append(cmd.Env, "BACKWARD=yes")
			}

			cmd.Stderr = os.Stderr
			output, err := cmd.Output()
			if err != nil {
				fmt.Println(string(output))
				panic(err)
			}

			seen := 0
			for line := range strings.Lines(string(output)) {
				if !strings.HasPrefix(line, bench+"/") {
					continue
				}

				f := strings.Fields(line)
				if len(f) != 8 {
					panic(line)
				}

				name := strings.TrimPrefix(f[0], bench+"/")
				rows[name] = append(rows[name], sample{number(f[2]), number(f[4]), number(f[6])})
				fmt.Fprintf(raw, "%d\t%s\t%s\t%s\t%s\t%s\t%s\n", i+1, order, name, f[1], f[2], f[4], f[6])
				seen++
			}

			if seen == 0 || seen != len(rows) {
				panic("incomplete round")
			}

			fmt.Println(time.Now().UTC(), phase, i+1, seen)
		}

		check(os.WriteFile(filepath.Join(*out, phase+".tsv"), raw.Bytes(), 0644))
		summary := columns + summarize(rows, rounds)
		check(os.WriteFile(filepath.Join(*out, phase+"-summary.tsv"), []byte(summary), 0644))
	}
}
