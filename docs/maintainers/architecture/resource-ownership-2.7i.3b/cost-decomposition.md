# Measured invocation costs

Native Apple M2 Max, Darwin/ARM64, Go 1.27.4. All numbers below are measured
fixture medians, not universal operation prices. See [methods](methods.md),
[environment](evidence/environment.json), [host state](evidence/native-host.txt)
and [exact command journal](evidence/commands.jsonl.gz). Desktop activity remained
present. Per-comparison p-values are exploratory and not corrected for the many
workload comparisons; no workload-weighted overall speedup is claimed.

## Matched historical comparison

One-second samples, eight per revision. Cells are ns/op / B/op / allocs/op.

| Workload | Original | Reviewed | 2.7i.1 | Pinned 2.7i.2 |
| --- | ---: | ---: | ---: | ---: |
| 64 host calls | 1,254 / 24 / 1 | 2,886 / 1,128 / 4 | 2,927 / 1,128 / 3 | 2,901.5 / 648 / 6 |
| 128 scalar host calls in a loop | 9,305 / 2,184 / 133 | 12,455.5 / 4,296 / 137 | 12,651 / 4,296 / 137 | 12,170.5 / 3,304 / 141 |
| 128 borrowing host calls | 10,443.5 / 2,168 / 132 | 12,908 / 4,296 / 137 | 12,975 / 4,296 / 137 | 12,537 / 3,304 / 141 |
| Session, no hook | 1,593.5 / 1,464 / 25 | 1,792.5 / 1,640 / 27 | 1,765 / 1,656 / 27 | 1,792.5 / 1,688 / 27 |
| Scalar JSON materialization | 568.75 / 424 / 9 | 630.05 / 504 / 10 | 640.25 / 520 / 10 | 648.9 / 552 / 10 |

The 64-call whole-workload normalization is approximately 19.59 / 45.09 /
45.73 / 45.34 ns per host invocation. The scalar-loop normalization is 72.70 /
97.31 / 98.84 / 95.08 ns per invocation, including iteration, argument transport,
results and cleanup. These are not pure marginal dispatch costs.

The independent three-second sequence campaign measured about 1.224 µs original
and 2.830 µs pinned baseline: a 131.07% increase (nominal p<0.001, eight samples).
This confirms a residual cost on native ARM64. It does not make the original or
reviewed implementations correctness-equivalent: they lack later cleanup and
stable late-scope guarantees. The old two-word representation in the reviewed
code is also not equivalent to the independent two-word prototype below.

Full [historical medians](evidence/historical-medians.md),
[historical uncertainty](evidence/historical-benchstat.txt) and
[long sequence uncertainty](evidence/sequence-long-benchstat.txt) retain the
straight-line, iterator, pool, cleanup and hook controls. Straight-line execution
and idle pool reuse remain allocation-free.

## Isolated components

Eight order-balanced fresh-process samples per cell. The complete
[component table](evidence/components-medians.md) and
[uncertainty](evidence/components-pooled-benchstat.txt) include all controls.

| Component/control | ns/op | B/op | allocs/op | Interpretation |
| --- | ---: | ---: | ---: | --- |
| Pass existing Go Context | 2.108 | 0 | 0 | No-inline call and observable interface assignment |
| Pass existing CallContext | 2.407 | 0 | 0 | Same support boundary; no new wrapper |
| New direct wrapper | 20.575 | 16 | 1 | Parent already exists; escaping wrapper value |
| Box 24-byte value | 20.110 | 24 | 1 | Escaping value box |
| Allocate boxed pointer target | 14.895 | 24 | 1 | Pointer interface needs no second value box; target still allocates |
| Escaping one-word identity | 10.940 | 8 | 1 | Atomic-pointer-sized object |
| Atomic Store + CAS | 4.679 | 0 | 0 | Primitive control, not a complete settlement path |
| Plain / open-coded deferred increment | 2.106 / 2.419 | 0 / 0 | 0 / 0 | Defer cost depends on lowering and body |
| Existing private-scope lookup | 3.019 | 0 | 0 | Already resolved; no creation |
| New private Scope + empty Seal | 22.760 | 48 | 1 | Independent lazy-state allocation and settlement |
| Occurrence deposit + Take | 53.295 | 56 | 3 | Storage and errors.Join are part of this row |
| Permit creation + revoke | 31.315 | 48 | 1 | Existing staged owner; no resource |
| Existing Invoke + revoke | 55.710 | 72 | 2 | Adds CallContext delivery/callback to the staged permit |
| Acquisition construction + close | 29.855 | 48 | 1 | Local handle can remain on stack in this fixture |
| Permit + acquisition + adopt/settle/revoke | 160.050 | 152 | 4 | Includes resource state and ledger entry |
| Private scope + permits + reserve/cancel/drain | 180.500 | 240 | 5 | Composite private-authority path, not reservation alone |

Passing an existing context is therefore not the same cost as constructing an
escaping wrapper or issuing a durable invocation identity. The components share
a switch/harness and have interactions; subtracting or adding every median does
not reconstruct whole-call time. The remaining whole-workload cost includes
dispatch, cancellation, interface calls, cache/register/result operations,
synchronization and GC. No unexplained remainder is relabeled as context passing.

The staged permit costs are not paid by every current production VM callback:
production Adopt remains unavailable before 2.7e.

## Source-backed allocation attribution

The pinned baseline has a 104-byte owned-route structure that rounds to 112
allocated bytes here, an embedded first 8-byte view, and subsequent 16-view
128-byte arrays. In the 64-call fixture, four spill arrays plus the run record
explain 624 bytes above the unchanged 24-byte baseline remainder: 648 B/op.
Independent single-word spill allocation gives 112 + 63×8 + 24 = 640 B/op,
but raises the total allocation count from six to 65.

The reviewed run record is 80 bytes and its two 32-view spill arrays total
1,024 bytes. Task 2.7i.1 uses one 63-element spill for the static 64-site fixture;
its requested 1,008 bytes round to the same 1,024-byte allocation class. This
explains the allocation-count reduction without a byte reduction. Those older
views are 16 bytes and their late lookup/settlement contract differs from the
pinned baseline.

The independent two-word prototype has a 64-byte run record and 64 independently
allocated 16-byte views: 64 + 64×16 + 24 = 1,112 B/op and 66 allocations. Its
private Scope needs no additional immutable descriptor allocation. The frame
controls add one 8-byte frame allocation per run; they do not eliminate views.

The one-argument variadic loop also allocates an escaping 16-byte argument slice
per call. That is 2,048 bytes per 128-call loop already present in the original.
The [selected escape diagnostics](evidence/escape-selected.txt) and [full archive](evidence/escape.txt.gz) identify those variadic arguments
and route/view allocation sites; the ordinary-call allocation profiles attribute
them to callCachedHostFunction, nextHostAttempt and resolve. They are not new
CallContext wrapper allocations. Existing fixed-arity callbacks remain available;
this research introduces no new callback categories.

[Cold-path profiles](evidence/cold-components-alloc_space-top.txt) identify
Scope allocation, permit grants, list entries, acquisition state, pending
occurrences and errors.Join separately. [Workload profiles](evidence/cold-workloads-alloc_space-top.txt)
include real private cursor acquisition/release and physical cleanup failures.
Profiles include process/benchmark setup and FQL compilation even though those
are outside benchmark timers; their aggregate percentages must not be read as
steady-state per-invocation percentages. Overlay source line numbers must be
interpreted against generated replacements, not blindly against original files.

## Defer lowering is an interaction, not a constant

The first frame prototype added a second deferred cleanup to a dispatch function
with many returns. The pinned compiler disables open-coded defers when
NumReturns×NumDefers exceeds 15. Assembly confirms two deferprocStack calls for
that version, and none for the baseline/two-word/merged-defer versions. CPU
profiles corroborate deferprocStack and nextDefer work in the first frame case.

The matched six-sample [ablation](evidence/defer-ablation-medians.md) changes only
where the frame clear occurs: it moves into the existing settlement defer.
Bytes and allocations stay identical. The 64-call sequence falls from 5,055.5
to 3,352 ns; the scalar loop falls from 17,360 to 13,332.5 ns. The two-word control
is 3,061.5 ns / 12,697.5 ns in that same campaign. The residual frame overhead
and unchanged durable-view allocations remain visible. This result does not
justify rejecting private frame reuse in general, or describing every defer as
expensive. It identifies a concrete compiler interaction in this implementation.

## Retention and GC

At 1,048,576 calls with every scope consulted and the same 32,768 indices retained:

| Variant | Sampled peak heap delta | Post-GC delta | Holder-subtracted amplification vs independent single word |
| --- | ---: | ---: | ---: |
| Batched | 54,593,384 B | 38,275,624 B | 15.976× |
| Independent single word | 9,044,424 B | 2,887,264 B | 1.000× |
| Independent two words | 8,308,008 B | 2,625,080 B | 0.889× |

Each holder has the same 524,288-byte interface slice. Required parent/run state
is retained in the totals. All variants reclaim to baseline noise after release
(−592 B in these medians). Peaks are sampled lower bounds. Complete consulted
retention is 92,278,376 B batched versus 83,889,720 B two-word. Complete untouched
retention reverses that trade-off: 25,169,512 B batched versus 33,558,072 B
two-word, because untouched independent two-word views are twice the size.

The [full matrix](evidence/retention-medians.md) covers zero, first, spill, fixed,
sparse and complete retention; untouched, consulted, late and derived contexts;
three scales and three fresh processes per cell. Fixed live-reference cases
remain bounded across those scales. Small fixed-reference ratios are dominated
by required parent/run storage and should not be interpreted as per-view sizes.
The embedded first view also keeps its originating run record; it differs from
a spill view and is measured explicitly. Native controls reproduce the original
parent's reachability through a materialization sibling after replacement, and
reclamation once the retained callback context is released.

The [forced-GC control](evidence/gc-summary.md) disables automatic GC during
construction to isolate collector work. At the consulted sparse million-call
point, live collection takes 17.831 ms [17.474,18.067] batched, 6.211 ms
[6.000,6.738] independent single-word, and 4.232 ms [4.108,4.820] two-word.
Median live stop-the-world pauses are about 8.10 / 7.77 / 8.67 µs: collection
wall time is not a stop-the-world pause. These six-process order-balanced ranges
show real variability and are not production amortized GC costs or population confidence
intervals. The control explains why retention graph size matters beyond B/op.

## Architectural interpretation

The ordinary-call prototype campaign finds the independent two-word sequence
4.03% slower than batching at nominal p=0.010; scalar/value/service cases do not
establish equivalence or a universal speedup. Derived/nested cases improve while
retry is slower. Its view-size/descriptor trade-off improves consulted retention
while increasing untouched per-view bytes and allocation count. See the full
[prototype medians](evidence/prototypes-medians.md) and
[uncertainty](evidence/prototypes-benchstat.txt).

The [mixed escaping-resource loop](evidence/mixed-escaping-medians.md) dynamically
returns eight new resources among 128 calls and verifies their lifetime through
Result.Close. It is separate from private-temporary loops and the staged ledger
component. No corpus-wide mix is inferred from its chosen ratio.

The shared lifecycle component reduces separate eager composition from
144 B/4 allocations to 80 B/2 when untouched, and 128 B/3 when consulted. It
also reduces normal-path time in those fixtures, but lacks exceptional,
reporter/AfterFunc, concurrency and complete retention qualification. Its
fastest numbers are not evidence for a correctness-equivalent VM replacement.
