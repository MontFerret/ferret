# What the measurements establish

All new Ferret measurements ran at `8a2f8ac06c404919aff0ca89d48bde1334ccfcca`. Apple M2 Max, Darwin 25.6.0 arm64, Go 1.27.4, CGO enabled, one logical processor per benchmark, five samples at 200 ms each. Medians below are computed per metric. Local machine load and benchmark harnesses limit absolute timing comparisons. [Commands and environment](reproduction.md) · [Sequence samples](evidence/baseline-sequence.txt) · [FQL samples](evidence/baseline-fql.txt) · [Probe samples](evidence/baseline-probes.txt)

| Historical workload | ns/op | B/op | allocs/op | Peak handles per run |
| --- | ---: | ---: | ---: | ---: |
| `R1Context/1` | 147.5 | 24 | 1 | — |
| `R1Context/64` | 1,530 | 24 | 1 | — |
| `R1Context/512` | 10,445 | 24 | 1 | — |
| `R1Context/Nested` | 341.9 | 56 | 3 | — |
| `R1Detached/0` | 2.314 | 0 | 0 | — |
| `R1Detached/1` | 241.5 | 376 | 4 | — |
| `R1Detached/16` | 2,771 | 3,016 | 28 | — |
| `R1Detached/256` | 41,520 | 52,808 | 280 | — |
| `R1Conditional/calls8/every0` | 372.1 | 88 | 2 | 0 |
| `R1Conditional/calls8/every8` | 878 | 456 | 6 | 1 |
| `R1Conditional/calls8/every1` | 2,000 | 792 | 16 | 8 |
| `R1Conditional/calls128/every0` | 3,026 | 88 | 2 | 0 |
| `R1Conditional/calls128/every8` | 8,726 | 2,976 | 30 | 16 |
| `R1Conditional/calls128/every1` | 40,387 | 25,483 | 151 | 128 |
| `CancellationSafepoint/Backedge/Background` | 42,895 | 6,152 | 769 | — |
| `CancellationSafepoint/HostCallSequence/Background` | 1,179 | 24 | 1 | — |
| `CollectProjection_Custom_Full` | 57,167 | 34,520 | 654 | — |
| `DirectMutation_BindingNumeric_Full` | 97 | 0 | 0 | — |
| `FunctionCall0_Full` | 144.5 | 24 | 1 | — |

**Interpret the operation.** FunctionCall0 executes a compiled `RETURN TEST()`. The cancellation benchmark executes 64 zero-argument PING calls or a 1,024-step bytecode backedge. R1Context performs 1, 64 or 512 host calls reading a parent value each time; Nested executes two host calls in a UDF, one using the other's result. Those VM throughput probes reuse the repository's benchmark-only result. R1Conditional uses public VM.Run and a new detached result on each iteration. It runs one uniformly registered callback, returning a scalar on ordinary calls and opening a distinct counted closer on every specified Nth call (zero means never). Every readout checks total calls, opens, peak and zero outstanding after close. Distinct harnesses account for different fixed allocations. A scalar loop allocating runtime integers is a resource-free workload even when its Go allocation count is positive.

**Scaling.** Increasing context reads from one to 512 kept the same 24 B and one allocation per *sequence*. At 128 production-path calls, moving from zero to 16 to 128 actual opens changed peak simultaneously open handles from 0 to 16 to 128. The 128-open run cost 25,483 B and 151 allocations. The corresponding zero-open run cost 88 B and two allocations. These costs include the host's synthetic handles and the VM's own structures, so the difference does not isolate ownership code. R1Detached isolates constructing, registering mock closers and closing a local raw result; its zero-entry result can be stack-allocated by Go. The ordinary public detached benchmark provides the escaping-caller comparison.

**The reported regression.** The later paired study compared `7ddea064` to `5e8c4264` under the same named 64-call background workload. It reported 1,212 → 2,852 ns/op (+1,640 ns or 135.3%), 24 → 1,128 B/op (+1,104 B), and 1 → 4 allocs/op. Amortized, that is about 25.6 ns and 17.25 bytes extra per call for that sequence, including run-level work. Three extra allocation events were observed per sequence. The study ties much of the cost to preserving distinguishable retained invocation views. The measured pre-initiative point here is 1,179 ns, 24 B and one allocation per sequence. Separate campaigns cannot establish a causal delta between 1,179 and 1,212 ns. [Original paired study](https://github.com/MontFerret/ferret/blob/8a328d479cdc6884420767fca009d9ba7d6b99c0/docs/maintainers/architecture/resource-ownership-qualification.md#common-path-benchmarks)

## Retention and genuinely live resources

The FQL replay measured 16, 64 and 256 distinct handles still open behind a scalar result at the corresponding loop sizes. Every handle closed on result disposal. A managed admission limit of 32, charging each of these distinct opens, would reject the latter two loops unless some handles can settle earlier. That changes which queries succeed.

A separate historical Result experiment registers synthetic closers in one raw result, forces GC, closes it while keeping the result object reachable, then drops it and forces GC again. Values are median whole-process HeapAlloc differences in bytes from each sample's starting state over three runs. The mock closer only decrements a count. No external service memory is represented. [Raw heap samples](evidence/heap.txt)

| Entries | Open | Closed result still reachable | After dropping result |
| ---: | ---: | ---: | ---: |
| 0 | −816 | −848 | −848 |
| 1,024 | 122,320 | 105,904 | −720 |
| 16,384 | 1,868,416 | 1,606,240 | −720 |

The signed sub-kilobyte readings in the empty and dropped controls reflect process noise. The closed-but-held object at 16,384 entries retains about 1.53 MiB despite zero live handles. The historical CloserSet clears its map and slice for reuse, retaining capacity. Detached public results need no VM for disposal; holding their emptied backing storage is a separate retention decision. Qualify three plateaus in a future candidate: live external handles, metadata held by an open result, and metadata left when a closed result or context remains reachable. [Historical closer storage](https://github.com/MontFerret/ferret/blob/8a2f8ac06c404919aff0ca89d48bde1334ccfcca/pkg/vm/internal/mem/closer_set.go)

## Isolated feasibility probes

One Go experiment compares two indirectly dispatched callbacks reading the same context value. The second returns an optional acquisition pointer and its caller buffers actual offers. Both run without resource acquisition in this comparison. The single-pointer grant is a deliberately narrow test of a return channel. It omits multiple grants, pre-open limits, opaque container traversal and revocable admission. [Experiment](testdata/model_test.go) · [All samples](evidence/model-dispatch.txt)

| Calls / operation | Scalar ns/op | Optional grant ns/op | B/op and allocs/op, both |
| ---: | ---: | ---: | ---: |
| 1 | 4.302 | 7.864 | 0 / 0 |
| 64 | 228.5 | 496.0 | 0 / 0 |
| 512 | 1,794 | 3,975 | 0 / 0 |

This establishes feasibility of zero incremental allocation for a context-aware callback that *can* return an optional receipt, under this isolated ABI. At 64 calls the optional path took 496 ns against 228.5 ns, about 2.17× as long in this small loop. The comparison includes the conditional producer, wider return, caller branch and empty drain; it cannot attribute the difference to any single mechanism. TestConditionalReply exercises a real grant and two scalar outcomes from the very same callback. Relative time at one call includes fixed per-operation work. These samples supply neither an integrated speedup nor a hard bound on runtime cost.

Ten race-enabled repetitions exercised controlled cancellation before commit with a failing rollback, a single claimed release under reentry and concurrent disposal, two independent drains with an observable cleanup error, and the stale-reference ambiguity of reusing mutable authority. Repeated callers of the modeled release return immediately. APIs that replay a final error to concurrent callers need a different completion protocol. The private-cleanup probe puts an observed rollback error on a detached result. FQL recovery itself is outside this model. These probes contain no generalized Ferret implementation. [Race run](evidence/model-race.txt)

**Feasibility limits.** Returning an explicit grant can avoid per-invocation ownership allocation. Returning a grant *after* opening cannot enforce a hard pre-open quota by itself. A global synchronization-free scalar path is plausible when holders of retained contexts cannot spend authority later. If the product promises distinct live and revoked invocation capabilities, the implementation must encode the distinction even for indistinguishable callback bodies; this study gives no general heap-allocation lower bound. None of A, B or C has production CPU, memory or race qualification.
