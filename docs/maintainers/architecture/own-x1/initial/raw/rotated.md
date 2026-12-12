| Benchmark | Input | Median ns/op | [p25, p75] ns/op | ops/s | B/op | allocs/op | Δ ns/op vs first |
| --- | --- | ---: | ---: | ---: | ---: | ---: | ---: |
| `BenchmarkOrdinary/Deep-2` | `plain` | 2499.5 | [2486.25, 2567] | 400080.02 | 2576 | 129 | — |
| `BenchmarkOrdinary/Deep-2` | `scope` | 2578 | [2540.5, 2603.75] | 387897.60 | 2656 | 131 | +3.14% |
| `BenchmarkOrdinary/Fixed-2` | `plain` | 5574 | [5534.25, 5615] | 179404.38 | 4368 | 9 | — |
| `BenchmarkOrdinary/Fixed-2` | `scope` | 5659 | [5590.75, 5719.5] | 176709.67 | 4448 | 11 | +1.52% |
| `BenchmarkOrdinary/FreshVM-2` | `plain` | 403.45 | [397.95, 410.475] | 2478621.89 | 848 | 18 | — |
| `BenchmarkOrdinary/FreshVM-2` | `scope` | 445.65 | [440, 449.775] | 2243913.38 | 928 | 20 | +10.46% |
| `BenchmarkOrdinary/Host-2` | `plain` | 7091.5 | [7022.25, 7248.25] | 141013.89 | 6416 | 137 | — |
| `BenchmarkOrdinary/Host-2` | `scope` | 7242 | [7076.75, 7348.25] | 138083.40 | 6496 | 139 | +2.12% |
| `BenchmarkOrdinary/Loop-2` | `plain` | 5603.5 | [5552, 5643] | 178459.89 | 4376 | 10 | — |
| `BenchmarkOrdinary/Loop-2` | `scope` | 5615.5 | [5587, 5652.75] | 178078.53 | 4456 | 12 | +0.21% |
| `BenchmarkOrdinary/Scalar-2` | `plain` | 24.63 | [24.43, 24.66] | 40600893.22 | 0 | 0 | — |
| `BenchmarkOrdinary/Scalar-2` | `scope` | 61.275 | [59.715, 62.86] | 16319869.44 | 80 | 2 | +148.78% |
| `BenchmarkOrdinary/UDF-2` | `plain` | 9768.5 | [9724.5, 9868.75] | 102369.86 | 4376 | 10 | — |
| `BenchmarkOrdinary/UDF-2` | `scope` | 9845 | [9827.75, 9875.5] | 101574.40 | 4456 | 12 | +0.78% |
