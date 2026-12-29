# Performance and retention

One local cohort: Apple M2 Max, Darwin/arm64, go1.27.4. Protocol as in OWN.X2:
one prebuilt test binary per build, a fresh process per sample,
`GOMAXPROCS=2 GOGC=100`, `-benchtime 150ms -cpu 2 -count 1`, 16 rounds with
rotation and reversal, and a duplicate of the base binary as the noise floor.
Figures are medians of 16 samples. Raw samples, the median table and
`benchstat` output are in [`experiments/evidence`](experiments/evidence).
Commands are in [reproduce.md](reproduce.md). These ratios are not comparable
with earlier studies.

## Targets

| Target | A with scopes | Evidence |
| --- | --- | --- |
| Zero incremental ownership allocations per ordinary native or capability call | Met | Allocation counts below differ from the baseline by exactly one per **run** at every program size. |
| Zero incremental lookups, locks and atomics per ordinary call | Met | The VM passes the context it already passes. Nothing runs at dispatch. |
| No cost proportional to ordinary invocations | Met for calls. A host traversal costs two atomic loads with region marks (B2), or one 112-byte allocation with an exact scope (B1). | [Whole programs](#whole-programs-on-the-patched-vm) |
| Bookkeeping proportional to live obligations | Met | One live record after 1,000,000 short-lived acquisitions, [retention](experiments/evidence/retention.txt). |
| Fixed per-execution cost, priced separately | 48 B, 1 allocation, 25.0 ns | [Mechanisms](#mechanisms) |
| No confirmed material ordinary regression (X2 proposed 5%) | Partly. The fixed cost exceeds 5% of runs shorter than about one microsecond at the bare `vm.Run` level. Longer resource-free programs are within 5% with B2 marks. The exact B1 traversal exceeds 5% on a program made of many small host loops. | [Whole programs](#whole-programs-on-the-patched-vm), [engine path](#the-public-engine-path) |

## Density

128 native calls on the real, unmodified baseline VM
(`FOR x IN 1..128 RETURN OP(x)`), of which the first K acquire a zero-size
resource, so every allocation counted is ownership bookkeeping. Each candidate
does at each call what its mechanism requires there. Cells are ns per run ·
allocations per run. Source: [`bench/density_test.go`](experiments/bench/density_test.go).

| Candidate | K = 0 | K = 1 | K = 16 | K = 128 |
| --- | --- | --- | --- | --- |
| control | 4,591 · 5 | n/a | n/a | n/a |
| **A** execution context | 4,751 · 6 | 4,990 · 9 | 7,052 · 24 | 21,934 · 136 |
| **B1** scope around each acquiring call | 4,748 · 6 | 5,097 · 10 | 8,523 · 40 | 33,283 · 264 |
| **B2** marks around every call | 5,162 · 6 | 5,424 · 10 | 8,063 · 40 | 27,444 · 264 |
| **C1** authority per call | 7,798 · 134 | 8,046 · 137 | 10,432 · 152 | 26,766 · 264 |
| **C2** arena view per call | 7,124 · 9 | 7,414 · 12 | 9,672 · 27 | 25,979 · 139 |
| **X2T** typed producer | 4,756 · 6 | 4,988 · 9 | 7,015 · 24 | 21,398 · 136 |

| Reading | Value |
| --- | --- |
| A against the control at K = 0 | +3.5%, +1 allocation, +48 B per run. This includes the per-call `x <= K` test that every managed variant makes and the control does not. The [next section](#ordinary-dispatch-under-an-execution-context) isolates the context: +1.0%. |
| C1 against A at K = 0 | +64.1%, +128 allocations per run, 23.8 ns per call |
| C2 against A at K = 0 | +50.0%, +6,448 B per run |
| B2 against A at K = 0 | +8.7%, 3.2 ns per bracketed call |
| X2T against A at K = 128 | -2.4%, 4.2 ns per acquisition, same allocations |
| X2T against A at K = 0 | +0.1% |
| A per acquisition, from K = 0 to K = 128 | 134.2 ns and one 64-byte record |

The typed-producer control differs from A only by the context lookup, which
is paid per acquisition (3.53 ns in isolation at the depth a native call sees)
and never on a call that does not acquire. Strict per-call authority (C) is the
only family whose cost is proportional to ordinary calls.

## Ordinary dispatch under an execution context

The same resource-free programs on the unmodified VM, with the caller's plain
context and with an execution context begun by the embedder. Cells are ns ·
allocations per run.

| Program | Plain context | Execution context | Change |
| --- | --- | --- | --- |
| `native-128` | 4,594 · 5 | 4,641 · 6 | +1.0% |
| `capability-128` | 7,564 · 262 | 7,616 · 263 | +0.7% |
| `compound-count-128` | 799 · 4 | 846 · 5 | +5.8% |

## Whole programs on the patched VM

The same benchmark source built against the pinned baseline module and against
the patched export. The caller passes `context.Background()` in both. `base-dup`
is the second run of the base binary and bounds the noise. Cells are ns ·
allocations per run, with the change in time against base.

| Program | base | base-dup | patched, B2 marks | patched, B1 scope ended when unused | patched, B1 scope kept for the loop |
| --- | --- | --- | --- | --- | --- |
| `return-constant` | 91.8 · 1 | -1.1% | 141 · 2 (+53.3%) | 141 · 2 (+53.3%) | 141 · 2 (+53.4%) |
| `native-128` | 4,602 · 5 | +0.1% | 4,577 · 6 (-0.5%) | 4,634 · 7 (+0.7%) | 4,770 · 7 (+3.7%) |
| `capability-128` | 7,580 · 262 | -0.2% | 7,847 · 263 (+3.5%) | 7,907 · 264 (+4.3%) | 8,312 · 264 (+9.7%) |
| `loop-128` | 5,079 · 10 | +0.2% | 5,132 · 11 (+1.0%) | 5,187 · 12 (+2.1%) | 5,332 · 12 (+5.0%) |
| `nested-16x8` | 7,278 · 58 | -0.3% | 7,378 · 59 (+1.4%) | 8,094 · 76 (+11.2%) | 10,102 · 76 (+38.8%) |
| `count-lent-128` | 798 · 4 | +0.1% | 854 · 5 (+7.1%) | 850 · 5 (+6.5%) | 853 · 5 (+6.9%) |
| `to-array-lent-128` | 2,337 · 10 | -0.4% | 2,382 · 11 (+1.9%) | 2,378 · 11 (+1.7%) | 2,386 · 11 (+2.1%) |
| `reverse-lent-128` | 3,206 · 12 | -0.6% | 3,266 · 13 (+1.9%) | 3,285 · 13 (+2.5%) | 3,280 · 13 (+2.3%) |

Reading the table:

| Observation | Value |
| --- | --- |
| Fixed cost per run, any traversal variant | +1 allocation, +48 B, and +49 ns on `RETURN 1` |
| 128 native calls, B2 | -0.5% against a noise floor of +0.1% |
| 128 capability reads, B2 | +3.5%, +1 allocation |
| 17 host traversals (`nested-16x8`), B2 marks | +1.4%, +1 allocation |
| The same, exact scope ended when unused | +11.2%, +18 allocations, 42.2 ns per traversal over B2 |
| The same, exact scope kept for the loop | +38.8%, +18 allocations, 160.2 ns per traversal over B2 |

What this does and does not show:

- Allocation counts differ from the baseline by exactly one per run with B2,
  whatever the program does. Nothing is added per call.
- The fixed cost of about +49 ns is a large ratio only where the whole run is
  shorter than a microsecond (`RETURN 1`, `count-lent-128`). It is twice the
  isolated begin-and-seal cost because the patch also stores the execution in
  the VM state and hands off to the result.
- `capability-128` is slower in the patched binary by more than the fixed
  cost, although the patch does not touch member access and the same program
  on one binary shows no effect of the context
  ([above](#ordinary-dispatch-under-an-execution-context)). `native-128`,
  which runs the same loop and dispatch, shows no slowdown. The difference is
  not explained by this study and would need a second platform to settle.
- An exact scope ended at once costs 42.2 ns per host traversal over B2, which
  matches the isolated cost of an empty scope (39.8 ns). Keeping the scope
  for the whole loop costs 160.2 ns per traversal. The difference is
  consistent with the scoped iterator being a closer, which the legacy
  tracker, left in place by the patch, then tracks for every host traversal.
  That cause was not profiled.

Programs that acquire, which only run on the patched VM. Cells are ns · bytes ·
allocations per run.

| Program | B2 marks | B1 scope ended when unused | B1 scope kept for the loop |
| --- | --- | --- | --- |
| `acquire-1` | 410 · 384 B · 7 | 411 · 384 B · 7 | 410 · 384 B · 7 |
| `acquire-16-of-128` | 12,324 · 1,560 B · 40 | 12,405 · 1,672 B · 41 | 12,587 · 1,704 B · 41 |
| `acquire-128-of-128` | 23,902 · 9,624 B · 264 | 23,901 · 9,736 B · 265 | 24,070 · 9,768 B · 265 |
| `fresh-cursor-8` | 873 · 544 B · 10 | 906 · 592 B · 10 | 889 · 592 B · 10 |
| `fresh-cursors-16x8` | 10,404 · 4,120 B · 88 | 11,086 · 5,000 B · 89 | 10,850 · 5,032 B · 89 |

## The public engine path

An embedder does not call `vm.Run` on a bare program. The same comparison
through the public engine path (a compiled plan, a new session, the run,
encoding and disposal) puts the fixed cost in proportion. Cells are ns ·
allocations per execution. Supplementary run with the same protocol, raw
samples in `bench-engine-*.txt`.

| Program | base | base-dup | patched, B2 marks |
| --- | --- | --- | --- |
| `RETURN 1` | 1,340 · 33 | -0.1% | 1,380 · 34 (+2.9%) |
| 128 native calls | 10,672 · 58 | +0.1% | 10,738 · 59 (+0.6%) |

## Mechanisms

Source: [`bench/micro_test.go`](experiments/bench/micro_test.go).

| Mechanism | ns/op | B/op | allocs/op |
| --- | --- | --- | --- |
| Pass an existing context | 0.88 | 0 | 0 |
| Begin and seal one execution that acquires nothing | 25.0 | 48 | 1 |
| The same with `context.WithValue` and a separate handle | 23.8 | 52 | 2 |
| Begin, first acquisition (lazy account), drain | 180 | 240 | 3 |
| Find the authority, depth 1 | 3.53 | 0 | 0 |
| Find the authority, depth 6 | 10.3 | 0 | 0 |
| Find the authority, depth 16 | 19.1 | 0 | 0 |
| Acquire and release, steady state, depth 1 | 106 | 64 | 1 |
| Acquire and release, depth 6 | 161 | 64 | 1 |
| Acquire and release, depth 16 | 276 | 64 | 1 |
| Acquire and release through a typed handle (X2T) | 104 | 64 | 1 |
| Refusal on an expired context | 7.06 | 0 | 0 |
| Refusal on an unmanaged context | 3.83 | 0 | 0 |
| B1 scope, nothing acquired | 39.8 | 112 | 1 |
| B1 scope, one private acquisition | 195 | 176 | 2 |
| B2 bracket, nothing acquired | 5.59 | 0 | 0 |
| B2 bracket, one captured acquisition | 162 | 128 | 2 |
| C1 authority for one call | 20.1 | 48 | 1 |
| C2 arena view for one call | 15.5 | 50 | 0 |

Acquisition cost grows with derivation depth by more than the lookup alone,
because admission also reads `Err` on the caller's derived context, which walks
the same chain. A native called by the VM is at depth 1.

## Retention

Five fresh processes per mode, two forced collections, growth of the live heap
per retained object. Source: [`cmd/retain`](experiments/cmd/retain/main.go),
raw output in [`retention.txt`](experiments/evidence/retention.txt).

| Retained after expiry, 32,768 objects | Bytes each |
| --- | --- |
| Execution contexts (A), each with one acquisition made and drained | 48 |
| Ended scope contexts (B1) | 112 |
| Ended capture handles (B2) | 64 |
| Settled grants | 64 |
| Per-call authority views (C1) | 48 |
| Arena views (C2), one retained per 64-record chunk | 3,201 |

| 8 MiB parent probe: what stays after the execution ended | Retained |
| --- | --- |
| The execution context | 8 MiB, the Go parent |
| A B1 scope handle | 8 MiB, through the scope context |
| A settled grant | under 11 KB of process noise, not the parent |
| A B2 capture handle | under 11 KB of process noise, not the parent |

One long-lived duty among 1,000,000 short-lived ones leaves one live record and
no heap growth beyond process noise.

## API and migration footprint

| | Context helpers (this study) | OWN.X2 typed producers |
| --- | --- | --- |
| Changed released signatures | 0 | 0 for ordinary functions |
| New public declarations | 6 functions, 2 types, 3 errors in `pkg/sdk` | Typed outcome and scope types, an opt-in native form, and an acquiring counterpart for each capability that can open |
| New interfaces a provider must implement | 0 | One per acquiring capability |
| Wrapper and consumer duplication | None. Wrappers forward the context they already forward. | Each acquiring interface needs a capable caller, receiver checks and forwarding |
| Third-party interfaces | Work unchanged | Need a Ferret-specific counterpart |
| Provider migration | Wrap the open call in `sdk.Acquire`. Scope private work. | Re-express acquiring producers in the typed form |
| VM and runtime patch in this prototype | 320 added, 17 removed lines in eight files, plus the owner package | Not prototyped here |
| Per-callback attribution | Contractual | Enforced |

The X2 column summarises its
[decisions](https://github.com/MontFerret/ferret/blob/281c49c996467968961f163693d415c55792fe04/docs/maintainers/architecture/own-x2/decisions.md#what-each-addition-costs).
It was not rebuilt here beyond the typed control in the density experiment.
