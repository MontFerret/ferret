# matched · 16 rounds per build

Medians across processes. Quartiles interpolate at (N − 1)p. Rates use reciprocal median latency. Paired change and its quartiles use same-round latency ratios relative to plain. Positive means slower. Rows do not imply matching lifetime guarantees.

| Workload | Build | ns/op | p25–p75 | ops/s | B/op | allocs/op | Paired change | p25–p75 |
| --- | --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Ordinary/Deep | plain | 2705.5 | 2667.8–2752.0 | 369617 | 2792 | 132 | — | — |
| Ordinary/Deep | A | 2698.5 | 2672.8–2749.8 | 370576 | 2824 | 132 | -0.5% | -2.0% to +1.2% |
| Ordinary/Deep | B | 2737.0 | 2682.0–2782.8 | 365364 | 2824 | 132 | +1.0% | -2.2% to +4.4% |
| Ordinary/Deep | C | 2709.0 | 2666.5–2755.2 | 369140 | 2824 | 132 | +0.1% | -1.4% to +1.4% |
| Ordinary/Fixed | plain | 8515.0 | 8356.2–8564.2 | 117440 | 5608 | 20 | — | — |
| Ordinary/Fixed | A | 8560.5 | 8408.2–8649.2 | 116816 | 5640 | 20 | +0.4% | -0.8% to +2.9% |
| Ordinary/Fixed | B | 8636.5 | 8514.8–8742.0 | 115788 | 5640 | 20 | +1.2% | -0.4% to +2.8% |
| Ordinary/Fixed | C | 8854.5 | 8767.2–9029.0 | 112937 | 5640 | 20 | +5.3% | +1.8% to +7.3% |
| Ordinary/FreshVM | plain | 1132.5 | 1053.0–1173.5 | 883002 | 2504 | 22 | — | — |
| Ordinary/FreshVM | A | 1182.0 | 1121.8–1215.0 | 846024 | 2664 | 22 | +5.6% | -1.2% to +12.9% |
| Ordinary/FreshVM | B | 1182.0 | 1154.5–1216.0 | 846024 | 2664 | 22 | +3.3% | +1.1% to +14.0% |
| Ordinary/FreshVM | C | 1218.0 | 1190.2–1250.0 | 821018 | 2664 | 22 | +7.6% | +3.0% to +19.1% |
| Ordinary/Host | plain | 10154.5 | 9916.2–10435.8 | 98479 | 7656 | 148 | — | — |
| Ordinary/Host | A | 10202.5 | 10091.2–10422.2 | 98015 | 7688 | 148 | +0.8% | -2.3% to +2.3% |
| Ordinary/Host | B | 10092.5 | 9986.5–10347.5 | 99083 | 7688 | 148 | -0.1% | -2.1% to +1.4% |
| Ordinary/Host | C | 10607.0 | 10428.5–10841.8 | 94277 | 7688 | 148 | +5.9% | +1.8% to +10.1% |
| Ordinary/Loop | plain | 7137.5 | 6998.8–7299.0 | 140105 | 4456 | 11 | — | — |
| Ordinary/Loop | A | 7178.5 | 7047.0–7266.8 | 139305 | 4488 | 11 | +0.4% | -2.2% to +4.5% |
| Ordinary/Loop | B | 7189.0 | 7070.2–7325.5 | 139101 | 4488 | 11 | +1.1% | -0.8% to +2.6% |
| Ordinary/Loop | C | 7225.5 | 7171.0–7330.2 | 138399 | 4488 | 11 | +1.7% | -0.4% to +3.5% |
| Ordinary/Scalar | plain | 107.8 | 106.5–108.4 | 9280742 | 80 | 1 | — | — |
| Ordinary/Scalar | A | 141.4 | 138.3–147.2 | 7072136 | 112 | 1 | +32.0% | +30.5% to +37.6% |
| Ordinary/Scalar | B | 139.4 | 138.5–143.2 | 7171029 | 112 | 1 | +30.2% | +29.3% to +32.3% |
| Ordinary/Scalar | C | 139.6 | 137.4–143.8 | 7165890 | 112 | 1 | +29.4% | +26.9% to +34.8% |
| Ordinary/UDF | plain | 12831.0 | 12747.0–13090.2 | 77936 | 4456 | 11 | — | — |
| Ordinary/UDF | A | 12681.5 | 12617.0–12898.2 | 78855 | 4488 | 11 | -0.9% | -2.6% to +0.8% |
| Ordinary/UDF | B | 12931.0 | 12759.0–13174.2 | 77334 | 4488 | 11 | +1.0% | -0.9% to +2.9% |
| Ordinary/UDF | C | 12872.0 | 12624.5–12969.2 | 77688 | 4488 | 11 | -0.3% | -1.6% to +0.8% |
