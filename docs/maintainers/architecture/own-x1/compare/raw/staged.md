| Benchmark | Input | Median ns/op | [p25, p75] ns/op | ops/s | B/op | allocs/op | Δ ns/op vs first |
| --- | --- | ---: | ---: | ---: | ---: | ---: | ---: |
| `BenchmarkStaged/N0-2` | `main` | 59.82 | [59.2475, 60.285] | 16716817.12 | 160 | 5 | — |
| `BenchmarkStaged/N0-2` | `feature` | 59.655 | [59.0375, 59.765] | 16763054.23 | 160 | 5 | -0.28% |
| `BenchmarkStaged/N1-2` | `main` | 301.5 | [300.575, 304.325] | 3316749.59 | 624 | 16 | — |
| `BenchmarkStaged/N1-2` | `feature` | 299.35 | [298.275, 300.875] | 3340571.24 | 624 | 16 | -0.71% |
| `BenchmarkStaged/N128-2` | `main` | 26206.5 | [26115.75, 26443.25] | 38158.47 | 45328 | 1159 | — |
| `BenchmarkStaged/N128-2` | `feature` | 26296 | [26209.25, 26401.25] | 38028.60 | 45328 | 1159 | +0.34% |
