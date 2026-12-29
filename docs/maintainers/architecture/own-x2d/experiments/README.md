# OWN.X2d experiments

Everything here is research code in a nested Go module. The root module's
`./...` does not see it, and no production source is changed. Each
experimental build is a disposable tree exported from the baseline
`e11ab2346763e0e873b0bea35af2b45122571aee` with one cumulative patch applied.

## Layout

| Path | Content |
| --- | --- |
| `own/` | The protocol, standard library only, with its lifecycle, barrier, retention and micro-benchmark tests. The driver copies the non-test sources to `pkg/own` of every managed tree |
| `patches/` | `b1.patch` to `b4.patch`, each cumulative against the baseline |
| `fixture/` | Host providers with non-idempotent release witnesses and an ordered event log |
| `extmod/` | A stand-in third-party module with its own capability interfaces |
| `harness/` | Compile and run FQL at a chosen optimizer level |
| `qual/` | VM-level qualification scenarios |
| `bench/` | Workload families, acquisition densities and the ownership-work counters |
| `cmd/x2d/` | The driver |
| `evidence/` | Output of the driver, as committed |
| `MANIFEST.md` | Per-build test status, expected failures and unmigrated producers |

## Builds

| Build | Patch | Tags | Content |
| --- | --- | --- | --- |
| B0 | none | none | Unmodified baseline |
| B1 | `b1.patch` | `ownx2d_managed` | Execution authority begun in `vm.Run`, result handoff, additive SDK helpers |
| B2 | `b2.patch` | `ownx2d_managed` | B1 and exact private scopes in the VM, runtime helpers, SDK decode and three stdlib constructions. Legacy tracker and closer inference still present |
| B3 | `b3.patch` | `ownx2d_stripped` | Baseline with the legacy tracker removed and nothing else. Removing the tracker's register-write discipline turns the guarded register writes of the dispatch loop into plain assignments, which is part of what B3 measures |
| B4 | `b4.patch` | both | B2 and B3, closer inference removed on the migrated paths, traversal guards for non-local exits |

`ownx2d_managed` compiles the fixtures and tests that call the SDK helpers.
`ownx2d_stripped` compiles out white-box tests of tracker types that no longer
exist. `MANIFEST.md` lists them by name as not run. No test was deleted.

`OWNX2D_SCOPE` selects the scope representation at run time in B2 and B4:
`s3` (default, the candidate), `s2`, `s1`, `s0` or `off`. See
[scopes](../scopes.md).

## Reproduce

Requirements: Go 1.26 or later, `git`, `tar`, and optionally `benchstat`. Run
from this directory. The driver needs the pinned revisions in the local
repository.

```bash
go run ./cmd/x2d all
```

Single steps, in the order `all` runs them:

| Step | Does | Writes |
| --- | --- | --- |
| `tree` | Exports the baseline per build, applies the patch, installs `pkg/own`, builds | `evidence/trees.txt` |
| `api` | Compares `go doc -all` of `pkg/runtime`, `pkg/sdk`, `pkg/vm` between alpha.64 and the builds, and lists the new `pkg/own` | `evidence/apidiff.txt` |
| `test` | Protocol tests and, per managed build, the qualification scenarios, under the race detector. On B4 also in the scope modes `s2`, `s1`, `s0` and `off` | `evidence/own-tests.txt`, `evidence/qual-b*.txt`, `evidence/tests-summary.txt` |
| `retain` | Retention, churn and representation probes | `evidence/retention.txt` |
| `counters` | Ownership lookups and lock acquisitions per execution on the instrumented candidate | `evidence/counters.txt` |
| `regress` | The baseline's own test suite on every build, with the build's tags | `evidence/regress-b*.txt`, `evidence/regress-summary.txt` |
| `bench` | One prebuilt binary per build, interleaved fresh-process rounds. B2 and B4 also in the scope modes `s0`, `s1` and `s2` on the traversal and acquisition workloads | `evidence/bench/raw/*.txt` |
| `summarize` | Medians and fastest rounds, pairwise comparisons, `benchstat` | `evidence/bench/medians.tsv`, `compare-*.tsv`, `benchstat-*.txt`, `environment.txt` |
| `profile` | CPU profiles of ordinary dispatch on B0 and B4, ownership frames listed | `evidence/profile.txt` |

Flags: `-work DIR` for the disposable trees and binaries, `-rounds N`
(default 16), `-benchtime D` (default 150ms), `-cpu N` (default 2).

Only B4 is expected to pass `test`. B1 and B2 are diagnostic controls and fail
the scenarios that need the mechanism they lack. B4 with `OWNX2D_SCOPE=off` is
the negative control and must fail.

## Measurement method

Every configuration runs as a fresh process once per round. The order of the
configurations rotates by one each round and is reversed on odd rounds. B0
appears twice, as `b0` and `b0x`, from the same binary. The difference between
the two is the noise floor of the comparison.

`medians.tsv` has the median, the fastest and the slowest round of every
benchmark and configuration. Each `compare-*.tsv` gives a pair of builds on
both the median and the fastest round. Other work on the machine can only
slow a sample down, so the fastest round is the steadier estimator when the
machine is not idle, and it is the one the documents report for the committed
campaign. `raw/load.txt` records the machine's load average after each
round.

The micro-benchmarks of `own/` run in the same rounds at `GOMAXPROCS` 1 and 2,
because the two OWN.X2c reports used different settings.

Results are from one machine, Darwin on arm64. There is no hosted campaign, by
scope.
