# How the failure population changed

The [input hashes](evidence/baseline/history.sha256) identify [X2i's raw tests and inventory](https://github.com/MontFerret/ferret/tree/ae9e710fedf25bc2de03c24b7aed71760312bb61/docs/maintainers/architecture/own-x2i/evidence/qualification). [Generation](evidence/baseline/generate.log) reproduced the [source digests](evidence/baseline/sources.txt) exactly. The fresh [G](evidence/baseline/G.jsonl.gz) and [MG](evidence/baseline/MG.jsonl.gz) suites each ran once. Both scripts exited zero and [recorded test exits of 1](evidence/baseline/status.log). The [focused comparison](evidence/baseline/focus-comparison.txt) matched 217 identities. The separate [wrapped-entry check](evidence/baseline/wrapper.log) passed missing, root and scoped cases. The full events preserve #1187's non-finite JSON assertions.

| Tree and selection | Identities | Pass | Fail | Skip | Failing top | Failing structural leaves |
|---|---:|---:|---:|---:|---:|---:|
| Historical B0 | 7,740 | 7,724 | 0 | 16 | 0 | 0 |
| Historical G and fresh G, each | 7,743 | 7,388 | 339 | 16 | 87 | 293 |
| Historical targeted MG | 133 | 132 | 0 | 1 | 0 | 0 |
| Fresh MG, full | 7,746 | 7,488 | 242 | 16 | 71 | 203 |

[The join](evidence/baseline/join.log) checks all six historical columns of the [seed](seed.tsv), including 339 failures and two unreached REVERSE descendants. All historical G terminals and normalized failing outputs matched. The partition is 48 top leaves, 39 other top tests, 245 child leaves and 7 other children. Top and leaf totals overlap. Historical targeted MG ran seven packages. All 133 identities retain their terminal outcomes in full MG.

## What the targeted run missed

Full MG recovered **111** failed identities (101 leaves, ten other top tests), retained 228 failures (202 same normalized output, 26 changed), introduced **14** pass-to-fail transitions (11 leaves and three propagated parents), reached three new passes, lost zero identities and preserved all 16 skips. Thus 339 − 111 + 14 = 242 failures. Both REVERSE children ran and passed. The third new pass is TestJSONCancellationAfterOpen.

The original 100 targeted recoveries held. Of 50 provisionally pending producer leaves, one more passed. The [17-file fixture delta](evidence/baseline/migrated.patch.gz) already registers the discarded closer in TestFailedRunClosesDiscardedDeferredClosers at the MAKE callback. The remaining 49 include 26 scans now reporting missing authority in place of missed settlement or lost errors. All 53 changed-rule and 90 outside-route leaves still fail. These are historical labels. An unchanged failure alone does not verify the proposed cause.

The [changes](evidence/baseline/join/changes.tsv) expose three shared-fixture problems. The converted SDK iterator now needs a private grant, but TestDecodeErrorMetadata still calls DecodeValue on a bare context. Its error path moves from `$[0]` to `$` before the intended source fault. Five REVERSE context-state and three layered host-operation cases use an acquiring destination without corresponding authority or retain old cancellation expectations. Two fast-path checks now observe two Done calls each because the migrated measured/contains fixtures themselves compare both Done channels. This is observer work. No inference about additional evaluator polling follows.

## Counts and assertions are different questions

The [full outer join](evidence/baseline/join/universe.tsv.gz) uses package plus unmodified full test name. [Normalized failure text](evidence/baseline/join/failures.tsv.gz) strips frames and run noise and keeps non-frame output at every depth. A changed message is a signal to inspect, never automatic proof of a new underlying defect. Structural parents use slash prefixes for comparability. G has 38 propagated failures without direct output and seven own assertions with no failed descendant. Six of those are merge postconditions after successful reported children and one is REVERSE after None. The remaining apparent parent with its own output and a failing descendant is a naming collision. In `pkg/engine/output_iterator_cancellation_test.go` the source calls `t.Run` twice with sibling names `owned iterator` and `owned iterator/failure`. Both fail their own physical assertion. Preserve the inherited structural total while counting both assertions. See the [case rows](evidence/baseline/join/cases.tsv). Unverified causes remain explicit until a witness establishes them.
