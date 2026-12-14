# Behavior and compatibility

[OWN.X2f's observation map](https://github.com/MontFerret/ferret/blob/bf7fc3f25af78b77f440b6dac0f16007ea09a05f/docs/maintainers/architecture/own-x2f/qualification.md)
defines the inherited assertions. No existing test or fixture was rewritten.
The baseline and both stages used the same three-package selection.

| Arm | Normal top-level / all pass events | Race top-level / all pass events over three runs |
| --- | ---: | ---: |
| [X](evidence/X/evidence/qualification.txt) | 46 / 184 | [132 / 546](evidence/X/evidence/race.txt) |
| [R](evidence/R/evidence/qualification.txt) | 49 / 197 | [141 / 585](evidence/R/evidence/race.txt) |
| [G](evidence/G/evidence/qualification.txt) | 49 / 197 | [141 / 585](evidence/G/evidence/race.txt) |

All six transparent alias cases, twelve review cases, final-append cancellation
and control, first-conversion custody and terminal-before-completion fixes
passed. This includes structural VM execution at None, Basic and Full, both
materialization orders, the native bypass and wrapper checks and the acquired
and borrowed engine JSON cases. The race filter omits LiveChurn and Retention.
Both ran normally. The separate retained VM guard case also ran under race.
[Compatibility rerun](evidence/G/evidence/compat.txt) covers the JSON and
value-materialization diagnostics.

## New transition coverage

- [First root admission](testdata/overlay/pkg/internal/lifetime/first_test.go)
  parks a provider request before charging. Stop wins with zero factory
  starts or with the original grant still releasable. In the opposite order
  the admitted factory and then its rollback block both terminal routes.
  Channel barriers and synctest observe pending capacity and physical
  liveness independently. The accepted transfer remains protected through
  handoff and resumption without a new reservation. The tests round-trip
  the maximum int limit and check exactly one physical attempt.
- [Empty reuse and disposal](testdata/overlay/pkg/xqualification/empty_test.go)
  retain the root and a deliberately unended idle child through VM reuse.
  Neither can start work even while the next run has an active account.
  A blocked publication release holds the root or result disposer that
  detached it. Only this disposer receives the injected failure. The test
  leaves the later caller free to return before or after cleanup.

A [separate competition](testdata/competition_test.go) starts transfer and
direct Detach together without an earlier Stop. Each of 2,000 trials checks
the returned policy, the source's remaining rights and the physical count.
The [R](evidence/transfer-R.txt) and [G](evidence/transfer-G.txt) logs include
one ordinary run and three race runs. This test-only overlay is excluded
from the preceding totals and all benchmark builds.

## Regression delta

| Run | Top pass / fail / skip | Leaf pass / fail / skip |
| --- | ---: | ---: |
| [X](evidence/X/evidence/X.jsonl.gz) | 870 / 87 / 1 | 6,886 / 293 / 16 |
| [G](evidence/G/evidence/G.jsonl.gz) | 870 / 87 / 1 | 6,886 / 293 / 16 |
| [Migrated X](evidence/X/evidence/M.jsonl.gz) and [migrated G](evidence/G/evidence/M.jsonl.gz) | 19 / 0 / 0 | 122 / 0 / 1 |

Both broader selections exited 1. Across [7,751 package and test identities](evidence/delta.txt)
the statuses, observed parent relationships and failure and skip diagnostics
matched. The comparator ignores Go event framing and normalizes the one
absolute export prefix printed for the SDK decode source file. It preserves
source lines, messages and expected and actual results. See the
[original classifications](https://github.com/MontFerret/ferret/blob/bf7fc3f25af78b77f440b6dac0f16007ea09a05f/docs/maintainers/architecture/own-x2f/evidence/regressions.tsv)
for inherited migration and coverage gaps. The [140 migrated identities](evidence/migrated-delta.txt)
also match, including the inherited
`TestDecodeIteratorFailuresAndCancellation/collection_length_overflow` skip.
The migrated passes do not erase any broader failure.

## API and portability

The pinned checker names its test export X in both the
[reference](evidence/api-X.txt) and [candidate](evidence/api-G.txt) views.
Both have 1,759 identical sorted compiled entries, including aliases,
exported fields and value and pointer method sets. Alpha.64 and B0 each
have 1,733. The only removals remain Result.AdoptValue, Result.AdoptCloser
and Materialized[T].Closers. The 29 experimental additions and the unchanged
[author examples and obligations](https://github.com/MontFerret/ferret/blob/bf7fc3f25af78b77f440b6dac0f16007ea09a05f/docs/maintainers/architecture/own-x2f/authors.md)
still apply. Ordinary partner tests and the cooperating catalog passed.

- [Go 1.26.0](evidence/minimum.txt) passed the G focused suite and research
  module tests. The primary toolchain was Go 1.27.4.
- Linux/386 compilation passed for [X](evidence/386-X.txt) and
  [G](evidence/386-G.txt). The Make target uses an inert executor.
  Actual Linux/386 execution was unavailable on Darwin/arm64. No local
  qemu-i386 was available and the Docker daemon socket was absent.
- The nested module passed tests and vet. Generated package vet exited 1
  with the same four debugpoint copylock diagnostics on
  [X](evidence/vet-X.txt) and [G](evidence/vet-G.txt).
- No general production suite, additional host campaign, downstream
  migration or public documentation change is claimed. All candidate code
  lives in disposable exports.
