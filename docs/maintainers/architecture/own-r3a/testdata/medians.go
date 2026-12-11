// Summarize the five samples of each workload in campaign.go's output.
package main

import (
	"bufio"
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"
)

type sample struct{ ns, bytes, alloc float64 }

func number(s string) float64 {
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		panic(err)
	}
	return v
}
func main() {
	f, err := os.Open(os.Args[1])
	if err != nil {
		panic(err)
	}
	defer f.Close()
	rows := map[string][]sample{}
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		s := strings.Fields(scanner.Text())
		if len(s) == 0 || !strings.HasPrefix(s[0], "BenchmarkR3Dispatch/") {
			continue
		}
		if len(s) != 10 || s[3] != "ns/op" || s[7] != "B/op" || s[9] != "allocs/op" {
			panic(scanner.Text())
		}
		rows[s[0]] = append(rows[s[0]], sample{number(s[2]), number(s[6]), number(s[8])})
	}
	if err := scanner.Err(); err != nil {
		panic(err)
	}
	if len(rows) != 70 {
		panic("expected 70 workloads")
	}
	var names []string
	for name := range rows {
		names = append(names, name)
	}
	sort.Strings(names)
	fmt.Println("variant\tcalls\tworkload\tfrequency\tvariadic\tns/query\tns/call\tB/query\tallocs/query\tmin_ns/query\tmax_ns/query")
	for _, name := range names {
		row := rows[name]
		if len(row) != 5 {
			panic("expected five samples: " + name)
		}
		ns, b, a := []float64{}, []float64{}, []float64{}
		for _, r := range row {
			ns = append(ns, r.ns)
			b = append(b, r.bytes)
			a = append(a, r.alloc)
		}
		sort.Float64s(ns)
		sort.Float64s(b)
		sort.Float64s(a)
		parts := strings.Split(name, "/")[1:]
		fmt.Printf("%s\t%.1f\t%.2f\t%.0f\t%.0f\t%.1f\t%.1f\n", strings.Join(parts, "\t"), ns[2], ns[2]/number(parts[1]), b[2], a[2], ns[0], ns[4])
	}
}
