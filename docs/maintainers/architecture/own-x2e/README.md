# OWN.X2e — Producer-declared private lifetimes

**Reject the measured candidate.** An unrecognized host collection can avoid an empty consumer scope. The consumer cannot infer from the returned iterator alone whether it may end the operation. All six unchanged wrapper cases failed, including both first-read cases involving a loan. F-S3 passed all six.

One candidate was evaluated, with no architectural revision. We replayed the two [X2d studies](experiments/README.md#frozen-inputs) in separate trees and tested the original wrappers before changing the cooperation points. Only after the amended examples and focused lifecycle checks worked did we time the implementation. All changes here are isolated research. Production packages, defaults, public APIs, FQL and previous studies are unchanged.

## Decision record

| Question | Finding |
| --- | --- |
| Can a producer convey the right through an existing interface? | Yes, for a cooperating chain. Embed one pending offer. Receipt consumes it. A borrower must hide the offer and a forwarding wrapper must preserve it or reoffer it under rollback. These are **proposed contract amendments** requiring maintainer review. |
| Can unchanged wrappers compose? | No. An early borrower can silently take the only right, a later borrower can present a spent right, and an opaque wrapper can strand it until root disposal. The fresh and borrowed opaque returns have the same observable state. |
| Can it preserve the other guarantees? | The adapted six and all twelve #1198 cases passed, including child-first unwind and recovered initialization. The broader consumer suite still has 95 failing top-level tests and 390 failing leaves. This is a partial integration. |
| What does cooperation cost? | Against F-S3, host scanning, borrowed scanning and host construction saved 30.3%, 31.1% and 23.8% with 48 fewer bytes and one fewer allocation each. Native construction cost 53.6% more, a constant run 34.9% more and even an unopened declared cursor cost another 255 ns. There is no cost exception. |

The author must know which role each return plays, including through third-party wrappers. A missed annotation can invalidate a live loan or retain a scarce cursor until a later boundary. The savings on ordinary hosts do not justify that change in contract together with the measured fixed and private costs.

A corrected S3 comparison would keep consumer-owned intervals through opaque wrappers, compact context forwarding, lazy bookkeeping and a verified acquisition-free native path. It would have to install rollback before calling the producer, register child dependencies before any reservation and join them before releasing parents. It would also need canonical source grants, busy refusal or safe waiting, cancellation checks, designated backing publication, protection against retained copies and unified output and conversion custody. Each correction would need a new measurement of ordinary host costs. Neither [Astra #1197](https://github.com/MontFerret/ferret/pull/1197) nor [Fable #1198](https://github.com/MontFerret/ferret/pull/1198) is an accepted architecture. No second implementation or successor work was started.

## Evidence

* [Transition table, alias amendment and external author examples](contract.md)
* [Qualification, assertion changes, independent review and exclusions](qualification.md)
* [Paired cost comparison and diagnostic](performance.md)
* [Pinned inputs, commands and failure expectations](experiments/README.md)
* [Raw evidence](experiments/evidence) and [isolated generator](experiments/main.go)
