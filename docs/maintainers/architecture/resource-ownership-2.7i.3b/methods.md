# Reproduction and measurement protocol

Run from the research checkout. New standalone tooling is Go and uses only the
standard library. It invokes the existing Go test/profiling tools and benchstat.
The root module remains unchanged.

```sh
go run ./scripts/invocation-research -phase all
```

`-work` selects disposable archives, generated overlays, upstream source caches
and test executables. Its default is `os.TempDir()/ferret-27i3b`; the driver
canonicalizes symlinks before constructing overlay paths. `-out` selects the
evidence directory. Do not reuse one work/output directory for concurrent runs.
Remove or archive an earlier evidence directory before an entirely new campaign;
command logs append intentionally. Keep source revisions and Go/benchstat versions
fixed when comparing results. Upstream retrieval needs network access; the other
phases use local archives, declared Go dependencies and cached tools.

Published large logs use lossless `.gz` archives; `gzip -dc <archive>` reads the
original text. The compression manifest records original/archive hashes and
byte counts. Primary timing/heap/GC logs and generated tables remain plain text.
The analysis phase reads those plain primary datasets without unpacking logs.
Exact benchmark and verification tool builds are in
[tool versions](evidence/tool-versions.txt).

For incremental replay, the phases are:

```sh
go run ./scripts/invocation-research -phase prepare
go run ./scripts/invocation-research -phase smoke
go run ./scripts/invocation-research -phase historical
go run ./scripts/invocation-research -phase prototypes
go run ./scripts/invocation-research -phase defer-ablation
go run ./scripts/invocation-research -phase mixed
go run ./scripts/invocation-research -phase components
go run ./scripts/invocation-research -phase retention
go run ./scripts/invocation-research -phase gc
go run ./scripts/invocation-research -phase profiles
go run ./scripts/invocation-research -phase cold-profiles
go run ./scripts/invocation-research -phase verify
go run ./scripts/invocation-research -phase corpus
go run ./scripts/invocation-research -phase trace
go run ./scripts/invocation-research -phase sources
go run ./scripts/invocation-research -phase manifest
go run ./scripts/invocation-research -phase analysis
```

Preparation must precede experiments; corpus must precede trace. Corpus replay
requires sibling contrib/examples checkouts containing the pinned revisions;
their location is derived from Ferret's Git common directory. All phases in
`all` are sequential. The measured campaign ran verification/source preparation
outside timing windows and used a prebuilt replay executable for the remaining
phases. Do not run builds, profiling, race tests, other benchmark campaigns or
heavy analysis concurrently with primary timing. Ordinary desktop processes
remained active; this was not a dedicated performance machine.

## Historical fixtures

| Name | Revision |
| --- | --- |
| original | `7ddea06439c4110e5ae54be0cfb09849d267fc7b` |
| reviewed | `df49fce16dcdfd45afd7f8bfcbf4e55b0fc83a50` |
| task1 | `642641305debc094b97e37fae2fa196cbd347262` |
| batched | `8a328d479cdc6884420767fca009d9ba7d6b99c0` |

The driver copies the pinned baseline's call-context host-loop, pool and session
benchmark fixtures into each archive. Existing cancellation-sequence, iterator,
detached-result and materialization fixtures supply the other common controls.
Production source remains at its revision. The VM prototype controls all add
the same research workload file; the prototype comparison therefore has matching
fixture presence. Historical and prototype campaigns are distinct experiments.

Earlier [2.7i.2 evidence](../resource-ownership-2.7i.2-evidence/README.md) supplies
the Linux/amd64 source/profile/retention context and the single-word spill-size
control. Its older ARM64 evidence and Linux timing are not pooled with this
native Darwin/ARM64 campaign. Earlier revisions with missing late-scope or
cleanup contracts are historical attribution controls, never correctness-equivalent
architecture candidates.

## Timing and attribution

VM/historical binaries are prebuilt with Go 1.27.4 and CGO disabled. Each sample
uses `GOMAXPROCS=1`, `-test.cpu=1`, `-test.benchmem`, `-test.count=1`, and
`-test.benchtime=1s`. Warmups use 50ms and are excluded. Four cyclic orders and
their reverse-direction counterparts give eight samples per VM/revision, with
every treatment occupying every position twice. A separate eight-sample sequence
campaign uses three-second samples. macOS CPU affinity is not claimed.
The defer ablation and mixed escaping-resource comparison use three treatments
and six cyclic/reversed samples, with every treatment occupying each position
twice. The merged-frame variant is built and race-tested before its timing,
then receives the complete retention matrix and separate profiles.

The component campaign selects each benchmark leaf in a separate process. Four
rotations and each exact reversal give eight samples and balance the before/after
order of every component pair; unlike the four-treatment VM campaign, they do
not occupy every possible position. Components use a common benchmark switch
and explicit observable sinks. Their absolute times include that harness and
cannot be mechanically summed into a whole-call prediction. No-inline passing/
defer controls retain normal optimization; they do not disable optimization
globally. The identity control allocates an escaping atomic-pointer-sized object.

CPU and allocation profiles run later, in separate processes. Allocation profiles
use `-test.memprofilerate=1`; their timings are not primary measurements. The
committed profiles retain raw samples; `alloc_space`, `alloc_objects`,
`inuse_space` and CPU summaries retain symbol attribution. Escape diagnostics
corroborate allocation claims, rather than replacing runtime allocation evidence.
The archived executables are regenerable and stay outside Git.
Cold-path profiles additionally select private/failing/worker workloads and
wrapper, permit, occurrence, acquisition and shared-lifecycle components.

Benchstat reports medians, uncertainty and comparisons. Its printed `p=0.000`
means below the displayed precision, not a zero probability. Nonsignificance is
not equivalence. The generated median tables summarize the raw logs; benchstat
logs contain the statistical analysis. Normalized 64-call sequence and 128-call
loop totals include their VM/result work. The workload's `ns/invocation` metric
uses verified callback counts; zero-host-call controls have no such denominator.

## Memory

Each retention point runs in a fresh test process, three times, with one active
P and normal Go GC settings. Counts are 65,536, 262,144 and 1,048,576. Modes retain
none, the embedded-first index, a spill index, fixed 16 references, every 32nd
reference, or all references. Consultation modes are untouched, every scope
consulted before settlement, retained scopes first consulted late, and consulted
scopes retained through derived Go contexts.

Holder capacity is fixed and reported separately; temporary index selection also
contributes to allocation/peak measurements, but is dead before the post-GC live
measurement. A 4 KiB parent payload makes required parent retention visible.
The route is detached before GC. The retained references are kept alive through
the first live sample, then dropped before a second GC. Peaks are sampled every
4,096 invocations plus completion: they are lower bounds, not exact maximum
resident memory. HeapAlloc is Go heap accounting, not process RSS.

Retention amplification compares holder-subtracted live deltas with the
independent single-word control at identical held indices/counts. Fixed route,
parent, reporter and scope requirements remain in that accounting. For zero
retention or near-zero baselines the ratio is undefined. Negative small deltas
are runtime/baseline noise and remain in raw evidence. Three heap observations
describe variability; they do not establish a population confidence interval.

Native sibling-context retention uses separate non-inlined construction,
observation and held-reference phases. This avoids accidentally extending the
referent's lifetime through a temporary strong pointer returned by weak.Value.
It compares a required original parent with a before-run replacement where the
original value is invisible to the callback but remains reachable through the
coallocated materialization sibling. Reclamation is checked after the held phase
returns, not while its stack may still contain a strong context reference.

## Qualification safeguards

The separate forced-GC experiment disables automatic GC during allocation,
then measures live and after-release collection wall time and live collection's
PauseTotalNs delta. It uses 65,536 and 1,048,576 calls, untouched/consulted state,
and none/fixed16/sparse32/all retention. Three treatments are cyclic/reversed
across six fresh-process samples per cell. Its pointer-holder slice and no-payload
parent are identical between treatments, but differ from the main heap fixture;
do not combine the two experiments' byte baselines. Ranges describe observed
variability rather than production amortized GC overhead. Initial unbalanced
GC observations are retained separately and excluded from the final summary.

Preparation requires named research tests to appear in each overlaid binary.
Smoke tests execute every workload once before timing, checking callback,
resource-open/close and context invariants. Trace requires twelve named passing
example leaves. Heap analysis requires three records per cell. These gates
prevent empty selectors from being treated as passing experiments.

Initial unapplied-overlay/empty-trace logs and the weak-observer/missing-parameter
preflight failures are preserved with `preflight-` names. They are excluded from
qualification. Their corrected reruns are the evidence used by the report.
