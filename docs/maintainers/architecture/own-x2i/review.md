# Review record

## Pass 1 · before freeze

One independent reviewer checked `fd41891cc0c78733736f70bc1b69820b8e2137e3` against main `6c656a22056df37da4103596ba31510b4801c0f6` and its [review policy](https://github.com/MontFerret/ferret/blob/6c656a22056df37da4103596ba31510b4801c0f6/REVIEW.md) (blob `ea55dfae6dd7a99662b1492e4506011eafb567c2`). The reviewer approved confirmation with two minor documentation findings and no material finding.

- P3-1. The cursor benchmark creates a standalone root before the loop. Account and first-node allocation happen at the first timed admission. Corrected [the explanation](design.md) after checking `sdk.Standalone`, `Root.ledger` and the inherited benchmark.
- P3-2. The analyzer checks round and arm order. Within a process, each required row must occur exactly once in any order. Corrected [the measurement description](workloads.md) against `parse`.

Both clarifications leave the corpus, code, observations and thresholds unchanged. The single charged witness repair predates this review. The reviewer verified its scope and trial 1's 64 B rejection, traced the generated diff through admission, callbacks, joining drains, unlink, reuse, expiry and handoff, checked fixture parity and confirmed that the spare remains empty and account-local.

Read-only checks included `git diff --check`, `diff -ur`, `diff -qr`, `cmp`, `shasum -a 256` and `gzip -dc` with JSON and normalized failure comparisons. All six tree hashes, 26 manifest entries, the wrapper and screen binary hashes agreed. The reviewer verified focused and race evidence, the broad and migrated cases including historical G, and the retained vet failures. Independent recomputation matched every summary field for 864 survey and 288 screen observations. No additional tests or timing runs were performed by the reviewer.
