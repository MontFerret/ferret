# Price of the boundary

[Recommendation](README.md) · [Qualification](qualification.md) · [Replay](#replay)

Local Apple M2 Max, Darwin/arm64, Go 1.27.4. [Driver](testdata/measure/main.go) uses one non-race binary per campaign, CGO off, GOMAXPROCS 1, GOGC 100 and warm local dependencies. Both arms use the same benchmark body and inputs within each pair. Each fresh process runs the full selection. Reverse order on rounds two and three of every four. Desktop activity and some local verification overlapped. Do not extrapolate to Linux, other compilers, full workloads or a stripped VM.

Eight 100 ms [screening rounds](evidence/screen.tsv) price individual operations and densities. Sixteen new 200 ms [confirmation rounds](evidence/confirm.tsv) cover every ordinary pair. Sixteen 100 ms [attribution rounds](evidence/explain.tsv) isolate the observed regressions. Medians are per complete timed operation. Compare median latency and its reciprocal for serial throughput. Use the one-sided paired sign test on latency increases excluding ties, then Holm correction within each first-path family at adjusted p < 0.05, following [the repository method](https://github.com/MontFerret/ferret/blob/6c656a22056df37da4103596ba31510b4801c0f6/tools/benchmonitor/analysis.go#L281-L322). The 5% effect threshold triggers investigation and maintainer review. No waiver is implied. Equal-build one-call control moved −0.38%, adjusted p 0.77.

## Ordinary paths

[Confirmation table](evidence/confirm-summary.tsv). Left uses Background. Right forwards an existing execution context, except the last two rows where both sides receive the execution context and only the right creates a child. Charges exclude construction of the shared context here.

| Operation | ns before → after | B before → after | Allocations before → after |
| --- | ---: | ---: | ---: |
| Pass and store existing context | 3.008 → 3.011 | 0 → 0 | 0 → 0 |
| Cached SDK unary call | 8.170 → 8.143 | 0 → 0 | 0 → 0 |
| Dynamic Get | 3.838 → 3.855 | 0 → 0 | 0 → 0 |
| Measured COUNT | 5.974 → 6.040 | 0 → 0 | 0 → 0 |
| COUNT scan, eight rows | 53.280 → 53.180 | 8 → 8 | 1 → 1 |
| REVERSE, two native items | 72.690 → 109.750 | 56 → 56 | 2 → 2 |
| Scan with empty scope | 53.345 → 240.600 | 8 → 176 | 1 → 4 |
| Reverse with empty scope | 109.300 → 305.050 | 56 → 224 | 2 → 5 |

The last three increases are confirmed, adjusted p < 0.001. Scope creation repeats for each guarded operation. [The complete Build control](evidence/explain-summary.tsv) costs 102.75 → 357.15 ns, 56 → 288 B, 2 → 7 allocations for a reversal that opens nothing. A scope could span many rows, but extending it across traversals would change cleanup timing. No new declaration is available to select the fresh branch before dispatch.

[Trace](lab/probe_test.go) observes zero ownership-key reads over 128 ordinary native/get pairs, VM execution and reversal, then one on acquisition. The [call bodies](lab/bench_test.go) contain no ownership lock or atomic operation. [Array.New](https://github.com/MontFerret/ferret/blob/e48730424a7c1466c81b4fb34c826180b9c65be3/pkg/runtime/array.go) still calls Err. A prebuilt inert WithValue layer moved Err from 2.357 to 22.125 ns and reversal from 67.125 to 101.600 ns. Substituting the authority key for the inert layer changed reversal by +0.39% with adjusted p 1. This isolates a context-layer effect on an existing check. The key carried no measurable additional cost here. Do not sum these separate medians to predict a total.

## Short workloads stay visible

[VM pairs](lab/bench_test.go) use precompiled `RETURN 1` and nested `PICK` calls with a reused VM, empty or scalar result, and raw close. Keep the baseline's original VM bookkeeping identical. The experimental wrapper adds fresh authority, terminal sealing and a separate result object. Both sides do the same resource-free work. No equivalent managed guarantees are claimed for the bare VM.

| Calls | Plain → wrapped ns | Δ ns | B / allocations before → after | Time | Serial throughput |
| ---: | ---: | ---: | ---: | ---: | ---: |
| 0 | 138.15 → 394.40 | +256.25 | 64 / 1 → 296 / 5 | +185.49% | −64.97% |
| 1 | 195.05 → 448.40 | +253.35 | 88 / 2 → 320 / 6 | +129.89% | −56.50% |
| 16 | 558.90 → 853.75 | +294.85 | 88 / 2 → 320 / 6 | +52.76% | −34.54% |
| 128 | 2,850.50 → 3,356.50 | +506.00 | 88 / 2 → 320 / 6 | +17.75% | −15.08% |

All four trigger review, adjusted p < 0.001. **Construction alone** measured 152 ns, 200 B and three allocations. Empty sealed execution with result disposal measured 195.4 ns, 232 B and four allocations. At 1, 16 and 128 calls the construction component alone would amortize to 152, 9.5 and 1.19 ns per call. The measured complete deltas above include everything. A fixed cost buys independent expiry and admission even when the first acquisition is in conversion.

Forwarding a prebuilt context to the VM without the wrapper added 35.20, 35.85, 34.20 and 31.00 ns respectively (+25.42%, +18.43%, +6.12%, +1.09%). VM startup consults Done. In the [follow-up](lab/attribution_test.go), equal setup and disposal on both sides left +36.15 ns at one call and +9 ns at 128 (the latter inconclusive). Total wrapper gaps still measured +238.20 and +570.50 ns. The direct getter loop originally showed +198.56, +238.16 and +480.10 ns at 1, 16 and 128. Moving the observation store out of the loop in a separate control yielded +187.38, +186.55 and +243 ns at 1, 128 and 1,024, always +232 B / 4. With setup excluded, forwarding through 1,024 getters changed 2,118 → 2,117 ns with zero allocations.

The code and counters support constant setup work and no added per-dispatch bookkeeping. They do **not** establish constant end-to-end latency overhead. The interaction with the complete VM workload remains unexplained. The fixed-cost exception requires explicit maintainer approval and is unqualified here.

## Managed work and reachability

[Screen medians](evidence/screen-summary.tsv), ns / B / allocations. Every density runs 128 decisions, substitutes a fresh grant at evenly spaced positions and closes every publication. Both arms use the same factory, capacity and result disposal. B adds one private boundary around the entire batch. Density zero is still a complete wrapped execution.

| Opens | A | B |
| ---: | ---: | ---: |
| 0 | 1,361 / 232 / 4 | 1,559 / 400 / 7 |
| 1 | 1,613.5 / 424 / 8 | 1,839 / 592 / 11 |
| 16 | 4,075 / 1,624 / 38 | 4,644 / 1,792 / 41 |
| 128 | 20,573.5 / 10,584 / 262 | 23,060.5 / 10,752 / 265 |

- First acquisition including execution and disposal measured 451.15 / 424 / 8. Repeated acquisition with explicit settlement on a warm account measured 181.50 / 80 / 2. An empty scope measured 183.75 / 168 / 3. Lookup, checked live admission probe and expired refusal measured 5.063, 29.125 and 8.059 ns with zero allocations. These use Background and a trivial release. Cancellation channels, deeper stacks and real I/O can cost more.
- The [historical decomposition](https://github.com/MontFerret/ferret/blob/7c55ff6e88a837d1c81d235ecfb587c65c23dd71/docs/maintainers/architecture/resource-ownership-2.7i.3b/cost-decomposition.md) separately priced forwarding (2.108 ns), wrapper construction (20.575), a durable identity (10.940), permit/revoke (31.315) and diagnostic deposit/take (53.295). Different harnesses. [A.1](https://github.com/MontFerret/ferret/blob/a85c9530e2868ebe4bdf988d6c270102ad9e3a83/docs/maintainers/architecture/own-x1-a1/performance.md) already exercised per-callback representations. No repeated historical campaigns.
- [Five process trials](evidence/heap.tsv) used weak witnesses, two forced GCs per observation and an 8 MiB payload. A retained full context kept 8,388,728 B above baseline. Expired run or child links retained 24 B, a spent grant and a held closed result each 48 B, with zero live parents. A live result deliberately capturing the payload kept 8,388,832 B. Dropping the references freed every payload. Holding 32,768 aliases cost 8,913,040 B including the payload and slice, versus 10,748,048 B for distinct child contexts. Empty slice control 524,328 B. [Churn](lab/authority_test.go) left exactly 1 or 8 linked duties after 100,000 transfers at those peaks, zero after drain. This bounds the tested ledger, excluding caller-held contexts and pending Go work.
- Footprint by physical Go lines is 678 for the protocol, 2,147 for lab tests and benchmarks, 99 for the external fixture and 426 for the three Go drivers. The sketch adds seven core helper functions, two construction helpers, one runner, two types, two result methods and seven error sentinels. Actual Ferret additions, signature changes and method-set changes are all zero. The external producer keeps one Resolve implementation. It adds a fresh factory and release action. Consumers of private work must migrate their cleanup boundaries. No repository-wide migration estimate is supported.

## Replay

Run from this directory in a checkout containing the [frozen objects](evidence/inputs.txt). The [Go preparer](testdata/replay/main.go) checks source IDs, exports selected package trees and rewrites only scratch module files. Go 1.26 minimum, local run 1.27.4. Use cached dependencies with `GOPROXY=off` or allow the pinned module downloads. Race checks require CGO.

```sh
set -eu
work=$(mktemp -d)
export GOWORK=off GOTOOLCHAIN=local GOMAXPROCS=3 GOCACHE="$work/cache"
go run testdata/replay/main.go -work "$work"
go run testdata/measure/main.go -verify -out evidence
for tool in testdata/*/main.go
do
    go vet "$tool"
done
for version in e4873042 e11ab234
do
    for module in lab external
    do
        (cd "$work/$version/$module" &&
          go vet ./... &&
          go test -count=1 -timeout=30s ./... &&
          CGO_ENABLED=1 go test -race -count=3 -timeout=90s ./...)
    done
done
lab="$work/e11ab234/lab"
go run testdata/measure/main.go -lab "$lab" -out "$work/results"
go run testdata/measure/main.go -lab "$lab" -out "$work/results" -explain
go run testdata/heap/main.go -lab "$lab" > "$work/results/heap.tsv"
```

The evidence checker recomputes all three tables from 1,696 raw timing cells, checking round membership, order and counts. Each standalone screen row carries the number of repetitions in the pairs column. The replay runs functional fixtures against both trees and times only e11ab234. The attribution campaign was repeated after clearing the construction slot at exit. Its final samples are shown. The earlier screen and confirmation cases never use that slot.

The test modules and driver files are isolated from root package discovery. The results above are local research evidence only. No full reconstruction, downstream provider qualification, hosted benchmarks or production suite claims.
