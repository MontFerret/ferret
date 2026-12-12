# layout · 14 rounds per build

Medians across processes. Quartiles interpolate at (N − 1)p. Rates use reciprocal median latency. Paired change and its quartiles use same-round latency ratios relative to C. Positive means slower. Rows do not imply matching lifetime guarantees.

| Workload | Build | ns/op | p25–p75 | ops/s | B/op | allocs/op | Paired change | p25–p75 |
| --- | --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Managed/Aliases | C | 890.5 | 874.0–913.1 | 1123028 | 1240 | 27 | — | — |
| Managed/Aliases | compact | 895.4 | 877.4–913.4 | 1116819 | 1240 | 28 | +0.1% | -0.3% to +0.8% |
| Managed/Conversion | C | 719.0 | 707.0–733.0 | 1390917 | 936 | 21 | — | — |
| Managed/Conversion | compact | 709.2 | 702.8–732.7 | 1410139 | 936 | 22 | -0.7% | -2.0% to +0.8% |
| Managed/Eager | C | 2051.5 | 2042.0–2130.2 | 487448 | 2538 | 47 | — | — |
| Managed/Eager | compact | 2082.5 | 2052.5–2167.2 | 480192 | 2538 | 48 | +0.3% | -1.1% to +3.4% |
| Managed/Overlap | C | 1579.5 | 1570.0–1652.5 | 633112 | 2208 | 46 | — | — |
| Managed/Overlap | compact | 1588.5 | 1574.2–1612.2 | 629525 | 2208 | 48 | +0.5% | -3.3% to +1.4% |
| Ordinary/Fixed | C | 8368.0 | 8239.2–8475.2 | 119503 | 5640 | 20 | — | — |
| Ordinary/Fixed | compact | 8284.5 | 8229.0–8586.5 | 120707 | 5592 | 20 | -0.4% | -1.6% to +1.8% |
| Ordinary/Host | C | 9685.0 | 9584.8–10052.5 | 103252 | 7688 | 148 | — | — |
| Ordinary/Host | compact | 9807.5 | 9590.0–10016.5 | 101963 | 7640 | 148 | +0.1% | -0.8% to +1.1% |
| Ordinary/Scalar | C | 129.8 | 129.3–131.9 | 7707129 | 112 | 1 | — | — |
| Ordinary/Scalar | compact | 102.4 | 100.8–104.3 | 9765625 | 64 | 1 | -20.8% | -21.9% to -19.7% |
