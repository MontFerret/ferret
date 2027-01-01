# OWN.X2i progress

All times are UTC on 2026-12-15. Original start 13:32:41, exploration ends 17:02:41, research ends 18:47:41, mandatory stop 19:32:41. The baseline and shortlist target is 15:02:41. Interruptions count.

The [host and input record](evidence/reference/host.txt) identifies main, review policy, G, X2f, X2h, the separate wrapper witness and the local kit. The external guard and its single ledger live beside the checkout in the sibling run directory. Read guard status, this file, UTC and existing evidence before resuming. Never reinitialize.

## Completed

| UTC | Event | Evidence |
|---|---|---|
| 13:37:49 | Guard initialized with original 13:32:41 start. Kit tests passed. | [Inputs](evidence/reference/host.txt) |
| 13:38 | X2g tooling tests and vet passed. Generation completed. Source inventory interrupted after G. | [Tests](evidence/reference/tools.txt), [generation](evidence/reference/generate.txt), [partial inventory](evidence/reference/interrupted.txt) |
| 13:43:12 | Reserved retry 1 of 2 for reference-freeze. All 11 saved lines matched before recovery. The complete source manifest matches the pinned X2g inventory byte for byte. | [Manifest](evidence/reference/sources.txt) |
| 13:43:21 | 67 focused G tests passed. Root and scope are 48 B each. The separate X2h wrapper overlay passed all three cases. | [Focused events](evidence/reference/focus.jsonl.gz), [wrapper](evidence/reference/witness.txt) |

## Survey

- 13:49:49. [Build and audits](evidence/survey/build.txt) passed for G, NG and B0, including full G validation of the two reserved shapes. No harness correction used.
- 13:52. The [fixture and tool manifest](evidence/survey/freeze.txt) hashes to `679f16d505b22930931e6334e24b029f23d3d8e05d80490a91448a3096d7d807`. Research tests and vet passed. [Workloads and measurement boundaries](workloads.md) frozen before timing.

- 13:52:27. Reserved survey. At 13:53:06 all 864 observations completed within 38.79 s. [Survey analysis](survey.md) and separate 64-query memory diagnostics complete.

## Exploration

The [ranked cards and thresholds](proposals.md) were fixed after the survey and before any candidate probe. Only the three listed mechanisms are eligible, each once.

### Trial 1 · compact-direct-parent

Charged at 2026-12-15T13:58:38Z. Slot closes at 2026-12-15T14:38:38.957524Z. 0 consecutive misses. See the [frozen card](proposals.md) for the target, expected signal, falsifier and cost.

**miss** at 2026-12-15T14:01:41Z. The compact header measured 32 B, but the complete allocation when forwarding an ordinary wrapper measured 64 B against G's 48 B. The unchanged layout test saw only the smaller field. The additional full-object witness failed. The seven other targeted tests, including forwarding and structural nesting, passed. The footprint grew by 16 B on that route and introduced a forwarding case for embedded storage. No timing was eligible. [Patch](trials/1/trial.patch), [separate wrapper adapter](trials/1/wrapper.patch), [failed check](evidence/slot1/target.txt). No compile correction or repair.

### Trial 2 · single-spare-node

Charged at 2026-12-15T14:01:51Z. Slot closes at 2026-12-15T14:41:51.155744Z. One consecutive miss. A second closes exploration. See the [frozen card](proposals.md) for the target, expected signal, falsifier and cost.

At 14:03, charged the only pre-freeze repair for a concrete witness defect. The new witness shared one physical checker across three concurrent resources. That checker requires peak ≤ 1 and exactly one release per instance. Its observed peak of three was correct for the shared checker. Preserve the [original patch](trials/2/before-repair.patch) and [failure](evidence/slot2/before-repair.txt). Give each sibling its own checker without changing the trial implementation or any inherited assertion.

The [targeted checks](evidence/slot2/target.txt), [race witness](evidence/slot2/target-race.txt) and [audit builds](evidence/slot2/build.txt) passed. All 20 outputs and physical counts matched G. [Screen freeze](evidence/slot2/freeze.txt).

**decisive** at 2026-12-15T14:08:37Z. The only [screen](evidence/slot2/samples.txt) started at 14:04:21. [Paired results](evidence/slot2/summary.tsv) show 7,780 → 6,781 allocations on App/lazy1000 (−12.84%) and 6 → 5 on Cursor/lazy8 (−16.67%) in both invocations. The latter exceeded the neutral prediction because the inherited cursor fixture reuses one account across iterations. All six protected rows have paired p75 ≤ +0.85% in both comparisons. [Separate memory checks](evidence/slot2/memory.txt) show no material post-disposal increase. The added field, reuse rule and one empty retained node are the declared costs. No compile correction. The first decisive screen ends exploration. Proposal 3 remains unattempted.


## Qualification

Selected trial 2 at 2026-12-15T14:08:46Z, sole finalist C. [G-to-C patch](trials/2/trial.patch) SHA-256 `89e9b7eb28ec39a74f84c3171cde252d553c3b8299a3142b2fdbac7c843cff28`. No runner-up.

At 14:12:38, [qualification](qualification.md) and [design comparison](design.md) completed. C tree `ee521d64aea70dd5895bfa7d231c4730450cb5f1e26cbabca336fc6012ced04f`. Focus, race, overlay, export and compile checks passed. All 7,743 broader and 133 migrated identities, outcomes and normalized failure causes match. Both broad selections failed with 293 failed leaves. Full generated vet failed identically with 190 diagnostics. Nested tests and vet passed.

At 14:14:30, independent pass 1 started on `fd41891cc0c78733736f70bc1b69820b8e2137e3` against main. At 14:15:05, [fresh builds and untimed audits](evidence/confirmation/build.txt) completed. The frozen 26-file manifest still matches and all shared physical work agrees. The two held queries remain untimed. [Decision gates](confirmation.md).

At 14:18:12, [independent pass 1](review.md) cleared C for confirmation. Two wording clarifications made. No functional change. At 14:18:37, froze [identities, host, flags and rules](evidence/confirmation/freeze.txt). All 26 inputs match the original manifest. The selected G and C timing binaries match the screen byte for byte.


## Confirmation

Reserved at 2026-12-15T14:19:08Z on freeze commit `1766111ebb1a20a56cafcb55fa285ac46a74d0a4`. One campaign, 16 rounds, 150 ms.

At 14:28:11, [sole campaign](evidence/confirmation/samples.txt) completed in 542.81 s with 80 processes and all 2,928 observations. [Summary](evidence/confirmation/summary.tsv) reproduces from the stored stream. Both invocations saved 999 and 255 allocations per complete query respectively. App/native1000 and App/heldShort each crossed +3% p75 in one invocation. Two unresolved rows make a single decision-changing follow-up impossible. No follow-up authorized. All [measurement digests](evidence/confirmation/digests.txt) retained.

At 14:30:41 independent review pass 2 confirmed the arithmetic and the **INCONCLUSIVE** disposition. G remains the reference. At 2026-12-15T14:30:51Z the external guard sealed research for publication. No further testing of hypotheses or timing.

Final counts are one survey, one frozen shortlist of three, two attempts, one screen, zero consecutive misses at close, one finalist, one confirmation, zero follow-ups, one witness repair, zero compile or harness corrections, one infrastructure retry and both passes of one independent review. The original external ledger has never been restarted.

## Current checkpoint

**INCONCLUSIVE**. [Final results](results.md) and [independent review](review.md) establish the allocation savings and the two unresolved latency gates. Research is closed. The research-only commit is prepared for the draft against main. The publication receipt, including the three final head identities and one CI snapshot, belongs with the PR handoff because it depends on the commit itself.

Next action is draft publication and head verification, then stop.
