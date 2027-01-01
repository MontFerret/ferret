# OWN.X3f.1 · The cost of two-arm managed WAITFOR ANY

**Extra allocation on fresh and borrowed ANY — reproduced and attributed.**
At [#1235](https://github.com/MontFerret/ferret/pull/1235), the deadline fix
requests each child's cancellation channel before launching its worker.
The loser can otherwise be canceled before it needs a private channel.
**Latency is inconclusive for both paths.** The maintainer retains both
performance holds.

## Where the count changed

[#1222](https://github.com/MontFerret/ferret/pull/1222) measured A → C. A is
the #1221 reference, B adds collection construction, C fixes grouped deadlines
and queued loans, and D is the qualified #1235 head. A and B have known
correctness defects and serve only as controls.

The cells show median **B/op, allocs/op** at 600 ms. Every allocation count
was constant across ten rounds. Managed ALL medians matched across Go versions.

| Go | Path | A · 76b971f5 | B · 66d5618e | C · e8cae057 | D · 0d0794ff |
|---|---|---:|---:|---:|---:|
| 1.26.9 | Fresh ANY | 4238, 71 | 4237, 71 | 4360, 72 | 4360, 72 |
| 1.27.4 | Fresh ANY | 4238, 71 | 4239, 71 | 4360, 72 | 4360, 72 |
| 1.26.9 | Borrowed ANY | 3005, 48 | 3004.5, 48 | 3128, 49 | 3128, 49 |
| 1.27.4 | Borrowed ANY | 3004.5, 48 | 3003.5, 48 | 3128, 49 | 3128, 49 |
| Both | Fresh ALL | 4400, 74 | 4400, 74 | 4416, 74 | 4416, 74 |
| Both | Borrowed ALL | 3168, 51 | 3168, 51 | 3184, 51 | 3184, 51 |

Only B → C changes the count. The paired ANY increase was +1 in every
round (two-sided sign p = 0.002 per path and toolchain). The median byte
increase across that step was 121–124.5 B/op on this host. Ordinary groups
kept 47 allocations for ANY and 50 for ALL.

## What allocated

In the [iterator](../../../pkg/vm/internal/data/stream_group_iterator.go),
B first requests a live child's `Done()` at the receive select.
The benchmark provider ignores its context. A winner can therefore finish
before its sibling enters `Read`. Go's `cancelCtx.cancel` installs a shared
closed channel when nobody has requested one yet. C and D call
`armCtx.Done()` for each live child before its worker starts. This forces
`context.(*cancelCtx).Done` to allocate both private channels. ALL already
needs both readers to receive.

* **Size.** A two-arm slice went from one 32-byte allocation to one 48-byte
  allocation. The iterator grew from 184 to 192 bytes within the same
  192-byte class. Padding B alone kept the counts. Calling `armCtx.Done()`
  alone on B raised ANY to 72/49, with ALL unchanged.
* **Profiles.** At rate 1, subtracting 1x from 10,001x for VM and worker
  stacks and dividing by 10,000 gives 1.037–1.066 private child channels/op
  in B's ANY workers.
  C and D allocate exactly two at startup. ALL uses two throughout.
  At 112 bytes each, the extra 0.934–0.963 channels plus 16 bytes
  predict about 121–124 B/op for ANY. The profiled VM deltas agree within
  1 B/op. Go truncates allocs/op, so a fractional average increase can
  show as +1. Profiling changes scheduling and these rates are local.
* **Scheduling.** In separate probes on B, D and the trial, both workers
  started, exited and were canceled on every run. On B with Go 1.27.4
  and `GOMAXPROCS=2`, 341 fresh and 359 borrowed losers entered `Read` per
  10,001 waits. Their final channels matched Go's shared closed channel
  9,677 and 9,662 times. D had zero matches. Holding the winner until
  the loser reached the select eliminated sharing on all versions.
  Holding the loser until cancellation produced 10,001 matches on B and
  the trial, zero on D. The saving depends on scheduling and provider use
  of `Done`.

## Latency

Median paired time change for B → C, with the second and ninth ordered
changes in brackets. These are nominal 97.85% intervals for a median under
independent, identically distributed continuous pairs. The repeat reversed
the revision order in each round.

| Go | Path | 600 ms | 1.2 s |
|---|---|---:|---:|
| 1.26.9 | Fresh | −4.0% [−36.0, +52.4] | +13.8% [−11.3, +34.3] |
| 1.26.9 | Borrowed | −3.2% [−25.8, +11.4] | +24.2% [−10.5, +32.3] |
| 1.27.4 | Fresh | +16.2% [−7.6, +30.9] | −2.3% [−17.6, +26.2] |
| 1.27.4 | Borrowed | +11.7% [−36.3, +23.0] | −10.1% [−22.9, +36.7] |

All four point estimates changed sign. Unpaired benchstat p-values for
these eight comparisons ranged from 0.190 to 0.853, unadjusted. The guest
recorded about 19% CPU steal across the two series. The results resolve
neither a slowdown of the historical magnitude nor equivalence.

## Decision

**Open one separate task to defer channel publication.** In the trial,
`consumeArm` stores `ctx.Done()` on worker exit before
signaling either wait group. `completeArm` waits for that worker before
reading and waiting on its published channel. The whole-group path already
joins workers through `it.done` before checking the channels. Keep the
caller checks, local cancellation for a live caller and both joins before
settlement. A worker that returns while notification is delayed still
publishes a channel the guard must wait on.

In ten new alternating D/trial pairs per Go version, the trial recovered
one reported allocation in every ANY pair. Median paired savings were
106–106.5 B/op fresh and 108–108.5 borrowed. ALL kept its median bytes
and counts. No speedup claim.

On each Go version, D and the trial each passed 840 focused cases normally
and under `-race`, including 708 managed wait cases. All 36
[delayed notifications](../../../pkg/vm/managed_wait_deadline_test.go)
preserved deadline, cause and queued loans. Race stress at 1, 2 and 4 CPUs
passed 1,890 executions per revision and toolchain, covering loser shutdown,
matched ALL retirement, rollback and cleanup order on failure or panic.

Reject the change if the saving disappears on replay,
either join can be bypassed, an arm races retirement or any
[managed wait guarantee](own-x3a.md#managed-event-waits-in-ownx3c) fails.

## Measurement

The [compiled benchmark](../../../pkg/vm/ownership_waitfor_bench_test.go)
and [provider](../../../pkg/vm/ownership_waitfor_fixture_test.go) had matching
wait bodies and grants across revisions. Compilation, VM creation and
warm-up precede timing. Each run includes the trigger barrier, reader
shutdown, result check and close. ANY has one ready arm and ALL two. Both
arms must match the expected factory, release and loan counts including
warm-up. Borrowed streams stay open.

Linux/amd64, AMD EPYC 9V74 KVM guest, power settings unavailable. Separate
binaries, serial execution, Go 1.26.9 and 1.27.4, CGO disabled, GOGC=100.
Screen all nine paths at 300 ms, then run ten ABCD/DCBA rounds of the six
grouped paths. Set `binary` to a unique absolute path per checkout and Go version.

```sh
export GOWORK=off GOFLAGS=-p=2 GOMAXPROCS=2 GOGC=100 CGO_ENABLED=0
go version
go test -mod=readonly -c -o "$binary" ./pkg/vm
(cd pkg/vm && "$binary" -test.run='^$' -test.bench='^BenchmarkOwnershipWaitFor$/.*/.*/^(Any|All)$' -test.benchmem -test.benchtime=600ms -test.count=1)
```
