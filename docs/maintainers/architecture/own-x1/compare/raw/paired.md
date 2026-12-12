| Benchmark | Input | Median ns/op | [p25, p75] ns/op | ops/s | B/op | allocs/op | Δ ns/op vs first |
| --- | --- | ---: | ---: | ---: | ---: | ---: | ---: |
| `BenchmarkItems/N1-2` | `main` | 572.35 | [556.5, 582.85] | 1747182.67 | 552 | 11 | — |
| `BenchmarkItems/N1-2` | `feature` | 610.55 | [600.625, 640.025] | 1637867.50 | 680 | 12 | +6.67% |
| `BenchmarkItems/N128-2` | `main` | 26237.5 | [26144.75, 27399.5] | 38113.39 | 12648 | 395 | — |
| `BenchmarkItems/N128-2` | `feature` | 27553.5 | [26992.5, 27918.75] | 36293.03 | 13800 | 404 | +5.02% |
| `BenchmarkOrdinary/Deep-2` | `main` | 2681 | [2581, 2841.25] | 372995.15 | 2664 | 131 | — |
| `BenchmarkOrdinary/Deep-2` | `feature` | 2741 | [2694, 2747.5] | 364830.35 | 2792 | 132 | +2.24% |
| `BenchmarkOrdinary/Fixed-2` | `main` | 7763.5 | [7622.75, 7973] | 128807.88 | 4456 | 11 | — |
| `BenchmarkOrdinary/Fixed-2` | `feature` | 8996.5 | [8862.5, 9082.25] | 111154.34 | 5608 | 20 | +15.88% |
| `BenchmarkOrdinary/FreshVM-2` | `main` | 952.4 | [929.575, 995.275] | 1049979.00 | 2424 | 22 | — |
| `BenchmarkOrdinary/FreshVM-2` | `feature` | 999.7 | [968.825, 1034] | 1000300.09 | 2504 | 22 | +4.97% |
| `BenchmarkOrdinary/Host-2` | `main` | 9246 | [9020, 9334.5] | 108154.88 | 6504 | 139 | — |
| `BenchmarkOrdinary/Host-2` | `feature` | 10368 | [10250.75, 10659.5] | 96450.62 | 7656 | 148 | +12.13% |
| `BenchmarkOrdinary/Loop-2` | `main` | 7496.5 | [7418.25, 7726.75] | 133395.58 | 4440 | 11 | — |
| `BenchmarkOrdinary/Loop-2` | `feature` | 7430 | [7351, 7599] | 134589.50 | 4456 | 11 | -0.89% |
| `BenchmarkOrdinary/Scalar-2` | `main` | 95.635 | [93.6575, 96.2975] | 10456422.86 | 64 | 1 | — |
| `BenchmarkOrdinary/Scalar-2` | `feature` | 100.41 | [98.1575, 102.2] | 9959167.41 | 80 | 1 | +4.99% |
| `BenchmarkOrdinary/UDF-2` | `main` | 12810 | [12564.5, 12931.25] | 78064.01 | 4440 | 11 | — |
| `BenchmarkOrdinary/UDF-2` | `feature` | 12388 | [12264, 12545.5] | 80723.28 | 4456 | 11 | -3.29% |
