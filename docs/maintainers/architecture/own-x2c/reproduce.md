# Reproduction

## Environment of the recorded run

| Item | Value |
| --- | --- |
| Machine | Apple M2 Max, 12 cores, Darwin/arm64 |
| Go | go1.27.4 darwin/arm64, `GOTOOLCHAIN=local`, `GOWORK=off` |
| Benchmarks | `GOMAXPROCS=2 GOGC=100`, `-benchtime 150ms -cpu 2 -count 1` |
| Baseline | `e11ab2346763e0e873b0bea35af2b45122571aee` |
| Contemporary main | `6c656a22056df37da4103596ba31510b4801c0f6` |

One local cohort. No hosted campaign was run, and ratios here are not to be
combined with earlier studies.

## Commands

From `docs/maintainers/architecture/own-x2c/experiments`, in a full clone that
contains the baseline revision:

```bash
GOWORK=off go run ./cmd/ownx2c all
```

Steps can be run one at a time with a fixed scratch directory, which must be
outside any git repository:

```bash
GOWORK=off go run ./cmd/ownx2c -work /tmp/ownx2c setup
```

```bash
GOWORK=off go run ./cmd/ownx2c -work /tmp/ownx2c test
```

```bash
GOWORK=off go run ./cmd/ownx2c -work /tmp/ownx2c apidiff
```

```bash
GOWORK=off go run ./cmd/ownx2c -work /tmp/ownx2c regress
```

```bash
GOWORK=off go run ./cmd/ownx2c -work /tmp/ownx2c retention
```

```bash
GOWORK=off go run ./cmd/ownx2c -work /tmp/ownx2c bench
```

```bash
GOWORK=off go run ./cmd/ownx2c -work /tmp/ownx2c -label engine -filter Engine bench
```

The unmodified-baseline tier needs no driver:

```bash
GOWORK=off go test -race -count=1 ./...
```

## What each step does

| Step | Action | Output |
| --- | --- | --- |
| `setup` | `git archive` of the baseline into `base/` and `patched/`, `git apply` of `patches/baseline.patch`, copy of `own/*.go` to `patched/pkg/own`, and a module file that replaces the Ferret module with the patched export. | Scratch only |
| `test` | The module's tests on the pinned baseline, and `tier2` on the patched export with `OWNX2C_TRAVERSAL=b2`, `b1` and `b1e`. All with `-race`. | `evidence/tests.txt` |
| `apidiff` | `go doc -all` of `pkg/runtime` and `pkg/sdk` before and after the patch. Fails if any released line disappears. | `evidence/apidiff.txt` |
| `regress` | The baseline's own suites on both exports. Failures are recorded, not hidden. | `evidence/regress.txt` |
| `retention` | Five fresh processes per mode, two forced collections, live-heap growth per retained object. | `evidence/retention.txt` |
| `bench` | One prebuilt test binary per build, a fresh process per sample, 16 rounds with rotation and reversal over five cohorts: `base`, `base-dup` (noise floor, whole programs only), `patched-b2`, `patched-b1`, `patched-b1e`. `-from` and `-until` run the rounds in parts and append to the recorded samples. `all` then repeats the run for the engine-path benchmarks, which is `-label engine -filter Engine bench` as a single step. | `evidence/bench-*.txt`, `bench-medians.txt`, `benchstat-*.txt`, `bench-engine-*.txt` |

`benchstat` output is written when the tool is on `PATH`. The median table does
not need it.

## Checks on the committed files

Run from `experiments/`:

```bash
shasum -a 256 patches/baseline.patch evidence/*.txt
```

The digests of the recorded run are in
[`experiments/evidence/SHA256SUMS`](experiments/evidence/SHA256SUMS).
