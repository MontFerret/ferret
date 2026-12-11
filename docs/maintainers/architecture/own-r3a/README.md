# OWN.R3a · Host interaction and resource acquisition

## Does Ferret need to pass ownership authority into every host function invocation at all?

**No for the behaviors demonstrated here.** A host function can return an ordinary value or request an operation. In the latter case the dispatcher reserves capacity, runs a private factory and accepts its fresh obligation before giving extension code the usable value. In a real protected FQL call, that code stored the value in an opaque Go object and then failed. A second call read the stored handle and the disposer closed it exactly once. Two scalar results held across VM reuse each admitted their first factory during detached conversion, enforced their inherited limit and remained independently disposable after encoder error or panic. Neither initiating callback needed admission authority. [Executable witnesses](testdata/cases.txt) · [Probe outcomes](evidence/probes.txt)

The other finalist binds a resource-producing service once per execution. An ordinary function receives arguments and a Go context. A conditional producer calls a method on its bound service and can keep writing ordinary sequential Go. **This moves authority into the service reference.** Retaining it lets callback A open during B, even after A returns. The prototype rejected it after handoff and after VM reuse. A retained request descriptor in the command design cannot itself spend the runtime's budget. Its provider can still do anything allowed to trusted Go code. [Models and counterexamples](models.md) · [Behavioral matrix](behavior.md)

On one Apple M2 Max, five interleaved local samples of a complete 128-call scalar query gave these medians. The same allocation counts for command and service held at eight calls. Exact expiry used 21 allocations at eight calls and 261 at 128. Each result was checked and disposed inside the benchmark. [Experiment design, costs and limits](performance.md)

| Dispatch | ns/query | B/query | allocs/query |
| --- | ---: | ---: | ---: |
| Historical Go context | 3,492 | 88 | 2 |
| Integration, rejecting context | 3,801 | 104 | 3 |
| Staged exact callback authority | 20,198 | 9,442 | 261 |
| Execution-bound service | 5,215 | 336 | 9 |
| Returned command | 3,870 | 104 | 2 |

## Recommendation for OWN.R4

**Revise D1 to govern the thing that can spend.** Admission must end at the lifetime of an explicitly owned execution, result operation or provider operation. Closing, handing off or reusing the holder must never let a stale reference acquire against a new owner. Run ordinary callbacks without issuing a credential. Keep an exact operation permit where outstanding work must lose admission on operation exit. Go cancellation, deadlines and callback return remain distinct events.

Carry **returned commands and execution-bound services** to the decision. Prefer commands for constructors that can describe the work before opening and finish after acceptance. Their fixed scalar allocation count was independent of callback count in this dispatch slice. Prefer services if extensions must make several dependent acquisitions interleaved with arbitrary Go control flow and maintainers accept same-execution reuse. Select one uniform extension ABI. Adopting two registration categories would defeat the exercise. If exact stale-A rejection and arbitrary imperative Go are both indispensable, retain the R3 model and accept or separately qualify its measured ordinary-path cost. These experiments establish existence for the sampled behaviors. They do not prove a universal ABI winner.

| R3 decision | Proposed amendment or retained rule | Decision witness |
| --- | --- | --- |
| D1 | Retire universal issue/expire. Choose whether a trusted retained service may spend within its original execution, including a paused execution. A plain context confers no Ferret admission. | A uses its old service during B. A has only an inert request in the command model. Independent async work needs its own owner. |
| D2 | Let a producer declare a fresh **factory** as well as an existing grant. The dispatcher or bound service accepts before any escaping publication. | Identity and constructor can return identical Go shapes. An already-open handoff can reject, but cannot promise pre-open rejection. |
| D3 and D4 | Bind fresh cursor, destination and subscription helpers to an explicit operation and original account. Carry the positive finite budget across detachment. | A capacity-one private cursor blocks a second factory, then releases the slot. A running rollback retains its charge. |
| D7 and D8 | Give detached conversion a fresh operation on the result account. A result can outlive the VM and another result. Never look up the current VM owner during conversion. | An encoder fails after a successful open. Its local operation loses admission and the accepted handle closes with the raw result. |
| D5, D6, D9 and D10 | Retain R3 outcome precedence, provider leases and operation-local diagnostic attribution. A retained service is not a late reporter. | Independent provider leases settle in either owner's lifetime. A private close failure is reported once to its designated operation. |

The shortlist can eliminate callback identity, scalar-path synchronization, per-call revocation and ownership lookup through context. It still needs reservation/start/rollback, canonical release rights, private scopes, handoff and coordinated public disposal. Retain the R3 analysis of scalar results keeping discarded resources, finite admission, and loan protection where a concurrent close can invalidate use. A numeric production budget and a production transition remain separate decisions. [R3 decision register](../own-r3/decisions.md) · [Requirements and provenance](requirements.md)

**Decision still needed.** Would a maintainer support retained same-run service calls, and can real multi-stage producers be expressed at acceptable cost without that right? Inspect the SQLite transaction and private traversal migrations before choosing. Recorded measurements cover fixed-one and five-argument dispatch, one compiler mode for the timed queries and a narrow provider. Registry-wide lazy binding, independent worker diagnostics, a full real codec conversion, multi-stage command ergonomics and downstream source compatibility still need evidence. [API sketches and migration](migration.md) · [Reproduction](reproduce.md)

This is research at `808b4cf89263a925f2d7cfb78b2cf9617487c579` over integration `7ddea06439c4110e5ae54be0cfb09849d267fc7b`. The shipped VM uses legacy ownership. The integrated managed owner supplies the reservation and settlement controls for the prototypes. All alternate dispatch code is loaded only with a Go test overlay. A closable borrowed identity still closed once under both overlays because legacy result discovery remains active. Public Go and FQL behavior continue to follow the integration contract. [OWN.R3](../own-r3/README.md) · [Integration contract](../resource-ownership.md)
