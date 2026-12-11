# OWN.R3c · Acquisition beyond native calls

**Keep the [R3b.1 native Outcome ABI](../own-r3b/return-abi.md). Amend the proposed execution protocol before OWN.R4.** An ordinary callback can return a synchronous operation when its own work needs admission. A VM member load, the next row of an iterator and a custom encoder can all bypass that callback. None of those callers gains an acquisition path merely by changing the native return type.

The deciding control holds the only slot in a returned operation and calls today's `runtime.OpenCursor` with the operation's plain Go context. The cursor factory **starts** on a standalone account. The same constructor through explicit scoped opening is refused before entry, then succeeds after private settlement. Both cursors close. Counting closes alone would have missed the budget violation. [TestR3cStandaloneControl](testdata/probes_test.txt) · [Run](evidence/probes.txt)

A different distinction matters in HTML. A real contrib CDP element fetched through `children` can still be encoded after its own `Close`. Closing the document manager invalidates it. That path can create remote references, yet the element supplies no independent release right. The test used scripted protocol replies. Browser reclamation, independent browser leases and bounded reference retention remain unqualified. [Driver analysis](html.md) · [Executable trace](evidence/html.txt)

## Proposed decision

1. Keep one callback family. Immediate values and borrowed arguments need no authority. Only an explicit return channel can request managed work.
2. Keep ordinary runtime methods for plain data, existing loans and provider-confined work. Offer narrow typed producer methods where the caller may incur an independent obligation. Route their deferred branch through the same synchronous operation runner. A producer without a compatible caller must decline before opening.
3. Let an explicitly owned provider manage subordinate references when it can bound and retire them. Use a separate charged lease, a valid lender agreement or detached data for independently retained results. A generation change can still invalidate a view.
4. Require every consumer, including nested helpers, to preserve those choices. Reserve each independent obligation before factory entry. Publish before exposing a view and settle private work on every exit. Keep the original execution or detached result account throughout.

| Evidence | What to review |
| --- | --- |
| [Capability inventory and acquisition matrix](inventory.md) · [Expanded method sets and calls](evidence/inventory.tsv) | 67 interfaces including constraints, 18 callback types, concrete dispatch sites and gaps |
| [HTML and CDP](html.md) | Property, index, CSS, XPath, iteration, invalidation, encoding and provider ownership |
| [Alternatives, composition and migration](protocol.md) · [Author code](testdata/author) | Four approaches, six callers, proposed API and paths that cannot silently fall back |
| [Behavior and costs](evidence.md) · [Reproduction and review](reproduce.md) | Assertions, limitations, three local timing campaigns, provenance and rerun commands |

## OWN.R4 handoff

This is an amendment to the [decision register](../own-r3/decisions.md) and the [R3b recommendation](../own-r3b/README.md). It preserves the earlier experiments and their review evidence. No change to the [current integration specification](../resource-ownership.md), Go exports, FQL semantics or production dispatch is implied.

| Decision | Proposed amendment or retained rule |
| --- | --- |
| D1 | Extend returned-operation entry to explicit capability results and terminal conversion. One dynamic operation can compose synchronous helpers. A separately invoked producer requires its own entry. No ordinary permit, context lookup or executable data. |
| D2, D6 | Declare independent obligations at their actual producer. Distinguish root, subordinate reference, loan, alias and independent lease. Document who can invalidate each, including already returned views. |
| D3, D4 | Preserve private rollback and pre-open charging. Split explicit standalone use from managed traversal. Require an internal provider bound for fan-out beneath one grant. Keep physical quotas and the numeric execution default separate. |
| D7, D8 | Keep complete handoff, including dependencies behind selected children and scalar results. Resolve conversion work against the inherited account inside the one-shot guard. Raw disposal survives conversion failure and VM reuse. |
| D5, D9, D10 | Retain outcome precedence, operation attribution and once-only secondary delivery. Rollback and release failure stay with the operation or disposal that actually owns them. |

**Decisions for maintainers.** Accept or reject the ordinary-method restriction, explicit standalone migration and same-operation composition rule together. Approve a provider domain only with a concrete invalidation, retention and cleanup contract. Decide which downstream interfaces require adapters after auditing their implementations. The measured prototype establishes feasibility for the exercised paths only.

**Before any activation.** Close the consumer gaps in the matrix, qualify real SDK registrations and wrappers, query modifiers and flattening, grouped waits, codecs and debugger completion. Remove legacy discovery coherently and rerun true closable-loan, overlap, cancellation and cleanup controls. Require provider-specific evidence for physical cleanup, early failure, late replies, bounded storage and lifetime across navigation. Recheck integrated performance against stock. The HTML indexing and exhaustion discrepancies need downstream disposition independently of ownership. This handoff starts no implementation phase.

Baseline [Ferret f25f1b98](https://github.com/MontFerret/ferret/commit/f25f1b9817b2fe55bee833133bb688dbf2e87be3) · [contrib cc618dbf](https://github.com/MontFerret/contrib/commit/cc618dbf9eadf7afb92bfeee35d382f75c923342) · [Draft PR #1189](https://github.com/MontFerret/ferret/pull/1189)
