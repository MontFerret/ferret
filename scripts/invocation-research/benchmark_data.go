package main

import (
	"bufio"
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"
)

func validateBenchmarks(values benchmarkValues, workloads, samples int) error {
	if len(values) != workloads {
		return fmt.Errorf("benchmark evidence has %d workloads, want %d", len(values), workloads)
	}
	for name, metrics := range values {
		for _, metric := range []string{"ns/op", "B/op", "allocs/op"} {
			if len(metrics[metric]) != samples {
				return fmt.Errorf("%s has %d %s samples, want %d", name, len(metrics[metric]), metric, samples)
			}
		}
	}
	return nil
}

func readBenchmarks(path string) (benchmarkValues, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	values := benchmarkValues{}
	scan := bufio.NewScanner(file)
	for scan.Scan() {
		fields := strings.Fields(scan.Text())
		if len(fields) < 4 || !strings.HasPrefix(fields[0], "Benchmark") {
			continue
		}
		name := fields[0]
		if values[name] == nil {
			values[name] = map[string][]float64{}
		}
		for i := 2; i+1 < len(fields); i += 2 {
			value, err := strconv.ParseFloat(fields[i], 64)
			if err != nil {
				return nil, err
			}
			values[name][fields[i+1]] = append(values[name][fields[i+1]], value)
		}
	}
	return values, scan.Err()
}

func median(values []float64) float64 {
	if len(values) == 0 {
		return 0
	}
	copyValues := append([]float64(nil), values...)
	sort.Float64s(copyValues)
	n := len(copyValues)
	if n%2 == 0 {
		return (copyValues[n/2-1] + copyValues[n/2]) / 2
	}
	return copyValues[n/2]
}
