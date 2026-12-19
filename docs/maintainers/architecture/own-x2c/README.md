# OWN.X2c — Context-based resource management

**Recommendation: ACCEPT WITH CONTRACT AMENDMENTS. Deliver OWN.X2's owner model through one standard execution `context.Context` and additive `sdk.Acquire` / `sdk.Scope` helpers instead of typed producers, and amend X2 so that authority is execution-scoped rather than per-callback.**

Research only. No production runtime, SDK or capability interface is changed,
and no reconstruction is proposed without maintainer approval.

## Answers

| Question | Answer |
| --- | --- |
| Can the justified guarantees be met with standard contexts and explicit helpers? | Yes, all eight, with zero changed signatures. The runtime enforces them at the execution, scope and result boundaries. Two carry a condition: private lifetimes need the scope to be opened, and operation-bound diagnostics were not prototyped. Attribution of an acquisition to the callback that made it becomes contractual. |
| Is strict per-callback revocation necessary? | No. It costs one authority per call (+64.1% time and +128 allocations on 128 ordinary calls), it refuses valid asynchronous work such as `Stream.Read` payloads, and what it prevents is bounded by the execution's own account. |
| Is execution-scoped authority sufficient? | Yes for crossing executions, VM reuse, cancellation, sealing, limits, result isolation and publication. A context saved by one callback can still acquire during a later callback of the **same** execution. |
| Do explicit operation scopes close the remaining gaps? | Yes for private work and traversals, provided consumers bracket them. The VM loop and three runtime helpers do so in a 320-line patch. A consumer that does not bracket is safe and releases late. |
| How does it compare with X2 typed producers? | Same owner and same admission, with no duplicated interfaces, wrappers or consumers. Calls that do not acquire cost the same. An acquisition costs 4.2 ns more than the typed form, which is the context lookup (+2.5% when all 128 calls acquire). It gives up enforced per-callback attribution. |

## Principal findings

1. **The released API already carries everything needed.** Every native
   signature and every capability method that can open a resource takes a
   `context.Context` first, and the baseline VM forwards the caller's context
   to all of them unchanged. An execution context begun outside `vm.Run` makes
   the whole capability matrix work on an **unmodified** VM
   ([capabilities](capabilities.md)).
2. **X2's objections to context registration were about `Own(ctx, closer)`.**
   A factory helper admits and reserves before the open, so nothing starts at
   exhausted capacity, and admission checks the execution's own seal and
   cancellation, so `WithoutCancel` and fresh deadlines cannot bypass them
   ([amendments](amendments.md)).
3. **Ordinary calls cost nothing extra.** No allocation, lookup, lock or
   atomic is added per native or capability call. The fixed cost is one 48-byte
   allocation and 25.0 ns per execution. An acquisition costs
   about 134.2 ns and one 64-byte record
   ([performance](performance.md)).
4. **Typed producers buy almost no speed.** The typed control differs from
   the context form only by a 3.53 ns lookup per acquisition, and by
   nothing on calls that do not acquire.
5. **The twelve required counterexamples are executable** and pass under the
   race detector. Ten have the outcome X2 requires, one (a context saved by
   one callback and used during the next) is the amendment, and one
   (retention) is Go's own context semantics
   ([counterexamples](counterexamples.md)).

## Measured costs

| Measure | Result |
| --- | --- |
| 128 ordinary native calls, execution context against plain context, unmodified VM | +1.0%, +1 allocation, +48 B per run |
| The same on the patched VM against the baseline, `native-128` | -0.5% (noise floor +0.1%), +1 allocation per run |
| Smallest program, `RETURN 1`, bare `vm.Run`, patched against baseline | 91.8 → 141 ns, +1 allocation |
| The same through the public engine path (session, run, encode, dispose) | 1,340 → 1,380 ns (+2.9%, noise floor -0.1%) |
| 17 small host loops: region marks · exact scope ended when unused · exact scope kept | +1.4% · +11.2% · +38.8% |
| 128 acquisitions in 128 calls: A · typed control · per-call authority | 21,934 · 21,398 · 26,766 ns |
| Per-call authority with no acquisition at all, against A (C1 · C2) | +64.1% · +50.0% |
| Retained expired execution context | 48 B and its Go parent. Never the account, a resource or the result. |
| Live bookkeeping after 1,000,000 short-lived acquisitions | 1 record |

One local Darwin/arm64 cohort, 16 interleaved fresh-process samples per figure.

## Unresolved guarantees and known weaknesses

| Item | State |
| --- | --- |
| Per-callback attribution | Given up by amendment 1. Bounded by the execution account, not detected. |
| Context identity | A context derived inside `vm.Run` is not `==` to the caller's, and one baseline test fixture requires that. Beginning at the embedder keeps identity. Maintainer decision C2. |
| Traversal exactness | Allocation-free region marks (B2) misattribute an acquisition made concurrently by another goroutine of the same execution during `Iterate`, which would release it early. The exact derived scope costs one allocation per host traversal: +11.2% on a program of 17 small loops against +1.4% for B2. Decision C3. |
| Blocked factories | Waiting for them at the terminal makes dependent rollback safe and can block disposal. Decision C4. |
| Not prototyped | Debugger and retained-run paths, engine materialization, operation-bound reporting (X2.8), control-target proof (X2 row 28), removal of legacy `io.Closer` tracking. |
| Evidence breadth | One machine and operating system. No hosted qualification, by scope. |

## Documents

| Document | Content |
| --- | --- |
| [architecture.md](architecture.md) | Candidates, the execution context, the additive API, author examples, what consumers must do |
| [contract.md](contract.md) | Lifetimes, trust classes, enforced and contractual guarantees, Go context semantics, dependencies, retention |
| [capabilities.md](capabilities.md) | Matrix against alpha.64 declarations, compound operations, incompatibilities |
| [counterexamples.md](counterexamples.md) | The twelve required scenarios and the defects the tests found in the prototype |
| [performance.md](performance.md) | Density, whole programs, mechanisms, retention, API footprint |
| [amendments.md](amendments.md) | Proposed changes to OWN.X2, remaining risks, maintainer decisions |
| [reproduce.md](reproduce.md) | Environment and commands |
| [experiments/](experiments/README.md) | Nested Go module: prototypes, tests, patch, driver, raw evidence |

## Revisions

| Role | Revision |
| --- | --- |
| alpha.64, compatibility reference | [`e4873042`](https://github.com/MontFerret/ferret/tree/e48730424a7c1466c81b4fb34c826180b9c65be3) |
| Reconstruction baseline, prototype target | [`e11ab234`](https://github.com/MontFerret/ferret/tree/e11ab2346763e0e873b0bea35af2b45122571aee) |
| Contemporary main | [`6c656a22`](https://github.com/MontFerret/ferret/tree/6c656a22056df37da4103596ba31510b4801c0f6) |
| OWN.R3c, capability inventory | [`dbd33875`](https://github.com/MontFerret/ferret/tree/dbd33875a8588b5f17cf185a7295cb94066c4168/docs/maintainers/architecture/own-r3c) |
| Astra OWN.X1 | [`6d933b9d`](https://github.com/MontFerret/ferret/tree/6d933b9d9e317ec254e50341006ac656678b4f6b/docs/maintainers/architecture/own-x1) |
| Astra OWN.X1-A.1 | [`a85c9530`](https://github.com/MontFerret/ferret/tree/a85c9530e2868ebe4bdf988d6c270102ad9e3a83/docs/maintainers/architecture/own-x1-a1) |
| Fable OWN.X1 | [`a2a0860c`](https://github.com/MontFerret/ferret/tree/a2a0860cea0aec1d92f0e7b704aba87663e0bdd6/docs/maintainers/architecture/own-x1) |
| OWN.X2 | [`281c49c9`](https://github.com/MontFerret/ferret/tree/281c49c996467968961f163693d415c55792fe04/docs/maintainers/architecture/own-x2) |
| 2.7i.3b | [`7c55ff6e`](https://github.com/MontFerret/ferret/tree/7c55ff6e88a837d1c81d235ecfb587c65c23dd71/docs/maintainers/architecture/resource-ownership-2.7i.3b) |

`pkg/runtime` and `pkg/sdk` are byte-identical between alpha.64 and the
baseline, so the baseline served as both the compatibility oracle and the
prototype target. The R3c inventory and the earlier counterexamples were
reused, not repeated.
