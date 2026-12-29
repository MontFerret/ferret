# OWN.X2g review

The branch base and review policy are main
`6c656a22056df37da4103596ba31510b4801c0f6`.
The reference implementation is X2f
`bf7fc3f25af78b77f440b6dac0f16007ea09a05f`.
The independent reviewer examined the 104-file staged candidate. From the
repository root, `git ls-files --stage -- docs/maintainers/architecture/own-x2g | sha256sum`
then yielded `68fbe748707c8009657c5b463ab9e576b8f1f49361c6128c0ca226942f5ce7b1`.
See [reviewed inputs](evidence/inputs-pre-review.txt),
[final inputs](evidence/inputs.txt) and [unchanged generated hashes](evidence/sources.txt).

## Findings

One independent review after timing found no material defect. It checked
the complete staged changes, generated stage and ablation differences,
atomic admission against seal, pending publication and settlement, resumed
accounts, result custody, expiry, guard cleanup, provider calls, escape
and retention, inherited assertions, diagnostics and performance attribution.
The reviewer confirmed the 16-byte reduction and the limitation imposed by
the borrowed control. This review did not resolve that control slowdown.

Two minor documentation findings were corrected. The replay now installs
the G screen fixtures after the 386 compile to match the package list in
the logs. The control analysis explicitly covers every standalone COUNT
arm. Author cleanup also adjusted spacing in the generator and probe and
simplified the diagnostic decoder's control flow and summary printer.
The generated trees, benchmark sources, fixtures and test assertions are
unchanged. No timing or behavior evidence was invalidated.

## Verification record

The author checked the complete diff under [REVIEW.md](../../../../REVIEW.md),
including the X → R → G generated changes, the two controls, the migrated
view and the source and binary identities. A fresh generation reproduced
all seven export hashes. After cleanup each derived export was regenerated
and compared byte for byte with its clean reconstruction. Source and
assertion changes are confined to the research module and disposable
exports. No public website changes are needed.

The [replay](replay.md) gives the actual module, compatibility, test,
benchmark and follow-up commands. [Qualification](qualification.md) records
the failed broader suites, existing vet diagnostics and 386 execution limit.
The reviewer independently passed the following checks using the same
environment and the archived JSON and timing inputs.

- Staged whitespace, input and seven-tree hashes, fixture comparisons,
  executable digests, gzip integrity, module tests and compiled API comparison.
- Replayed both analyzer tables and both regression comparisons exactly.
- In G, ran the full focused selection normally and the transition selection
  under race using the test-only overlay. No reviewer timing competed with
  the paired campaign.

```bash
git diff --cached --check
sha256sum -c evidence/inputs.txt
find evidence -name '*.gz' -exec gzip -t {} +
go test -count=1 ./...
go run ./bench "$w" analyze < evidence/samples.txt | diff -u evidence/summary.tsv -
go run ./bench "$w" analyze < evidence/focus.txt | diff -u evidence/focus.tsv -
go run ./cmd/delta evidence/X/evidence/X.jsonl.gz evidence/G/evidence/G.jsonl.gz | diff -u evidence/delta.txt -
go run ./cmd/delta evidence/X/evidence/M.jsonl.gz evidence/G/evidence/M.jsonl.gz | diff -u evidence/migrated-delta.txt -
(cd "$w/G"
 go test -count=1 -timeout=120s ./pkg/internal/lifetime ./pkg/review ./pkg/xqualification
 go test -overlay="$t/G.overlay" -race -count=1 -run '^(TestFirstRootSeal|TestTransferDuringDetach|TestEmptyAuthorityReuse|TestDetachedPublication)$' ./pkg/internal/lifetime ./pkg/xqualification)
```

As an author [negative check](evidence/delta-negative.txt), changing four
physical-close diagnostics without changing any case status produced four
differences and exit 1. The final decoder produced the same result. The
declared G and X runs themselves have zero differences.

```bash
gzip -dc evidence/G/evidence/G.jsonl.gz | sed 's/closed 0 times, want 1/closed 2 times, want 1/' > "$t/different-cause.jsonl"
go run ./cmd/delta evidence/X/evidence/X.jsonl.gz "$t/different-cause.jsonl"
```
