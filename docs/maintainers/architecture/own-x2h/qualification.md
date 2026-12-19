# Behavioral qualification

[Commands](qualify.sh) · [Outcomes](evidence/qualification/qualify.txt) · [Package and inventory checks](evidence/qualification/packages.txt) · [Compiled targets](evidence/qualification/compile.txt)

The paired exports use the same Go 1.27.4 environment. The X2f scripts select the candidate as X and its migrated copy as M through a view. [G logs](evidence/qualification/G) and [H logs](evidence/qualification/H) retain those filenames. No inherited or migrated test body changed.

| Selection per arm | Packages | Top-level pass / fail / skip | Leaf pass / fail / skip | Comparison |
|---|---:|---:|---:|---|
| Focused | 3 | 67 / 0 / 0 | 196 / 0 / 0 | [217 identical cases](evidence/qualification/compare-focus.txt) |
| Broader | 8 | 870 / 87 / 1 | 6,886 / 293 / 16 | [7,743 identical cases](evidence/qualification/compare-X.txt) |
| Migrated | 7 | 19 / 0 / 0 | 122 / 0 / 1 | [133 identical cases](evidence/qualification/compare-M.txt) |

The broader Go test exit was 1 in both arms. Seven packages failed, with the engine session package passing. The migrated selection exited 0 in both. Package identities and statuses match. No incomplete or build failures occurred. X2g's comparator checked identities, outcomes and normalized failing leaf text, extended only for H and MH export paths. The rebuilt G matched the pinned [broader](evidence/qualification/drift-X.txt) and [migrated](evidence/qualification/drift-M.txt) logs. The local B0 comparison passed all eight packages. Both X2f inventories match the [pinned dispositions](https://github.com/MontFerret/ferret/blob/bf7fc3f25af78b77f440b6dac0f16007ea09a05f/docs/maintainers/architecture/own-x2f/evidence/regressions.tsv) byte for byte. None of the inherited failures were migrated.

## Focused behavior and races

The [G](evidence/qualification/G/qualification.txt) and [H](evidence/qualification/H/qualification.txt) focused runs include all inherited entry, destination, expiry, result, first-admission, resumed account, six alias, cancellation, retention and live-churn cases. The opening-failure and nested structural guard witnesses ran at None, Basic and Full. The [G](evidence/qualification/G/race.txt) and [H](evidence/qualification/H/race.txt) race runs each passed 195 top-level results (65 × 3), 645 results including subtests. Only LiveChurn and Retention were excluded there. Both ran normally. Each compatibility rerun passed four top-level tests.

The [additional test](testdata/entry_test.go) covers the risk of resolving structural enclosure before validating a wrapper. It observes a single authority read even on refusal with a valid enclosing scope, no accepted unmanaged entry, and correct Deadline, Done, Err and ordinary Value delegation through managed wrappers. It also checks the destination Open route. A separate test overlay leaves both trees unchanged. All three subcases passed on [G](evidence/qualification/G/witness.txt) and [H](evidence/qualification/H/witness.txt), also three times under the race detector on [G](evidence/qualification/G/witness-race.txt) and [H](evidence/qualification/H/witness-race.txt).

## Surface, allocations and static checks

- The compiled [G](evidence/qualification/G/api.txt) and [H](evidence/qualification/H/api.txt) exports have 1,759 entries each with SHA-256 `cabf2bc3e448638786cf39debe2e896150050d790c1af6a0b1f3630052eaae12`. X2f's checker includes aliases, public fields and both method sets across eight package selections. Its external examples and cooperation catalog passed. The only alpha.64 removals are `Result.AdoptValue`, `Result.AdoptCloser` and `Materialized[T].Closers`.
- The serial [G](evidence/qualification/G/probe.txt) and [H](evidence/qualification/H/probe.txt) probes match on every physical and ownership counter. Root and Boundary are 48 bytes each, traversal 96, result 48 and guard 40. The instrumented audits use separate binaries and their clocks and bytes are excluded. Each [non-audit preflight](evidence/build.txt) used the same executable as the campaign for that arm. The 1,000-iteration allocation checks confirm equal nested storage even though NH's two-iteration smoke reported 6,168 B/op versus 6,128 in NG. All final nested observations are 6,128 B/op and 43 allocations.
- The research module and its generated tools passed [tests](evidence/qualification/checks.txt) and vet. Generated vet returned 1 for [G](evidence/qualification/G/vet.txt) and [H](evidence/qualification/H/vet.txt). Both complete outputs equal the four inherited VM debugger copylock findings. There were no new diagnostics.
- [Compilation](compile.sh) passed for both exports under native Go 1.26.0 with CGO enabled and Go 1.27.4 targeting Linux/386 with CGO disabled. Each built all production packages under pkg and compiled seven package test binaries. Linux/386 also passed six-package vet. No minimum-version or 386 test execution is claimed. No emulation, mutation or large fuzz campaign was run. The inherited race window without a deterministic witness remains. No production or downstream qualification is implied.
