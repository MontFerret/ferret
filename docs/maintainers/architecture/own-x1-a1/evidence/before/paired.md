| Benchmark | Input | Median ns/op | [p25, p75] ns/op | ops/s | B/op | allocs/op | Δ ns/op vs first |
| --- | --- | ---: | ---: | ---: | ---: | ---: | ---: |
| `BenchmarkItems/N1-2` | `main` | 654.6 | [640.375, 680] | 1527650.47 | 552 | 11 | — |
| `BenchmarkItems/N1-2` | `feature` | 713.6 | [703.05, 737.85] | 1401345.29 | 680 | 12 | +9.01% |
| `BenchmarkItems/N128-2` | `main` | 28704.5 | [28379.25, 29901] | 34837.74 | 12648 | 395 | — |
| `BenchmarkItems/N128-2` | `feature` | 30457 | [30051.75, 30755.25] | 32833.17 | 13800 | 404 | +6.11% |
| `BenchmarkOrdinary/Deep-2` | `main` | 2886.5 | [2841.25, 2966] | 346440.33 | 2664 | 131 | — |
| `BenchmarkOrdinary/Deep-2` | `feature` | 2947.5 | [2918.25, 3005.75] | 339270.57 | 2792 | 132 | +2.11% |
| `BenchmarkOrdinary/Fixed-2` | `main` | 8285 | [8226.5, 8537.5] | 120700.06 | 4456 | 11 | — |
| `BenchmarkOrdinary/Fixed-2` | `feature` | 9801 | [9617.75, 9902.75] | 102030.41 | 5608 | 20 | +18.30% |
| `BenchmarkOrdinary/FreshVM-2` | `main` | 1152 | [1114.75, 1211.75] | 868055.56 | 2424 | 22 | — |
| `BenchmarkOrdinary/FreshVM-2` | `feature` | 1171 | [1134.75, 1205.75] | 853970.96 | 2504 | 22 | +1.65% |
| `BenchmarkOrdinary/Host-2` | `main` | 10213 | [10083.5, 10268] | 97914.42 | 6504 | 139 | — |
| `BenchmarkOrdinary/Host-2` | `feature` | 11576.5 | [11403.25, 11996] | 86381.89 | 7656 | 148 | +13.35% |
| `BenchmarkOrdinary/Loop-2` | `main` | 8107.5 | [8022.5, 8201.5] | 123342.58 | 4440 | 11 | — |
| `BenchmarkOrdinary/Loop-2` | `feature` | 7985.5 | [7891.25, 8259.75] | 125226.97 | 4456 | 11 | -1.50% |
| `BenchmarkOrdinary/Scalar-2` | `main` | 104.25 | [101.8, 104.65] | 9592326.14 | 64 | 1 | — |
| `BenchmarkOrdinary/Scalar-2` | `feature` | 107.1 | [105.825, 108.6] | 9337068.16 | 80 | 1 | +2.73% |
| `BenchmarkOrdinary/UDF-2` | `main` | 13751.5 | [13550.5, 14052.75] | 72719.34 | 4440 | 11 | — |
| `BenchmarkOrdinary/UDF-2` | `feature` | 13226.5 | [13086.75, 13434] | 75605.79 | 4456 | 11 | -3.82% |
