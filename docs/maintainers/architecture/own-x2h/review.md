# Independent review and disposition

One independent reviewer worked in two passes under [REVIEW.md at main 6c656a22056df37da4103596ba31510b4801c0f6](https://github.com/MontFerret/ferret/blob/6c656a22056df37da4103596ba31510b4801c0f6/REVIEW.md). The candidate was the uncommitted OWN.X2h directory on that base and the [generated G and H trees](evidence/sources.txt), identified by SHA-256 and the [implementation diff](evidence/code/implementation.diff). The reviewer was inactive during sampling, ran no workloads and made no edits.

## Before timing

The reviewer compared the full generated and control diffs, entry and forwarding behavior, cleanup and acquisition paths, compiler diagnostics and live disassembly. No material runtime defect was found. Both lost call sites in the VM were gone and the provider read remained. The helper still allocates. The reviewer checked the incoming-context refusal, structural ancestry, guard ordering, probe anchors and new witness. Optional symbol inspection via nm was unavailable to the reviewer. Objdump supplied the actual call-site evidence.

- The review identified a possible blind spot in comparing only copylock lines against the pinned vet file. The final script compares **complete** logs against the pin. Those comparisons and the full G/H counter diff passed.
- The generated analyzer's historical test uses Git from outside a checkout. The replay now supplies the detached reference Git directory for that test. Generated tools tests and vet passed.
- Author inspection found the copier initially dropped the executable bit on an unrelated publication script in the disposable copies. The copier now preserves source modes, with a regression test. Fresh generation reproduced all content digests and tools. The corrected G/H diff contains only the two intended Go changes. The final builds reproduced the screened entry binaries exactly. No runtime source or test selection changed.

## After timing

The same reviewer independently recomputed the 196 campaign summaries from 1,456 samples and 48 screen summaries from 384 samples. The reviewer checked order, hashes, all 29 decision and performance table rows, lazy scan extrema and the paired 120-read spans. The compressed qualification streams agreed on 217 focused, 7,743 broader and 133 migrated cases including normalized failing leaf causes. Both complete vet logs matched the pin.

A draft sentence incorrectly separated the non-audit preflight executable from the measured one. The build hashes show the same executable for each. Only instrumented audits and diagnostic builds are separate. The qualification report also distinguishes native CGO-enabled compilation from CGO-disabled Linux/386. Both corrections were reviewed and affect reporting only.

No material correctness or evidence finding remains. The reviewer supported retaining G and omitting a follow-up. The large lazy128 slowdown remains a maintainer-review item with unresolved cause. Scope, placement and sampling limits are detailed in the [performance report](performance.md).
