# OWN.X1 · Experiment handoff

These are hypotheses for the March 11 archive, before measurement. Paths start at the root of `5f387ebcfc956840d42a146f7a55f49766e809ff`. Keep the archive unchanged. Use separate Go prototypes and distinguish an adapter around the old VM from a modified execution path.

## What needs an experiment

Three identical-looking returns can mean "use my client", "release this new lease" or "here is another view of the same lease". A host function can also save an argument without returning it. Neither `runtime.Value` (`pkg/runtime/value.go:9–15`) nor `setCallResult` (`pkg/vm/vm_host_calls.go:145–175`) distinguishes them. Copies of registers and array entries preserve references (`pkg/vm/vm.go:128–137`, `pkg/runtime/array.go:114–127,314–326`). Count obligations issued at acquisition, independently of visible aliases.

Several consumers already have a narrower duty. Trace `Loop.EmitFinalization` (`pkg/compiler/internal/core/loop.go:159–170`) and `compileEvent` (`pkg/compiler/internal/wait.go:113–164`) to `OpClose` (`pkg/vm/vm.go:271–285`). Errors can leave before the instruction. Channel EOF sets the same flag that suppresses stream release (`pkg/runtime/observable_iter.go:29–63`). A lazy result opens an iterator but closes only its source (`result.go:31–105`). These are testable independently of any policy for resources returned by modules.

## Competitors

| ID | Implement just enough to distinguish the policy | What could falsify the case for it |
|---|---|---|
| M · Minimal | Host owns external values. Acquire, use and defer release inside the native operation or an explicit caller-owned bracket. Return data or externally supported borrows. Consumers guard only their own iterators and subscriptions. | A required live return has no viable caller/provider bracket, or every module has to rebuild the same per-run handoff. Include the price of explicit teardown. |
| R · Run scope | Give participating factories a fresh per-invocation cleanup stack. Push one entry per accepted release, allow early consumption, drain on failure. On success move the entire outstanding stack to the result, drained by explicit close. No output scan. | A scalar answer pins thousands of discarded leases, or empty scopes impose significant costs. Test immediate local release separately. |
| P · Provider leases | A provider owns a table or pool. Lend views, release the batch at the boundary, require explicit export of a lease for longer use. Pin the provider until the last independent lease ends. | Selective survival needs an export signal that ordinary FQL or opaque modules cannot give. Count bookkeeping and over-export when a producer opts in early. |
| G · Trace at handoff | Register new resources. At success walk a declared, stable output graph with a visited set, transfer reachable tokens and release the rest. On unknown edges conservatively keep all or reject. | A single handle among many ordinary nodes forces a large scan, a lazy source gets consumed, or an opaque edge hides the survivor. Compare guarded empty-set bypass. |
| C · Count references | Model retain/release for handle-bearing slots and container edges. Transfer before dropping overwritten slots. Explicit pins for host retention. | Cycles, missed mutations or hidden roots break last-use release. Price the ordinary write barrier in an isolated kernel, without presenting it as a complete VM. |

Prioritize M vs R on real compiled runs, P vs R on rare escapes and G vs R on nested outputs. A smaller correct subset with named exclusions is more useful than five incomparable timings. Keep unmodified historical behavior as a separate control. It does less work than M in some paths.

## Small harness

1. Use a fake provider with monotonic acquisition IDs, two wrappers per lease and optionally two leases over one shared physical object. Record acquire, use, close attempt, close outcome and provider shutdown in order. Make double close and use after release visible. Track peak and final open counts independently of Go heap. Provide cheap counters for timing, a full log only for correctness, and a variant with a distinct retained payload per acquisition. Avoid a test registry that keeps closed values alive.
2. Compile once, reuse a VM serially, install fixed-arity and variadic Go functions and consume a checksum. The patterns are in `pkg/vm/vm_test.go:16–72` and `test/integration/benchmarks/bench_udf_test.go:37–134`. Test the Session/Result path separately. A wrapper can pass R through the run context, own the returned result and drain on all failed deliveries. Count context setup inside the timer. Such a wrapper alone cannot fix VM-internal exits or intercept a hidden iterator.
3. Give M a real owner. For identical live-return semantics, hold a caller-owned batch through consumption. For data-only semantics, release locally. For P supply the exact export set as an explicit input and report that advantage. In G use declared edges only, with an iterative traversal and stable node IDs. Do not iterate arbitrary results. Charge construction of policy-specific metadata. Label synthetic graphs, explicit oracles and omitted costs.

## Workloads and hypotheses

| Run or model | Vary independently | Question to resolve |
|---|---|---|
| `RETURN @x`, `FOR i IN 1..@n RETURN {v: i + @x}`, nested UDF identity, repeated pure native calls | Tiny vs 1,000+ iterations, 0/1/6 arguments, O0/O1 where available | Does adding a boundary cost per run, per call or per ordinary value? Compare lazy vs always-installed context and an unmodified run. Verify actual calls survive optimization. |
| `LET h = ACQUIRE() RETURN {one: h, many: [h,h]}`, borrowed `RETURN @h`, host echo and opaque box | Ranges of 0, 1, 16, 1,024 distinct acquisitions at fixed alias count, then many aliases of one. Return none, one or all. | Does cost follow new obligations? Can a held result keep an unrelated large allocation or exhaust a provider with a small cap? |
| Data loop calling `USE(ACQUIRE(i))` vs a native operation that returns just data | Increase loop length, repeated protected failures, long-held results, immediate release vs deferred release | Record peak handles **during** the run, including before any result exists. Can closed callbacks or unused stack capacity still retain payloads? |
| Controlled chain, wide tree, shared diamond, cycle, opaque or lazy leaf | Depth to 10,000 if feasible, fixed one handle, large ordinary subtrees, mutate an edge after return | Does traversal scale with distinct nodes and edges? Count visits and side effects. Does an unknown edge force retention or a false release? |
| Reused session and large UDF temporaries | Hold VM alone, VM plus open result, closed but reachable result, then drop roots. Include tail-call shrink and failing callee followed by another run. | Separate register, frame and caller retention from cleanup metadata. `pkg/vm/vm_udf_calls.go:163–198` reslices before clearing. `pkg/vm/internal/frame/stack.go:16–23` truncates on reset. Check second-run output as well as heap. |

## Correctness gates

- Each accepted obligation gets one release **attempt** at its specified boundary, even if it fails. No close for a borrow. A duplicate registration is a protocol error. Distinct leases on one client must both be returned. Keep the provider usable through the last valid use. Do not count a failed release as successful.
- Test result never read, first row only, EOF, iterator error, cancelled read, double close, use after close, iterator identical to source vs independent cursor, and a row that depends on a live cursor. Test an after-run hook rejecting VM success (`session_test.go:52–86`), helper teardown before first read (`engine.go:99–126`) and run B while A's result is held. A raw `VM.Run` has no result closer.
- Instrument `FOR` exhaustion, LIMIT, body failure, iterator failure, protected unwind and repeated recovery (`test/integration/vm/vm_udf_protected_unwind_test.go:5–35`). Use a stream whose closed channel still requires unsubscribe. Test filter match, unmatched EOF, timeout, cancellation and error after subscribe. Replace the no-op probe in the pattern from `test/integration/vm/vm_waitfor_event_test.go:24–62,112–145` in the harness only.
- Inject failure after acquisition but before return, a value plus error, recovered and propagated panic, two failing closers and a panicking closer. Preserve the primary outcome, attempt the remainder in dependency order, and surface secondary failures. Test stale registration, callback reentry, independent nested sessions and explicit export to a host worker. Hidden retention without export is a contract counterexample. Do not race a shared Session (`session.go:12–21`).

## Measurement discipline

Report Go version, platform, CPU, parallelism, GC settings, flags, optimization, sample counts and exact commands. Save raw runs. Interleave comparable variants, repeat independent samples, report medians and spread, absolute ns/op, ops/s, B/op and allocs/op plus paired differences. Time acquisition, return, first/last use and cleanup separately as well as end-to-end. Include tail cleanup latency and peak open count with a controlled slow closer. Separate deliberate waiting from CPU work.

For retained heap use isolated equal workloads, a pre-run GC baseline and forced GC at each held state, sample live bytes and keep intended roots alive through sampling. Repeat with empty payloads. Treat small signed differences as noise unless repeatable. Run correctness and race checks separately from timings. Record limits, failures, unmeasured variants and changes in guarantees. A faster design that drops a required release fails that comparison.
