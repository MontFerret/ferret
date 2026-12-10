package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

type gcPoint struct {
	Mode      string  `json:"mode"`
	Count     int     `json:"count"`
	Held      int     `json:"held"`
	Consulted bool    `json:"consulted"`
	LiveNS    float64 `json:"live_gc_ns"`
	PauseNS   float64 `json:"live_stw_ns"`
	ReleaseNS float64 `json:"release_gc_ns"`
}

func (c *campaign) gcSummary() error {
	var output strings.Builder
	output.WriteString("# Forced-GC cost control\n\nAutomatic GC disabled during construction; GOMAXPROCS=1. Each cell: median [min,max] across six order-balanced fresh processes. Wall time of forced GC is not amortized production GC cost. STW is PauseTotalNs delta for the live collection.\n\n| Variant | Consulted | Mode | Calls | Held | Live GC ms [range] | Live STW µs | After-release GC ms [range] |\n| --- | --- | --- | ---: | ---: | ---: | ---: | ---: |\n")
	for _, name := range []string{"batched", "independent", "two-word"} {
		file, err := os.Open(filepath.Join(c.out, "gc-"+name+".jsonl"))
		if err != nil {
			return err
		}
		points := map[string][]gcPoint{}
		scan := bufio.NewScanner(file)
		for scan.Scan() {
			line := scan.Text()
			i := strings.Index(line, "GC_RECORD ")
			if i < 0 {
				continue
			}
			var p gcPoint
			if err := json.Unmarshal([]byte(line[i+10:]), &p); err != nil {
				file.Close()
				return err
			}
			key := fmt.Sprintf("%v/%s/%08d", p.Consulted, p.Mode, p.Count)
			points[key] = append(points[key], p)
		}
		file.Close()
		if err := scan.Err(); err != nil {
			return err
		}
		if len(points) != 16 {
			return fmt.Errorf("%s has %d GC cells, want 16", name, len(points))
		}
		var keys []string
		for key := range points {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		for _, key := range keys {
			ps := points[key]
			if len(ps) != 6 {
				return fmt.Errorf("%s GC %s has %d points", name, key, len(ps))
			}
			var live, pause, released []float64
			for _, p := range ps {
				live = append(live, p.LiveNS/1e6)
				pause = append(pause, p.PauseNS/1e3)
				released = append(released, p.ReleaseNS/1e6)
			}
			sort.Float64s(live)
			sort.Float64s(released)
			p := ps[0]
			fmt.Fprintf(&output, "| %s | %v | %s | %d | %d | %.3f [%.3f,%.3f] | %.3f | %.3f [%.3f,%.3f] |\n", name, p.Consulted, p.Mode, p.Count, p.Held, median(live), live[0], live[len(live)-1], median(pause), median(released), released[0], released[len(released)-1])
		}
	}
	return os.WriteFile(filepath.Join(c.out, "gc-summary.md"), []byte(output.String()), 0644)
}
