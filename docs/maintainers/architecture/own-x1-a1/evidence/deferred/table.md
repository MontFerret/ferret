# deferred · 18 rounds per build

Medians across processes. Quartiles interpolate at (N − 1)p. Rates use reciprocal median latency. Paired change and its quartiles use same-round latency ratios relative to B. Positive means slower. Rows do not imply matching lifetime guarantees.

| Workload | Build | ns/op | p25–p75 | ops/s | B/op | allocs/op | Paired change | p25–p75 |
| --- | --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Managed/Conditional/n0 | B | 31248.0 | 30095.8–32680.2 | 32002 | 35456 | 791 | — | — |
| Managed/Conditional/n0 | lazy | 15883.0 | 15177.8–16069.2 | 62960 | 13832 | 276 | -49.3% | -50.8% to -48.1% |
| Managed/Conditional/n0 | C | 11571.5 | 11416.2–11812.8 | 86419 | 7688 | 148 | -62.8% | -64.3% to -62.5% |
| Managed/Conditional/n1 | B | 31905.0 | 30880.0–33190.2 | 31343 | 35976 | 803 | — | — |
| Managed/Conditional/n1 | lazy | 16658.5 | 16235.8–16949.5 | 60029 | 14688 | 296 | -48.8% | -49.8% to -46.2% |
| Managed/Conditional/n1 | C | 12372.0 | 11990.2–12595.0 | 80828 | 8512 | 168 | -60.7% | -62.1% to -60.3% |
| Managed/Conditional/n128 | B | 76176.0 | 72987.5–78634.8 | 13127 | 87792 | 2073 | — | — |
| Managed/Conditional/n128 | lazy | 81476.0 | 79504.0–83142.0 | 12274 | 93936 | 2201 | +6.7% | +4.0% to +9.0% |
| Managed/Conditional/n128 | C | 74986.0 | 72959.8–77018.0 | 13336 | 83696 | 2073 | -3.0% | -4.4% to +1.3% |
| Managed/Conditional/n16 | B | 37774.5 | 36421.0–38240.0 | 26473 | 42096 | 953 | — | — |
| Managed/Conditional/n16 | lazy | 24644.5 | 23964.2–25192.5 | 40577 | 24048 | 521 | -34.3% | -35.3% to -33.5% |
| Managed/Conditional/n16 | C | 20293.0 | 19653.0–20943.2 | 49278 | 17392 | 393 | -45.1% | -48.3% to -43.8% |
