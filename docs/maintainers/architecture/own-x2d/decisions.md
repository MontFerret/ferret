# Proposed amendments to OWN.X2

The [decision register](https://github.com/MontFerret/ferret/blob/281c49c996467968961f163693d415c55792fe04/docs/maintainers/architecture/own-x2/decisions.md) remains the historical reference. These are findings for maintainer review. None authorize a release, reconstruction or OWN.X3.

| Topic | Proposed disposition | Evidence or decision still needed |
| --- | --- | --- |
| X2.1 Product | Keep automatic FQL cleanup, borrowing, detached raw lifetimes and ordinary authoring. | Explicit producer migration is essential. Implicit discovery tests genuinely fail. |
| X2.2 Registration and authority | Use standard Go context and one execution-wide publication authority. Drop per-callback attribution and additional typed producer interfaces for cooperating code. | D1–D2 admit a context retained between live callbacks. Accept this and the change in wrapper identity explicitly before adoption. |
| X2.3 Admission | Require pre-open reservation, commit recheck including ancestor cancellation and policy inherited through conversion. No fallback standalone owner. | D6 leaves limits, defaults and policy configuration open. The laboratory limit 256 is arbitrary. |
| X2.4 Rights | Use an explicit action, one canonical claim, checked transfer and publication. Require structured worker completion or independent provider leases. | D4 requires terminal barriers, including rollback. Providers still own their sharing and revocation contract. Confirm blocking and reentrancy policy. |
| X2.5 Traversal | D3 and D5 require exact guards, opt-in fresh registration, stable rows and unpublished destination rollback. | **Open blocker.** A retained identity valid through lazy reads and isolated from unrelated work has a recurring cost even for empty operations. No region capture or automatic close of loans. |
| X2.6 Results | Replace exactly the three authorized ownership entry points with checked admission. Preserve one-shot value-only and context-based conversions. | Review [migration](contract.md#raw-result-migration), error names, alias exposure, exclusivity, result serialization and release versioning. No permanent adapters. |
| X2.7 Faults and debugger | Require independent release attempts, correct guard unwind and preserved primary failures. | A debugger has a separate entry path. Remaining debug, stream, custom codec and service ordering cases are unqualified. |
| X2.8 Reporting | Keep returned errors visible, including rollback errors. | Late-worker error delivery, panic logging, delayed cleanup errors and diagnostic bounds need an explicit decision. |
| X2.9 Cutover | Reject this implementation as a cutover basis under the current performance rule. | No recurring overhead exception was approved. Fixed setup and recurring costs must be judged independently. |

## What the evidence rules out

A consumer given only `Iterate(ctx)` cannot distinguish a borrowed closable self-iterator from a fresh obligation by inspecting the return. The same alias can be a loan, an independent checkout, or a wrapper for a duty already registered elsewhere. This is a producer contract issue. The competing exact guards demonstrate that the released signatures suffice when producers cooperate.

The remaining narrow decision is whether to pay for a fresh, expiring private identity at each potentially acquiring operation, or require evidence for a cheaper exact implementation before continuing. The current measurements establish a cost for the tested representations. They do not prove a theoretical lower bound. Debugger entry, stream migration, arbitrary bytecode exits and reporting are separate implementation gaps. Closing them would not remove that measured cost.
