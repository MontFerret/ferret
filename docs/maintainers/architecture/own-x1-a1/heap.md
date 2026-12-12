# What keeps an idle VM's data alive?

**The March 8 MiB result retention did not recur on either contemporary head or any candidate.** Two other paths can still retain the same amount. A cached function holds its closure until rebinding, and retaining a callback context also keeps its parent. B and C add a third path. Even an expired scope alone kept an 8 MiB parent alive after the VM and result closed. Removing one reference released it without restoring authority.

## Matched result and storage probes

The [FQL probe](testdata/heap/common_test.go) calls `BLOBX` 128 times and checks each 64 KiB binary in the returned list. Its zero-byte warmup uses the same compiled query. Each cell is the median change in live heap bytes from that warmup over five fresh processes, with two forced collections at each observation. All 128 buffers were reachable with the result open. A modern closed result is deliberately kept alive before dropping it and parking its VM in a one-entry pool. March returned a bare value and had no result close. Its VM stays rooted directly.

| Build and raw trials | Open | Closed, still held | VM idle | After empty run | Summaries and profile reports |
| --- | ---: | ---: | ---: | ---: | --- |
| [March](evidence/heap/march.tsv) | 8,390,744 | — | 8,390,728 | 2,120 | [Range](evidence/heap/march.summary.tsv) · [pprof](evidence/heap/march.profile.txt) |
| [Common base](evidence/heap/base.tsv) | 8,396,200 | 2,168 | 2,104 | 2,088 | [Range](evidence/heap/base.summary.tsv) · [pprof](evidence/heap/base.profile.txt) |
| [Main](evidence/heap/main.tsv) | 8,396,168 | 2,136 | 2,072 | 2,104 | [Range](evidence/heap/main.summary.tsv) · [pprof](evidence/heap/main.profile.txt) |
| [Teardown](evidence/heap/feature.tsv) | 8,396,216 | 2,184 | 2,104 | 2,104 | [Range](evidence/heap/feature.summary.tsv) · [pprof](evidence/heap/feature.profile.txt) |
| [A](evidence/heap/A.tsv) | 8,396,216 | 2,200 | 2,088 | 2,088 | [Range](evidence/heap/A.summary.tsv) · [pprof](evidence/heap/A.profile.txt) |
| [B](evidence/heap/B.tsv) | 8,396,216 | 2,200 | 2,088 | 2,104 | [Range](evidence/heap/B.summary.tsv) · [pprof](evidence/heap/B.profile.txt) |
| [C](evidence/heap/C.tsv) | 8,396,200 | 2,168 | 2,056 | 2,040 | [Range](evidence/heap/C.summary.tsv) · [pprof](evidence/heap/C.profile.txt) |

The common source uses an explicit `RETURN (FOR …)`. The [March adapter](testdata/heap/march_test.go) also runs the original top-level `FOR` shape. All five March trials retained all 128 buffers through idle in both queries. In the original shape, [clearing only the register file](testdata/heap/clear.go.txt) before another execution dropped the count to zero. The common query reached zero on reuse. March resets dirty registers on the next run. Contemporary `execState.resetRunStorage` resets registers and scratch and detaches the environment at the end of execution.

Additional [modern cases](testdata/heap/modern_test.go) gave consistent weak-reference counts on all six newer builds.

- **Frames and scratch.** A UDF consumes the full list and returns 7. A five-argument variadic callback uses the argument staging path with the list in its first slot. Each validates all rows. Neither retained any payload by the time the scalar result opened. The UDF runs at None to exercise a frame. Pooled windows scrub their capacity and popped stack entries are zeroed.
- **Parameters and bindings.** A borrowed 8 MiB parameter fell away before result close. A separately captured 8 MiB function payload remained through close and idle, then disappeared on a run with a replacement registry. The warmup cache holds `FunctionsRef` and the bound functions. Avoid capturing request data in reusable registrations.
- **Host contexts.** An ordinary callback saved its context, whose parent carried 8 MiB. The token survived idle in all trials and disappeared when the host dropped that context before another run. Preserving parent lookups for a retained context has a reachability cost.

## Acquisitions and expired authority

The [candidate cases](testdata/heap/candidate_test.go) return 7 after 128 openings. With local settlement every payload was gone by raw delivery. With publication all 128 survived through delivery, all settled at result close, and none remained reachable with the closed result still held. A keeps 128 subordinate buffers in one provider and releases them together. B and C publish 128 independent obligations whose release closures capture the buffers. A's 4,248 B median open-result increase with empty payloads and the 18,688 B on each of B and C price different guarantees. The corresponding private cases measured 120 B and 192 B. These totals include result and fixture storage.

In a different test the host retained **only** the issued scope, without opening a resource or keeping the callback context separately. The first stale open failed before factory entry. Even after result and pool disposal, an 8 MiB parent value remained in all ten B/C trials. The expired `xScope` kept its permit, whose grant still referenced the cancellation parent. The [VM control](testdata/heap/scope.go.txt) and [permit control](testdata/heap/cancel.go.txt) removed only that parent on the revoked grant after all work finished. All ten tokens then disappeared with the scope still held. A second stale open still failed before entry. A supplies no such scope.

This is an avoidable prototype cost. A live authority may need the cancellation parent to explain refusals. An expired authority can shed that reference once no reader needs it. The experiment is single-threaded. A concurrent change would have to protect in-flight readers, including `Permit.Private`, which currently consults the cancellation object after unlocking. The control supplies no concurrency qualification for a fix.

## Pending diagnostics

The [diagnostic probe](testdata/heap/diagnostic_test.go) injects distinct cleanup occurrences directly through `cleanup.Unwinding` in successful callbacks, isolating diagnostic retention from actual panic construction. It checks every occurrence in sequence on raw close and checks that a second close returns nil. Main and the earlier revisions lack this route.

| Pending errors without payload | Teardown | Each of A, B and C |
| --- | ---: | ---: |
| 128 | 11,632 B | 11,664 B |
| 8,192 | 721,008 B | 721,040 B |
| After delivering 8,192 and dropping the error | 64 B | 64 B |

Attaching an aggregate 8 MiB to the errors kept all payloads reachable through delivery and while the caller retained the returned error. All disappeared when that error was dropped, even with the closed result held. The higher count left about 131 KiB in the idle measurement. Dropping the array of weak witnesses took the median below baseline, which included the preallocated array. Treat that residual as measurement overhead.

**Exact delayed delivery has no constant live-space bound for arbitrary distinct errors.** The successful-callback path stores outstanding failures, even when private work settles promptly. The measured guarantee is prompt release after delivery in these cases. A hard bound would require a decision on earlier delivery, explicit overflow or limits on the generating work. No occurrence was suppressed for these measurements.

## Replay and limits

Run from the bundle directory in a Git checkout with the pinned objects available. The [driver](testdata/heap/run.go) builds test-only overlays into a fresh output location. The campaign used Go 1.27.4 on Darwin/arm64 and a warm private build cache. The five trials and a separate profile process for each build passed locally. The initial driver invocation took 45.708 s excluding archive preparation. The tables above report this first campaign. A [second full replay](evidence/heap-final/) with the corrected overlays and the local build cache also passed. Across 1,915 observations per campaign, the minimum and maximum live witness counts agreed for every case and phase. This includes 128 idle payloads on March versus zero on the six newer builds and a retained parent on B and C until the quiescent control cleared it. The second idle median was 8,390,728 B for March and 2,072–2,120 B for the modern builds. Small byte variation did not change the conclusions.

```sh
repo=$(git rev-parse --show-toplevel)
out=$(mktemp -d)
export GOCACHE="$out/cache" GOWORK=off GOTOOLCHAIN=local GOFLAGS=-mod=readonly
export GOMAXPROCS=2 GOGC=100 CGO_ENABLED=1
for mode in march base main feature A B C
do
  go run testdata/build/main.go "$repo" "$out/$mode" "$mode" || exit 1
done
go run testdata/heap/run.go "$out/heap" B="$out/B" C="$out/C" A="$out/A" \
  march="$out/march" base="$out/base" main="$out/main" feature="$out/feature"
go tool pprof -top -sample_index=inuse_space "$out/heap/B/heap.test" "$out/heap/B/expired-idle.pprof"
```

Raw TSV memory columns are signed changes from each case's base. The other columns count observed buffers, surviving weak references, selected producer calls and settlements. The profile pass uses a 4,096-byte sampling rate. Text reports retain the top five sites by live bytes and object count for selected snapshots. Full binary profiles are recreated in the output directory. Profiles locate allocations. The controlled root changes and weak references identify what kept the large objects reachable.

Small heap movements include test machinery, compiler caches, allocator spans and GC variation. For example, main's first idle result still showed 8,421,376 B more `HeapSys` while all payload witnesses were clear and `HeapAlloc` was only 2,072 B higher. These are Go heap observations on one host, with no claim about RSS, remote resources, all failure paths or arbitrary long-lived providers.

During development an initial March probe attempted to change payload size by replacing the callback registration. Its first expected 64 KiB row contained zero bytes because the reused VM still called the earlier binding. The corrected probe uses a shared size field and validates every row. The historical module also needed a Go 1.24 build constraint for the weak-pointer fixture. An initial overlay targeting a nonexistent package directory failed vet. The final overlay uses the existing `pkg` directory with normal build checks enabled.
