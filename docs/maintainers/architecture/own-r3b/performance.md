# Focused comparative measurements

**Managed operations retained the R3a ordinary allocation count.** Eight fixed scalar calls cost 533.7 ns, 104 B and two allocations per query. At 128 calls the median was 3,744 ns, 104 B and two allocations. R3a’s returned command had two allocations at both sizes as well. The operation and command scalar timing ranges overlap. At 128 fresh opens the operation cost 73.6% more elapsed time than a single-factory command, with 895 additional allocations per query. [Five-sample medians and timing ranges](evidence/medians.tsv) · [OWN.R3a baseline](../own-r3a/performance.md)

Each cell gives median **ns/query · B/query · allocations/query**. Each compiled FQL query checks its result, disposes it and checks physical open/close counts. Registration and compilation occur before warm timing. One Go CPU, Darwin/arm64, Apple M2 Max, Go 1.27.4. Five rounds rotate the three candidates. Each dispatch sample runs for 100 ms and each component sample for 200 ms. Component and dispatch samples are serial. All 245 observations are available. [Raw Go output](evidence/bench.txt) · [Campaign](testdata/campaign.go)

| 128 host calls | Returned command | Bound service | Managed operation |
| --- | ---: | ---: | ---: |
| Fixed scalar | 3,810 · 104 · 2 | 5,013 · 336 · 9 | 3,744 · 104 · 2 |
| Five-argument variadic scalar | 6,274 · 106 · 2 | 7,523 · 363 · 10 | 6,366 · 107 · 2 |
| Borrowed identity | 5,902 · 104 · 2 | 6,418 · 336 · 9 | 6,211 · 104 · 2 |
| Conditional, zero opens | 3,763 · 104 · 2 | 4,772 · 336 · 9 | 3,847 · 104 · 2 |
| Conditional, 16 opens | 11,702 · 4,353 · 136 | 11,362 · 4,417 · 139 | 15,843 · 9,041 · 247 |
| Conditional, 128 opens | 49,385 · 32,133 · 1,032 | 49,670 · 32,197 · 1,035 | 85,745 · 69,978 · 1,927 |

The returned-operation path at 128 scalar calls cost 25% less elapsed time than the bound service in these samples. At 16 opens it cost 35% more than the command. Each open in that workload initiates a separate operation. When one operation instead performs two dependent acquisitions, its component cost was 946.1 ns, 1,096 B and 30 allocations. The two-command driver cost 970.0 ns, 1,128 B and 31 allocations. The service’s domain method cost 950.4 ns, 1,128 B and 31 allocations. All three ranges overlap. These pair measurements use the same lightweight physical provider, validate both opens and releases, and include execution setup, result handoff and close. They construct the service directly and exercise a purpose-built command-pair driver. The behavioral probes exercise database/sql lifecycle calls and real FQL dispatch. SQLite storage I/O is outside the experiment.

## Construction and expiry

| Component | ns/op | B/op | allocs/op |
| --- | ---: | ---: | ---: |
| Empty execution plus raw result disposal, command | 35.78 | 80 | 1 |
| Empty execution plus raw result disposal, bound service | 174.9 | 312 | 8 |
| Empty execution plus raw result disposal, operation | 34.21 | 80 | 1 |
| Immediate scalar outcome on an existing account | 3.979 | 0 | 0 |
| Empty scoped operation on the same account | 127.2 | 184 | 5 |
| First empty scoped operation through result disposal | 225.6 | 304 | 8 |
| One command acquisition, cached / captured request | 419.5 / 439.2 | 528 / 576 | 14 / 16 |
| One operation acquisition, cached / captured operation | 616.6 / 643.9 | 776 / 824 | 20 / 21 |

Returning an immediate value constructs an outcome and checks its operation field. The 3.979 ns measurement isolates the outcome branch on an existing execution. The integrated query includes the actual indirect native callback. The scoped component adds the original permit, private owner, I/O-bound permit, shared scope handle and active state, including expiry and draining. Capturing an argument instead of reusing the same prebuilt operation body cost 48 B and one additional allocation. The two command forms differed by 48 B and two allocations. These models use different bodies, so compare capture overhead within each pair. [Component implementations](testdata/cost.txt)

**Ownership synchronization.** The command and operation value branches perform zero ownership locks or atomic operations. Empty executions in these two modes skip account creation and hand off only the inherited capacity. The service binds and seals a real owner even on an empty execution. For a managed operation, creating the private scope checks its original permit under the account mutex. The runner stores and clears an atomic pointer at entry and exit. Each scope method loads it once. Reserve, start and commit synchronize on the original account. Commit also protects the canonical acquisition. Publish checks both cancellation sources and transfers the obligation under the same account lock. Settlement seals or claims entries under lock, releases outside it, and refunds after the release attempt. Revocation scans pending reservations on the shared account. These counts describe source paths. They exclude Go runtime synchronization, provider locks and any user-defined context behavior. [Scope runner](testdata/managed.txt) · [Publication primitive](testdata/publication.txt) · [Reservations](../../../../pkg/internal/ownership/reservation.go)

## Retaining a reference

Each of 256 executions opens one resource, detaches a live result and retains one command descriptor, service or expired operation scope. Each original parent holds a separate 4 KiB application value. The holder slices are preallocated. The measurements include forced GC at the baseline, all-results-live, and all-results-closed boundaries. Results below are median heap deltas across three runs. Peak is sampled every eight executions. [Sample logs](evidence/heap.txt)

| Retained reference | Sampled peak B | All results live B | After all close B |
| --- | ---: | ---: | ---: |
| Command descriptor | 1,224,896 | 99,856 | 7,696 |
| Bound service | 1,224,896 | 1,185,168 | 1,099,152 |
| Expired operation scope | 1,296,624 | 93,760 | 1,600 |

The expired handle clears its reference to the owner, I/O context and permits. The retained R3a service keeps its original parent reachable even after its owner rejects admission. The command captures its fixture, whose factory is owner-blind. These figures measure these concrete references. An extension that separately retains a context, a value or an arbitrary captured closure can keep its own payload alive. GC noise, five short timing samples, a single host, one optimizer mode, fixed-one and variadic dispatch, lightweight timed providers and short-lived accounts limit extrapolation. Production registry scale, contention and long-running accounts with outstanding reservations still need qualification.
