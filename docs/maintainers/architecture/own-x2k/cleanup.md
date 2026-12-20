# Where should a cleanup error go?

**K4 · Prefer a primary-first join on terminal failure.** After FQL recovery is exhausted, return the primary execution error followed by independent cleanup faults in physical attempt order. This follows [Beta D5](../resource-ownership.md#execution-and-teardown) and changes [P's raw failure assertion](https://github.com/MontFerret/ferret/blob/6c656a22056df37da4103596ba31510b4801c0f6/pkg/vm/tail_call_test.go#L298-L313). Preserve each operation's assigned error channel. Report otherwise unassigned faults promptly so cleanup alone cannot trigger a retry of successful work.

## Executable comparison

Run from the repository root with Go 1.26 or newer.

```sh
go test -count=1 -timeout=60s -v ./docs/maintainers/architecture/own-x2k/testdata/cleanup
```

[Policy fixture](testdata/cleanup/policy_test.go) · [FQL and raw failure](testdata/cleanup/fql_test.go) · [Historical diagnostics](testdata/cleanup/diagnostics_test.go) · [Real P boundaries](testdata/cleanup/boundaries_test.go) · [44 recorded observations](observations.txt) · [Preferred-policy checks](testdata/cleanup/preferred_test.go)

The four test policies use the same release points within each scenario. The variable is who receives the fault and when. “Private” below means a supplemental release failure with no existing API return assignment. For example, the host computes a valid scalar and retires temporary backing. An explicit close, a failed read and a traversal that promises its close error already have assigned destinations.

| Test policy | Private failure at host exit | Terminal failed run | Successful raw disposal |
|---|---|---|---|
| promote | Join it into the callback outcome, even on success | Join drain after primary | Return disposal failures |
| delay | Save each occurrence across attempts | Join pending occurrences then drain after primary | Return pending then disposal failures |
| **join** | **Report at source** | **Join drain after primary** | **Return disposal failures** |
| split | Report at source | Return primary and report drain | Return disposal failures |

These are controlled alternatives. Delay models exact deferred storage. The [unmerged 2.7i solution](https://github.com/MontFerret/ferret/blob/8a328d479cdc6884420767fca009d9ba7d6b99c0/docs/maintainers/architecture/resource-ownership-qualification.md#L1260-L1269) treats failed attempts separately. G's [caught guard fault](https://github.com/MontFerret/ferret/blob/28dbd3b5fea2dd219b370510dbc59f4e306ca564/docs/maintainers/architecture/own-x2j/routes.md#vm-exits-and-artifacts) can terminate a catch. Neither historical implementation is simulated in full. P is executed directly as a separate control.

### Recovery and retry

`STEP` opens one private action per call. Work returns 7 and release fails. In the retry case the first call also fails its work. The catch case has one failed call. P's compiler and VM execute the actual Full-level queries. The test host supplies the error route and combines pending errors with the return from real result close.

```fql
RETURN STEP() ON ERROR RETRY 1 OR RETURN 9
RETURN STEP() ON ERROR RETURN 9
```

Each cell gives **value / calls / reports / occurrences returned at close**. Physical attempts equal calls. A retry repeats the same release sentinel on distinct actions.

| Work | promote | delay | join | split |
|---|---|---|---|---|
| Success with retry allowed | 9 / 2 / 0 / 0 | 7 / 1 / 0 / 1 | 7 / 1 / 1 / 0 | 7 / 1 / 1 / 0 |
| Failed work then success | 9 / 2 / 0 / 0 | 7 / 2 / 0 / 2 | 7 / 2 / 2 / 0 | 7 / 2 / 2 / 0 |
| Failed work, catch to 9 | 9 / 1 / 0 / 0 | 9 / 1 / 0 / 1 | 9 / 1 / 1 / 0 | 9 / 1 / 1 / 0 |

Promotion repeats a successful side effect. Recovery can also consume the only indication that cleanup failed. A delayed diagnostic preserves the scalar, but a later result now bears earlier failures. With 1,024 sequential, distinct failures and at most one outstanding physical duty, the delayed route held 1,024 pending errors before close. Join and split each reported 1,024 with zero pending. These are occurrence counts. The observer retains expected errors to check order. The test measures neither heap usage nor latency.

### Failed execution

The same failed tail callee read live bytes under None, Basic and Full. Each path attempted release once. No result escaped. P uses its own legacy tracker. For the four alternatives, the test host opens via `sdk.AcquireHost` under P's isolated `sdktest.ManagedScope`. The VM sees a loan. The harness applies each rule to the real VM error and the isolated owner's drain after Run. This comparison tests routing at the caller boundary. Automatic admission, integration and the exact in-VM time of reporting remain unverified.

| Evidence | Primary reachable | Release reachable from the caller’s failure | Diagnostic |
|---|---|---|---|
| [P direct](https://github.com/MontFerret/ferret/blob/6c656a22056df37da4103596ba31510b4801c0f6/pkg/vm/state.go#L75-L99) | Yes | No | Drain result discarded |
| [G in X2j](https://github.com/MontFerret/ferret/blob/28dbd3b5fea2dd219b370510dbc59f4e306ca564/docs/maintainers/architecture/own-x2j/evidence/migration/recheck.log) | Yes | Yes at all three levels | No reporter assertion |
| promote, delay, join | Yes, first | Yes | None |
| split | Yes, same primary object | No | One release fault |

**Decision.** Join keeps cleanup inspectable through `errors.Is` and `errors.As` even when the caller ignores the reporter. It broadens matching and could trigger an application retry on a secondary sentinel. Keep the primary first, preserve cancellation and its cause, and avoid duplicating already assigned occurrences. Return the original primary when it stands alone. P's tail-call check explicitly excludes the cleanup sentinel. Under K the release count and last live read must stay unchanged while that assertion changes.

**Compatibility alternative.** Split returns the original primary alone and reports terminal drain faults separately. It retains P's return shape and adds a diagnostic that P discards. A caller ignoring the reporter loses all evidence of a failed drain. The successful retry examples cannot decide between join and split.

### Caught traversal

**Observed.** In G's [`TestCatchPreservesCleanup`](https://github.com/MontFerret/ferret/blob/bf7fc3f25af78b77f440b6dac0f16007ea09a05f/docs/maintainers/architecture/own-x2f/testdata/overlay/pkg/xqualification/corrected_test.go#L240-L262), `RETURN (FOR x IN @src RETURN x)?` fails a read and then fails private cleanup. [The focused replay](verification.md#frozen-trees-and-disposal) confirmed one open, one release, no result and both the injected read error and `io.ErrClosedPipe` reachable at None, Basic and Full.

**Proposed.** Preserve the catch and return its ordinary `None` fallback. Report the unassigned closed-pipe fault once at unwind, without replay at result or VM close. An uncaught read failure instead retains the primary and independent cleanup faults on the terminal return. This is a decision about a known cleanup component at a recovery boundary. General UDF fallback in [#1206](https://github.com/MontFerret/ferret/pull/1206) remains separate.

## Detached result disposal

The [external consumer](testdata/disposal/disposal_test.go) compiles and runs `RETURN 7`, closes the VM and checks the detached root. It registers A, B and C as independent pointer-backed entries using [P's void adoption](testdata/disposal/p/adapter_test.go) or [G's checked transfer](testdata/disposal/g/adapter_test.go) with a fresh grant per entry. A returns an error, B panics with a different error and C reads Root and reenters Close. Each release clears its own bytes before returning or panicking. C checks that the recursive call leaves the trace unchanged and Root invalid. The [comparison](testdata/disposal/trace_test.go) checks all observations together.

### Observed baselines

| [Recorded observation](disposal.txt) | P | G |
|---|---|---|
| Physical attempts | A, B, C | C, B, A |
| `errors.Is` for A / B | true / true | true / false |
| Public cleanup panic | `errors.As` found `*runtime.CleanupPanic`, exact B payload, nonempty stack | `go doc` found no public type. Payload and stack unavailable through that API. |
| Readable before / after / after repeat | 3 / 0 / 0 | 3 / 0 / 0 |
| Calls per action after first and repeat | 1, 1, 1 | 1, 1, 1 |
| Root in C and afterward | `None` | `None` |
| Recursive and repeat close | nil, unchanged trace | nil, unchanged trace |

P [walks the insertion list](https://github.com/MontFerret/ferret/blob/6c656a22056df37da4103596ba31510b4801c0f6/pkg/vm/internal/mem/closer_set.go#L41-L68) and [captures each panic](https://github.com/MontFerret/ferret/blob/6c656a22056df37da4103596ba31510b4801c0f6/pkg/internal/ownership/release.go#L5-L18). G [drains the tail and formats B with `%v`](https://github.com/MontFerret/ferret/blob/062bbe7f43944ce9718470e0f6fcac6caef68184/docs/maintainers/architecture/own-x2g/testdata/stage-b/pkg/internal/lifetime/boundary.go#L413-L453). B's text appears in G's error. The failed identity check is independent of the missing exported type.

### Negative control

`TestMissingSiblingControl` keeps the observed order string but sets the post-B action's count to zero and its bytes back to live in a copy of both post-close snapshots. The checker detected both violations for C on P and A on G, including under `-race`. A trace string alone would miss the omission.

### Proposed disposal and disagreements

Require reverse acceptance order C, B, A with all three attempts, both original errors reachable and a typed panic carrying the exact payload and a captured stack. Preserve invalidation before callout and nil recursive and repeat closes. These are result-close errors with an assigned destination. The failed-run policy never redirects them.

The isolated `TestProposed` failed on P only for `[release-order]` and on G only for `[B-identity typed-panic]`. These failures are evidence against the two snapshots. A future implementation must pass the proposal itself. This comparison starts after handoff and covers only registered result entries.

## Error channels

Resolve the destination by operation and phase. When assembling an outcome, return nil for no errors, the original object for one, and an ordered join for multiple non-nil occurrences. Preserve repeated occurrences and keep a supplied aggregate intact. Two callbacks can return exactly the same sentinel, or one can return a whole joined error. Determine provenance from the operation that produced the fault.

| Phase | Proposed delivery and repeat behavior |
|---|---|
| Explicit release, `ForEach`, cursor, rollback, codec or construction with assigned errors | Preserve the operation's promised error. Work first, then release failures in physical attempt order. A returned close-only fault remains a failure, even at EOF. Preserve argument attribution and structured errors. No parallel diagnostic for that return. |
| Private cleanup with no return assignment | Report upon settlement before another attempt. FQL sees the actual work outcome. A caught work error stays caught. If Ferret itself suppresses an assigned operation error at a recovery boundary, report a still-unassigned **known cleanup component** there once. Opaque errors already returned to a host remain that host's responsibility. |
| Terminal raw failure, cancellation or recovered panic | Return the primary diagnostic first, preserving cancellation and distinct cause. Join independent drain failures in attempt order. No parallel report and no replay at VM close. On success transfer surviving publications, including those from recovered attempts. |
| Raw conversion and close | Return conversion failures to the converter's caller. Release accepted publications only at result close. First close returns its cleanup failures, reentrant close after invalidation and later closes return nil. A busy refusal leaves responsibility with the caller. |
| Native and Universal output | Before VM entry return admission and rollback errors directly. After entry preserve execution, hook and encoding errors through Collect or Consume, along with available content, delivery, cancellation and assigned cleanup. Preserve the [existing validation order](https://github.com/MontFerret/ferret/blob/6c656a22056df37da4103596ba31510b4801c0f6/pkg/engine/output.go) and callback borrow. Close cancels and waits for admitted work, then replays only its cleanup component. No new reporting on replay. |
| Debug, pool and services | Bind diagnostics to the retained execution across pauses. Completion owns conversion, teardown owns lifecycle faults. VM, engine, plan, session and retained debug close replay their own stored outcome. First pool close returns idle disposal errors, repeats return nil. Void eviction reports once. Keep close hooks before service shutdown and return permits despite earlier failures. |
| Propagating work panic | Settle independent releases and make one guarded report per drain with otherwise unreturnable faults in attempt order. With no secondary fault, make no report. Then rethrow the original payload even if the reporter or fallback panics. Keep already assigned teardown errors on their existing channels. |

Isolate each release panic as a structured fault with original payload and stack, unwrapping error payloads. Always continue the drain. A failed release consumes the action. Local accounting cannot guarantee physical reclamation. Preserve occurrence order within each serialized drain. Independent concurrent operations have no global order.

Bind the reporter when entering the responsible operation, including standalone work and detached conversion. A replacement context, resume, nested execution or reused VM cannot redirect it. Use the configured sink outside locks. If the sink is absent or panics, make one guarded standard-logger fallback attempt for the same diagnostic. Keep payload handling safe and avoid exposing arbitrary host data in logs. Require concurrent-safe, prompt reporters that do not wait on their own owner. A sink that records and then panics may cause duplicate external records. Ferret can guarantee an attempt. Durable delivery depends on the sink.

Prompt delivery requires no history across operations. A current drain can still retain its returned errors, payloads and stacks. A replayable close must keep its promised outcome. An unbounded reporter can still block or retain work. Exact deferred delivery of arbitrarily many distinct failures cannot be guaranteed with bounded storage unless another party stores them or the workload is capped.

## Limits of the tests

The [historical diagnostic controls](testdata/cleanup/diagnostics_test.go) close acquisition handles directly. Their split cases cover VM panic recovery and propagation, structured cleanup panic, continued release and reporter fallback. Other controls cover cancellation identities with a preassembled error, separate A/B sinks and ordered pending counts.

The [preferred-policy checks](testdata/cleanup/preferred_test.go) exercise the test route directly. They check error identity and ordering, delivery attempts for an escaping panic and distinct reports across successful operations. Joined panic recovery in a real VM drain, guard unwinds, reporter wiring through pooled sessions, concurrency across a pause, provider behavior and log retention require integrated tests. The [P controls](testdata/cleanup/boundaries_test.go) independently check actual conversion, refusal and replay on the pinned baseline.
