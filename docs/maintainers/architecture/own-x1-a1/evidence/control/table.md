# control · 16 rounds per build

Medians across processes. Quartiles interpolate at (N − 1)p. Rates use reciprocal median latency. Paired change and its quartiles use same-round latency ratios relative to plain. Positive means slower. Rows do not imply matching lifetime guarantees.

| Workload | Build | ns/op | p25–p75 | ops/s | B/op | allocs/op | Paired change | p25–p75 |
| --- | --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Ordinary/Deep | plain | 2613.5 | 2555.5–2746.0 | 382629 | 2792 | 132 | — | — |
| Ordinary/Deep | A | 2672.0 | 2580.0–2698.5 | 374251 | 2824 | 132 | +1.2% | -2.6% to +4.2% |
| Ordinary/Deep | B | 2643.5 | 2609.0–2739.8 | 378286 | 2824 | 132 | +1.6% | -0.8% to +4.7% |
| Ordinary/Deep | C | 2615.5 | 2585.5–2675.0 | 382336 | 2824 | 132 | +1.0% | -3.5% to +5.5% |
| Ordinary/Fixed | plain | 8423.5 | 8304.8–8525.5 | 118715 | 5608 | 20 | — | — |
| Ordinary/Fixed | A | 8586.5 | 8367.5–8841.2 | 116462 | 5640 | 20 | +1.1% | -0.6% to +6.2% |
| Ordinary/Fixed | B | 8533.5 | 8354.5–8685.0 | 117185 | 5640 | 20 | +1.4% | -0.8% to +3.1% |
| Ordinary/Fixed | C | 8830.0 | 8665.2–9081.2 | 113250 | 5640 | 20 | +5.6% | +3.2% to +6.6% |
| Ordinary/FreshVM | plain | 1082.5 | 1024.5–1124.2 | 923788 | 2504 | 22 | — | — |
| Ordinary/FreshVM | A | 1157.5 | 1115.5–1196.8 | 863931 | 2664 | 22 | +6.9% | +1.1% to +15.5% |
| Ordinary/FreshVM | B | 1180.0 | 1103.2–1226.5 | 847458 | 2664 | 22 | +8.6% | +5.1% to +13.2% |
| Ordinary/FreshVM | C | 1148.0 | 1119.5–1205.0 | 871080 | 2664 | 22 | +9.0% | +1.4% to +14.2% |
| Ordinary/Host | plain | 9927.0 | 9663.5–10248.2 | 100735 | 7656 | 148 | — | — |
| Ordinary/Host | A | 10205.5 | 9880.8–10382.5 | 97986 | 7688 | 148 | +1.3% | -0.9% to +3.0% |
| Ordinary/Host | B | 10088.5 | 9927.2–10281.2 | 99123 | 7688 | 148 | +1.8% | -1.5% to +6.0% |
| Ordinary/Host | C | 10281.0 | 10091.5–10689.5 | 97267 | 7688 | 148 | +4.3% | +3.7% to +5.7% |
| Ordinary/Loop | plain | 6972.0 | 6861.5–7124.8 | 143431 | 4456 | 11 | — | — |
| Ordinary/Loop | A | 7008.5 | 6909.8–7094.5 | 142684 | 4488 | 11 | -0.5% | -1.4% to +2.9% |
| Ordinary/Loop | B | 7138.0 | 7055.2–7231.0 | 140095 | 4488 | 11 | +2.2% | -0.3% to +3.7% |
| Ordinary/Loop | C | 7028.5 | 6929.2–7102.2 | 142278 | 4488 | 11 | +1.2% | -1.4% to +2.6% |
| Ordinary/Scalar | plain | 105.4 | 103.1–106.5 | 9487666 | 80 | 1 | — | — |
| Ordinary/Scalar | A | 139.7 | 138.4–141.0 | 7160759 | 112 | 1 | +32.8% | +31.1% to +36.6% |
| Ordinary/Scalar | B | 140.6 | 137.5–145.2 | 7112376 | 112 | 1 | +33.1% | +29.1% to +36.9% |
| Ordinary/Scalar | C | 137.6 | 135.9–141.8 | 7264802 | 112 | 1 | +30.2% | +27.7% to +34.3% |
| Ordinary/UDF | plain | 12591.5 | 12437.2–12808.2 | 79419 | 4456 | 11 | — | — |
| Ordinary/UDF | A | 12623.5 | 12310.2–12889.5 | 79217 | 4488 | 11 | +0.3% | -1.6% to +1.4% |
| Ordinary/UDF | B | 12535.5 | 12420.8–12756.8 | 79773 | 4488 | 11 | +0.1% | -0.7% to +1.4% |
| Ordinary/UDF | C | 12579.0 | 12443.0–12742.0 | 79498 | 4488 | 11 | +0.7% | -0.8% to +2.0% |
