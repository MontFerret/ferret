package main

import (
	"slices"
	"strings"

	"example.org/ownx2i/internal/corpus"
)

const rounds = 16

// Same 21 inherited X2f rows and acquisition-free subset as X2g.
func guardrails(id string) []string {
	if base(id) == "B0" {
		return nil
	}

	rows := strings.Fields("VM/constant VM/fixed1 VM/fixed128 VM/get1 VM/get128 VM/native8 VM/nested17 Engine/reuse Engine/fresh Count/scan8 Count/measured8 Count/borrow8 Reverse/host2 Reverse/native2")
	if base(id) == "NG" || base(id) == "NC" {
		return rows
	}

	return append(rows, "Cursor/eagerFirst", "Cursor/never", "Cursor/lazyFirst", "Cursor/lazy8", "Cursor/lazy128", "Destination/success", "Destination/failure")
}

func applications(id string, held bool) []string {
	var list []string
	for _, r := range corpus.Rows {
		if (held || !r.Held) && corpus.Eligible(r, base(id)) {
			list = append(list, "App/"+r.Name)
		}
	}

	return list
}

func base(id string) string {
	return strings.TrimPrefix(id, "dup=")
}

func options(duration, selector string) []string {
	return []string{"-test.run=^$", "-test.bench=" + selector, "-test.benchmem", "-test.benchtime=" + duration, "-test.cpu=2", "-test.count=1", "-test.timeout=120s"}
}

func selector(rows []string) string {
	var groups, names []string
	for _, row := range rows {
		group, name, ok := strings.Cut(row, "/")
		if !ok || name == "" {
			panic(row)
		}

		if !slices.Contains(groups, group) {
			groups = append(groups, group)
		}

		names = append(names, name)
	}

	return "^Benchmark(" + strings.Join(groups, "|") + ")$/^(" + strings.Join(names, "|") + ")$"
}
