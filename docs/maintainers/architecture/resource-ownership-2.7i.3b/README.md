# Task 2.7i.3b — Runtime research and invocation cost

**Baseline:** PR #1182, `8a328d479cdc6884420767fca009d9ba7d6b99c0`.
**Status:** research and experimental qualification; no production architecture
selected, no public/FQL behavior changed, and no ownership cutover activated.

Native ARM64 measurements confirm that passing an existing Go Context or
CallContext allocates nothing in the isolated controls. The material costs are
durable invocation identity, wrapper/argument escape, atomic settlement, and
state created by resource/diagnostic operations. The pinned baseline's 64-call
sequence remains about 2.31× the original in the longer matched campaign;
the original does not satisfy the later cleanup and retained-scope contracts.

Independent two-word views are a useful convergence candidate: they remove
descriptor indirection and consulted-sibling retention, but increase ordinary
allocation bytes/counts and do not universally improve throughput. At a million
scope-consulting calls with the same 32,768 contexts retained, post-GC heap is
38.28 MB batched, 2.89 MB independent single-word, and 2.63 MB independent
two-word, including identical holder storage. Complete untouched retention
instead favors the smaller single-word representation. These are measured
trade-offs, not production acceptance.

## Research bundle

- [Comparative runtime traces](comparative-runtimes.md): Go/compiler, wazero,
  Goja, Starlark-Go, Lua, Wasmtime, CPython and V8, with pinned primary sources.
- [Mechanism applicability matrix](applicability.md): all requested dimensions,
  including guarantees unavailable through Ferret's existing Go callback surface.
- [Measured cost decomposition](cost-decomposition.md): four revisions,
  component costs, compiler escape/profile attribution, retention and GC.
- [Function/workload assessment](usage-assessment.md): Core/contrib source
  inventory, manual transitive traces, twelve executed examples, controlled loops.
- [Experimental contracts](experiments.md): supported/missing contracts,
  allocation, synchronization, complexity and 2.7e compatibility.
- [Replay methods](methods.md) and [verification/review](verification.md).
- [Upstream pins](upstreams.json), [raw command journal](evidence/commands.jsonl.gz),
  [source hashes](evidence/upstream-files.json) and experimental fixtures.

## Ranked shortlist for convergence

Rank is the priority for further architecture evaluation, considering semantic
evidence, implementation size, throughput, allocation and retention. It is not a
choice of production replacement or an assertion that every row is equivalent.

| Priority | Option | Evidence and remaining trade-off |
| --- | --- | --- |
| 1 | Independent durable two-word view, shared immutable dependency record, lazy private diagnostics | Strongest measured compromise among the independent VM views: stable identity, no sibling view array, no separate private descriptor. Ordinary sequence is 4.03% slower than batching in this campaign; 1,112 B/66 allocations vs 648 B/6. Untouched retained views are larger. Needs maintainer workload/retention priorities and 2.7e integration proof. |
| 2 | Independent single-word view control | Smallest source change and 640 B/65 allocations for the sequence; removes spill-sibling amplification. Sequence is 22.90% slower than batching here, and consulted private descriptors remain. Retain as the minimum-change correctness control. |
| 3 | Shared ownership/diagnostic lifecycle machinery | Normal-path component evidence shows fewer wrappers and allocations without a new public callback API. This is an incomplete mechanism experiment: exceptional routing, optional behavior, concurrency, retention and ownership-cutover contracts must be established before a VM comparison or production decision. |

Keep the current batched implementation as a measured control while the
architecture decision is open. It remains fastest for some ordinary paths and
smallest under complete untouched retention, but the consulted-sibling finding
is still material; this research does not close Task 2.7i.2 F2.

Private frame reuse is an orthogonal technique. The first frame experiment's
large slowdown partly came from a second defer disabling compiler open coding.
Merging its cleanup into the existing defer cut sequence time from 5.06 to
3.35 µs at unchanged bytes/allocations. It still allocates durable views and adds
private bookkeeping; the experiment does not justify a general verdict against
frame reuse. Native execution/materialization sibling-parent retention is a
separate allocation/lifetime decision and remains unresolved.

## Recommendations for joint architectural work

1. Preserve the single CallContext surface, callback signatures, context values,
   services, cancellation/cause and optional AfterFunc behavior. Resource-free
   results do not imply context independence or purity.
2. Separate shared dependency references from durable invocation identity and
   reusable private execution state. "Immutable" describes the dependency
   record, not the mutable service objects it may reference.
3. Preserve lazy private-state identity and seal-before-recovery/retry behavior.
   Measure cold lookup, consulted state and late use independently.
4. Use the component and mixed-resource evidence when evaluating 2.7e. Do not
   charge currently staged permit machinery to every existing VM callback, or
   accept a shared lifecycle design until its missing contracts are proved.
5. Evaluate Task 2.7i.3a proposals against the same fixtures, including consulted
   sparse retention, native sibling parents, joined workers, nesting, retries,
   and compiler defer lowering. No 2.7i.3a source was incorporated here.
6. Keep the final architecture and performance acceptance with maintainers.
   This branch intentionally contains research/tooling/overlays and evidence,
   rather than production replacements.

## Limitations

Timing is one native ARM64 host/toolchain, with normal desktop activity, one
active P and no CPU affinity guarantee. Worker timing is concurrency on one P;
multi-core throughput is not qualified. Race suites exercise concurrent
correctness separately. Earlier Linux/amd64 evidence is reused as historical
context, not pooled with native samples. No additional hosted runners were used.

The example corpus is twelve local Core programs, not production traffic.
Contrib's pinned source has an older callback ABI and was inspected rather than
silently ported. External browser/database/service workloads and cross-runtime
throughput were not executed. Shared-lifecycle full retention/exceptional
qualification and a production ownership cutover remain outside the evidence.
