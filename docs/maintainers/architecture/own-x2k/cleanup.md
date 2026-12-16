# Where should a cleanup error go?

**Recommend split.** Preserve the error an API already promises to its caller. Deliver a cleanup failure that has no such destination to the originating reporter, synchronously. Keep the primary error alone on failed raw execution. This last choice agrees with P's public observation and explicitly differs from [Beta D5](../resource-ownership.md#execution-and-teardown). Maintainers can choose join instead without changing custody or private reporting.

## Executable comparison

Run from the repository root with Go 1.26 or newer.

```sh
go test -count=1 -timeout=60s -v ./docs/maintainers/architecture/own-x2k/testdata/cleanup
```

[Policy fixture](testdata/cleanup/policy_test.go) · [FQL and raw failure](testdata/cleanup/fql_test.go) · [Diagnostics](testdata/cleanup/diagnostics_test.go) · [Real P boundaries](testdata/cleanup/boundaries_test.go) · [Results](observations.txt)

The four test policies use the same release points within each scenario. The variable is who receives the fault and when. “Private” below means a supplemental release failure with no existing API return assignment. For example, the host computes a valid scalar and retires temporary backing. An explicit close, a failed read and a traversal that promises its close error already have assigned destinations.

| Test policy | Private failure at host exit | Terminal failed run | Successful raw disposal |
|---|---|---|---|
| promote | Join it into the callback outcome, even on success | Join drain after primary | Return disposal failures |
| delay | Save each occurrence across attempts | Join pending occurrences then drain after primary | Return pending then disposal failures |
| join | Report at source | Join drain after primary | Return disposal failures |
| **split** | **Report at source** | **Return primary and report drain** | **Return disposal failures** |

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

The join alternative makes cleanup inspectable through `errors.Is` even when no reporter is configured. It also changes which sentinels a caller can match, potentially triggering an application retry on a secondary failure. Split requires an observable sink. A caller that only examines the raw error cannot learn whether disposal failed.

## Error channels

Resolve the destination by operation and phase. Do not infer provenance by comparing error values. Two callbacks can return exactly the same sentinel, or one can return a whole joined error.

| Phase | Proposed delivery and repeat behavior |
|---|---|
| Explicit release, `ForEach`, cursor, rollback, codec or construction with assigned errors | Preserve the operation's promised error. Work first, then release failures in physical attempt order. A returned close-only fault remains a failure, even at EOF. Preserve argument attribution and structured errors. No parallel diagnostic for that return. |
| Private cleanup with no return assignment | Report upon settlement before another attempt. FQL sees the actual work outcome. A caught work error stays caught. If Ferret itself suppresses an assigned operation error at a recovery boundary, report a still-unassigned **known cleanup component** there once. Opaque errors already returned to a host remain that host's responsibility. |
| Terminal raw failure, cancellation or recovered panic | Return the execution diagnostic, preserving primary, cancellation and distinct cause. Report every unassigned drain failure. Never store them for VM close. Successful execution transfers live publications, including those from earlier recovered attempts. |
| Raw conversion and close | Return conversion failures to the converter's caller. Release accepted publications only at result close. First close returns its cleanup failures, reentrant close after invalidation and later closes return nil. A busy refusal leaves responsibility with the caller. |
| Native and Universal output | Before VM entry return admission and rollback errors directly. After entry preserve execution, hook and encoding errors through Collect or Consume, along with available content, delivery, cancellation and assigned cleanup. Preserve the [existing validation order](https://github.com/MontFerret/ferret/blob/6c656a22056df37da4103596ba31510b4801c0f6/pkg/engine/output.go) and callback borrow. Close cancels and waits for admitted work, then replays only its cleanup component. No new reporting on replay. |
| Debug, pool and services | Bind diagnostics to the retained execution across pauses. Completion owns conversion, teardown owns lifecycle faults. VM, engine, plan, session and retained debug close replay their own stored outcome. First pool close returns idle disposal errors, repeats return nil. Void eviction reports once. Keep close hooks before service shutdown and return permits despite earlier failures. |
| Propagating work panic | Settle independent releases, report otherwise unreturnable faults, then rethrow the original payload. Do not mask it with a release panic, reporter panic or later hook. Never publish an already assigned teardown fault twice. |

Isolate each release panic as a structured fault with original payload and stack, unwrapping error payloads. Always continue the drain. A failed release consumes the action. Local accounting cannot guarantee physical reclamation. Preserve occurrence order within each serialized drain. Independent concurrent operations have no global order.

Bind the reporter when entering the responsible operation, including standalone work and detached conversion. A replacement context, resume, nested execution or reused VM cannot redirect it. Use the configured sink outside locks. If absent or panicking, make one guarded standard-logger fallback attempt for the original fault. Keep payload handling safe and avoid exposing arbitrary host data in logs. Require concurrent-safe, prompt reporters that do not wait on their own owner. A sink that records and then panics may cause duplicate external records. Ferret can guarantee an attempt. Durable delivery depends on the sink.

Prompt delivery requires no history across operations. A current drain can still retain its returned errors, payloads and stacks. A replayable close must keep its promised outcome. An unbounded reporter can still block or retain work. Exact deferred delivery of arbitrarily many distinct failures cannot be guaranteed with bounded storage unless another party stores them or the workload is capped.

## Limits of the tests

The [diagnostic controls](testdata/cleanup/diagnostics_test.go) check matching cancellation identities, two occurrences of one error, real VM panic recovery and propagation, structured cleanup panic, continued release, separate A/B sinks, nil and panicking reporter fallback, and ordered pending counts. Cancellation is supplied to the policy as a preassembled error. A recording fallback can itself panic. That case checks attempted delivery and survival of the primary panic. Guard unwinds, reporter wiring through pooled sessions, concurrency across a pause, provider behavior and log retention require integrated tests. The [P controls](testdata/cleanup/boundaries_test.go) independently check actual conversion, refusal and replay. They cannot qualify the proposed public surface.
