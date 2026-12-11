# Dispatch, acquisition and retention costs

## Measured in Ferret

Darwin/arm64, Apple M2 Max, Go 1.27.4, one Go CPU. Each sample ran for 100 ms. Five rounds rotated the five variants through each position. The compiled FQL performs 8 or 128 fixed-one calls, or passes five arguments to a variadic function. A real parameter supplies the borrowing case. Every query returns its last value, checks it, disposes it and verifies physical counts. Registration and compilation are outside the warm timing. Initial binding is amortized; a separate cold run includes registry construction, new VM, one call, result disposal and VM close. Minima, maxima and per-call equivalents accompany all 70 medians. These short single-host samples support large allocation and timing differences. Small timing differences overlap. [All 350 samples](evidence/dispatch.txt) · [Medians and ranges](evidence/medians.tsv) · [Commands](reproduce.md)

| 128 calls, median ns/query | Historical | Integration | Exact | Service | Command |
| --- | ---: | ---: | ---: | ---: | ---: |
| Fixed scalar | 3,492 | 3,801 | 20,198 | 5,215 | 3,870 |
| Context value | 4,122 | 4,780 | 20,177 | 5,504 | 4,340 |
| Borrowed input | 5,596 | 5,673 | 22,116 | 6,890 | 5,904 |
| Five-argument variadic | 5,612 | 6,318 | 27,287 | 7,707 | 6,621 |
| Conditional, 0 opens | 3,426 | 3,960 | 19,601 | 5,029 | 3,922 |
| Conditional, 16 opens | 11,536 | 11,806 | 26,094 | 12,322 | 12,699 |
| Conditional, 128 opens | 50,494 | 50,928 | 65,029 | 55,512 | 55,485 |

| 128 calls, B/query and allocs/query | Historical | Integration | Exact | Service | Command |
| --- | ---: | ---: | ---: | ---: | ---: |
| Scalar | 88 / 2 | 104 / 3 | 9,442 / 261 | 336 / 9 | 104 / 2 |
| Borrow | 88 / 2 | 104 / 3 | 9,440 / 261 | 336 / 9 | 104 / 2 |
| 16 opens | 3,634 / 48 | 3,650 / 49 | 13,522 / 391 | 4,417 / 139 | 4,353 / 136 |
| 128 opens | 27,941 / 281 | 27,966 / 282 | 41,302 / 1,287 | 32,198 / 1,035 | 32,134 / 1,032 |

**Attribution.** Eight fixed scalar calls cost 474 / 532 / 1,603 / 844 / 573 ns in table order, with 2 / 3 / 21 / 9 / 2 allocations. Adding 120 calls added 240 allocation events for this implementation of exact expiry. At 128 calls, S took 37% more elapsed time than integration with six more allocations per query. C differed by +1.8% on scalar and +4.1% on borrow. The observed timing ranges overlap on scalar and borrow. The command result now carries the positive limit and optional ledger inline, costing 16 B per scalar query over historical dispatch. Reusing an ordinary context and issuing an exact credential are different workloads. This data does not establish a lower bound for all implementations of D1. R3 also records more tightly packed exact-view experiments and their retention costs. [Earlier controlled alternatives](../own-r3/costs.md)

**What was timed.** Historical and integration use stock VM result discovery for actual fresh closers. The exact overlay invokes the staged permit and SDK acquisition; S and C reserve through the same staged owner, then return a non-closing view to the legacy VM. This prevents double custody. Before a normal or debug terminal return, the overlay seals the execution, moves its optional ledger and copies the original capacity into the raw result. A scalar-only C result allocates its account on the first detached operation. Raw Close drains it. All three experimental dispatch variants pay for the wider real result and return-time handoff. All cohorts check the same number of factory entries and physical releases. Stock discovery lacks the candidates' finite pre-open guarantee, and the representations differ. The timed borrowing input is a reusable view of a lender-owned object. The separate closable identity control exposed a real limitation: all three tested stock/S/C VM paths still closed a raw closer lent through a parameter. Replacing the callback ABI cannot cure legacy result discovery on its own. [Loan control and failure probes](evidence/probes.txt)

**Dispatch coverage.** The dispatch and result overlays use the real program, warmup, binding ID, registers, cancellation checks, scratch argument staging, protected result handling and legacy teardown. The exact variant calls the original cached arity switch. S and C index a one-signature side table aligned with the real ID; they implement fixed-one and variadic dispatch. A placeholder satisfies stock warmup. There is one extra experiment branch and a mode check. No candidate replaced the public registry or optimized every arity. Timings include the prototype branch, service binding and disposal. A production registry with hundreds of entries may behave differently. [Overlay generator](testdata/overlay.go) · [Bindings](testdata/binding.txt)

## Where fixed costs moved

| Control | Median ns/op | B/op | allocs/op |
| --- | ---: | ---: | ---: |
| Exact setup, empty result and disposal | 112.8 | 200 | 4 |
| Service setup, one bound signature, empty result and disposal | 180.6 | 312 | 8 |
| Command setup, empty result and disposal | 36.56 | 80 | 1 |
| Cached descriptor, one acquisition through disposal | 437.8 | 528 | 14 |
| Argument-capturing descriptor, one acquisition through disposal | 475 | 576 | 16 |

Reusing a descriptor is valid for a static factory; a captured runtime argument cost 48 B and two allocation events in the paired control. Cold full binding cost 64 / 65 / 107 / 73 / 69 allocations and 4,372 / 4,348 / 6,739 / 4,928 / 4,747 ns in table order (historical, integration, exact, S, C). Exact cold setup builds a replacement registry in addition to the placeholder; its count includes that harness cost. One private service bound to a single signature is the S measurement; an eager binder for F active signatures can cost O(F) per execution. Immutable definitions and lazy per-execution service binding could reduce that cost, but must be measured under real module and VM-pool usage. [Component samples](evidence/components.txt) · [Cold samples](evidence/cold.txt)

**Locks, atomics and escapes.** Source inspection of the timed ownership paths found one account mutex lock/unlock in Permit.Revoke on every exact call, including borrows. New grant and context boxing can escape through the callback. In S, dispatch reads the receiver and in C it checks the returned request pointer. Neither ordinary path calls the owner or performs an ownership atomic operation. S still locks across handoff/drain on an empty execution, so it misses the stronger whole-resource-free-execution synchronization target. C leaves its owner zero until a request. All managed opens use account locking for reserve, start, commit and eventual settlement; independent release and public protected borrows still need coordination. These are source-path counts, not hardware counter measurements. The compiler reports escaping service closures, tables, grants and descriptors. A zero-sized origin key can be reported as escaping without dynamic heap allocation. [Compiler diagnostics](evidence/escape.txt) · [Permit implementation](../../../../pkg/internal/ownership/permit.go)

## Heap and resource-count scaling

128 executions × 128 invocations, retaining one callback reference, service receiver or plain Go context per execution. The holder is preallocated before sampling. GC remained enabled. HeapAlloc was sampled every eight detachments and forced GC ran at all-results-live and all-results-closed boundaries. The sampled peak is a lower bound on transient heap. Setup and frame memory differ from the timed VM workload. For exact retention this probe adopts an already-open grant; it measures reachability rather than factory throughput.

| Total actually open before disposal | Exact, live after GC | Service, live after GC | Command, live after GC |
| --- | ---: | ---: | ---: |
| 0 | 17,712 B | 25,104 B | −496 B |
| 2,048 | 321,136 B | 328,208 B | 311,824 B |
| 16,384 | 2,385,456 B | 2,392,592 B | 2,376,208 B |

At 16,384 opens, sampled peaks were 3.19 / 3.52 / 3.51 MB. After drain and GC the corresponding deltas were 11,824 / 18,960 / −496 B with holders still live. The small negative delta is GC noise. A retained receiver can pin its provider, owner credential or original parent; ordinary Go context retention can pin application data in any model. The probe uses a shared background parent and lightweight fixture. It measures resource-count scaling at fixed retained indices and offers no bound on arbitrary user captures. An implementation should sever heavy edges on seal and remeasure with real providers. [Heap samples](evidence/probes.txt)

**Cost model for the other designs.** With N calls, K actual acquisitions, F bindings and L live interests, S charges fixed binding plus O(K) admission and O(L) live entries. C pays a return-tag check per call and descriptor/continuation work for requests. P widens returns and adds validation/rollback proportional to offers plus early flushes. H shifts bookkeeping to live provider leases and their membership in owners; per-value reference counting is unnecessary. Run-wide O can pass a stable pointer at fixed per-run cost, but precise operation expiry costs scale with initiated operations. None of these models eliminates provider work or the possibility of keeping discarded grants behind a scalar result. Only S and C were integrated here.
