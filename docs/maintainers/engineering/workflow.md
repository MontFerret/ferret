# Development Workflow

This guide maps the repository's build, generation, test, lint, and benchmark
entry points. It describes the current workflows; `go.mod`, `Makefile`, and the
GitHub Actions definitions remain authoritative when versions or commands
change.

For focused, pre-PR, and higher-risk checks, see the
[local verification tiers](verification.md).

## Authorities and prerequisites

* `go.mod` declares the minimum Go version and root module dependencies.
* `Makefile` defines local commands and pins the auxiliary Go tools used by its
  targets.
* `.github/workflows/build.yml` defines the main CI matrix and validation path.
* `.github/workflows/benchmark-nightly.yml` owns scheduled monitoring.
  `.github/workflows/benchmark.yml` owns on-demand diagnostics.
* `.github/workflows/codeql.yml` defines CodeQL setup and its generation path.

Go is required. Make is the preferred entry point for repository-composed
workflows. Lint and format targets require the versions of `staticcheck`,
`fieldalignment`, `goimports`, `benchstat`, and `revive` installed by
`make install-tools`.

Parser regeneration additionally requires Java and an `antlr` wrapper backed by
ANTLR 4.13.2, matching the generated file headers and CI setup. Consult the
workflow files rather than duplicating their installation scripts elsewhere.

The API reference and publisher tools are independent Go modules under
`tools/apiref` and `tools/apipublish`. Root targets that cover them use `go -C`
and their own module files. The root module and both tools require Go 1.26 or
later.

With the default `GOTOOLCHAIN=auto`, tool installation and commands in independent
modules can select a newer toolchain without changing the compiler selected
for root-module tests. `actions/setup-go@v6` sets `GOTOOLCHAIN=local`, so CI steps
that can require a newer tooling compiler explicitly set `GOTOOLCHAIN=auto`.

`make test-unit` and `make test-32bit` print the API-reference module path and
selected Go version before testing it. Static analysis binaries must be built
with a Go version that can type-check every analyzed module; the Static Analysis
CI job uses Go 1.26.

## Make targets

| Target | Purpose |
| --- | --- |
| `make build` | Run lint, generation/formatting, all tests, and compile the test CLI harness. |
| `make install-tools` | Install the exact auxiliary tool versions selected by the Makefile. |
| `make compile` | Build `test/cli.go` as `bin/ferret`; this is a repository test harness, not the separate MontFerret CLI product. |
| `make compile-32bit` | Cross-compile all root-module production and test packages for Linux/386 with CGO disabled; test binaries are not executed. |
| `make test` | Run unit/race, integration/race, and security suites. |
| `make test-32bit` | Run all root-module and independent API-tool-module tests on Linux/386 with CGO disabled and without the race detector. |
| `make test-unit` | Run race-enabled package, script, tool-module, compatibility, and root tests. |
| `make test-integration` | Run race-enabled tests under `test/integration`. |
| `make test-security` | Run `test/security` without the race flag. |
| `make cover` | Run package coverage and submit through the configured Codecov script. |
| `make lint` | Run `staticcheck` and `revive` with repository exclusions. |
| `make fmt` | Apply field alignment, Go formatting, and import formatting across configured roots. |
| `make generate` | Run package generation and then `make fmt`. |
| `make bench-unit` | Run package benchmarks with configurable filters and counts. |
| `make bench-integration` | Run benchmarks under `test/benchmarks`. |
| `make bench` | Run both benchmark groups. |

Several targets are intentionally mutating: `make fmt` rewrites Go files,
`make generate` rewrites generated artifacts and then formats, `make clean`
removes local build and coverage output, and `make cover` performs an external
upload. Choose targets according to the task rather than running the broadest
target automatically.

## Parser generation

The `go:generate` directives in `pkg/parser/parser.go` run:

```text
antlr -Xexact-output-dir -o fql -package fql -visitor -Dlanguage=Go antlr/FqlLexer.g4 antlr/FqlParser.g4
go run ./tools/patch_lexer.go
```

The grammar sources are `pkg/parser/antlr/FqlLexer.g4` and
`pkg/parser/antlr/FqlParser.g4`. Generated output includes the vocabulary at
`pkg/parser/antlr/FqlLexer.tokens` and the lexer, parser, listener, visitor,
token, and interpreter artifacts under `pkg/parser/fql`.

Run `make generate` only after changing grammar or generator inputs. Review both
the generated artifacts and any formatting changes produced by the target.
Never hand-edit generated parser artifacts or the token vocabulary; change the
authoritative grammar or generator inputs instead.

Syntax changes normally require coordinated grammar, generated parser,
diagnostic/parser integration, compiler lowering, formatter, and integration
coverage. Review all generated changes and commit them with their source change.

## Test layout

Package tests live beside their code. Native embedding lifecycle and composition
tests live in `pkg/engine`; component tests live in `pkg/engine/internal/bootstrap`,
`pkg/engine/internal/host`, `pkg/engine/internal/resource`, and
`pkg/engine/internal/session`. Bootstrap tests cover construction ownership
transfer, rollback ordering and errors, and initialization hook snapshots. Session
component tests cover acquisition failure and panic rollback, transfer to ordinary
execution or debugger services, exact permit/VM release, concurrent cleanup,
and materialization error separation. Native tests retain admission, cancellation,
option, hook, and output contracts without accessing execution internals. These
packages participate in the existing `pkg/...` unit/race, coverage, static
analysis, and formatting targets. Root tests guard the curated façade's exported
declarations, type aliases, function signatures, constants, and public embedding behavior.
Universal API adapter tests, external-package examples, and benchmarks live in
root-level `uapi`. It is explicitly included in unit/race tests, coverage,
unit benchmarks, static analysis, and import formatting alongside `pkg/...`.
Additional suites are grouped under:

* `test/integration/compiler`: language compilation and semantic behavior;
* `test/integration/optimization`: optimizer equivalence and lowering behavior;
* `test/integration/vm`: cross-layer execution behavior;
* `test/integration/formatter`: FQL formatter behavior;
* `test/security`: security-focused regression coverage;
* `test/spec`: shared test helpers and specification fixtures;
* `test/benchmarks`: cross-layer integration benchmarks.

Use the [testing and validation policy](testing.md) to choose coverage and checks.
Race-enabled Make targets require CGO for the race detector.

`go test ./...` is a useful broad, non-race check for the root Go module. It does
not cover the independent tool modules or reproduce the full race and security
composition of `make test`.

`go test ./scripts/...` exercises repository tooling and workflow contracts,
including the benchmark sample combiner and Core API publisher. These tests use
temporary files, a local Git remote, Bash, and checked-in Go and workflow
sources. The shell scripts in `scripts/` implement the existing hosted
benchmark and publication paths.

Ordinary Go test runs execute fuzz seeds. Sustained fuzzing selects a specific
target with `go test -fuzz`. Targets live in `pkg/parser`,
`test/integration/compiler`, and `pkg/net/http`.

## Linux/386 validation

The main CI workflow has a separate Linux/386 matrix matching the root-module
Go versions in the 64-bit build matrix. Each job runs `make compile-32bit`, followed
by `make test-32bit`. Matrix fail-fast is disabled so a failure on one Go version
does not cancel the others.

The compile target works from other supported Go build hosts. It uses
`go test -run '^$' -exec=true ./...` to compile root-module test packages without
executing their binaries. To execute the full test suite on a host that can run
Linux/386 binaries, use:

```sh
make test-32bit
```

The test target sets `GOOS=linux GOARCH=386 CGO_ENABLED=0` and runs
`go test -count=1 ./...` in the root module and the independent
tooling modules `tools/apiref`, `tools/apipublish`, and `tools/benchmonitor`. This includes unit, integration,
security, compatibility, script, and tool tests. Test caching is disabled;
benchmarks and extended fuzzing remain separate.

The Linux/386 suite runs without the race detector. Existing 64-bit build,
coverage, security, and race jobs retain their coverage.

## Benchmarks

The benchmark targets accept these Make variables:

* `BENCH_RUN` selects tests to run alongside benchmarks and defaults to none.
* `BENCH_FILTER` selects benchmark names and defaults to all.
* `BENCH_COUNT` controls repetitions.
* `BENCH_TIMEOUT` controls the Go test timeout.
* `BENCH_TIME` sets the measurement duration per benchmark and defaults to `1s` locally.

Examples:

```sh
make bench-unit BENCH_FILTER='Comparison' BENCH_COUNT=5
make bench-integration BENCH_FILTER='Compiler' BENCH_COUNT=5 BENCH_TIMEOUT=15m
```

See the [benchmark policy](testing.md#significant-changes-and-benchmarks) for
before-and-after validation of performance-sensitive changes.

For the [#1089 scaling workloads](comp-5/README.md), select
`make -s bench-integration BENCH_FILTER=BenchmarkCompilerScalingWarm BENCH_COUNT=1`.
This measures six warm Full series at 256, 500 and 1,000 elements. Use the
[separate replay commands](comp-5/replay.md) for cold starts, fixed work,
malformed inputs and large cases in `test/integration/compiler`.

### Nightly monitoring and on-demand diagnostics

The nightly monitor runs on `main` at 07:27 UTC. It collects five fresh process
samples for each suite, pins the scheduled commit, and records the Go toolchain,
runner image and revision, CPU, architecture, and execution settings. Its
publication summary counts compatible references and workloads screened for each
reference. Detailed screening results are available in the screening artifact. Raw Go output, metadata, diagnostic
logs, and targeted confirmation samples are downloadable from the workflow run.
The monitor reuses a complete measurement for the same SHA and compatible
environment. If a confirmation remains pending, it reruns only the affected
benchmarks. The hosted monitoring workflow lives outside required merge and
release checks.

Unit and integration publish independently. Each suite validates all five samples,
screens against its previous successful result, and commits its chart and
updated reference together. A failed suite retains its partial raw files and
leaves its chart and references in place. The run shows the failed job even
when the other suite publishes. Use **Re-run failed jobs** to retry the same
scheduled SHA. The publisher uses the successful producer's artifact ID and
attempt. An older retry can fill a chart point without moving a newer reference
backward.

The Make targets `bench-config-unit` and `bench-config-integration` print the
monitor's benchtime, per-package timeout, and package selection. The hosted
pilot uses `500ms` for unit and `1s` for integration. A change to the timing
settings starts a separate comparison cohort. Cutover requires five successful
unit samples within 300 minutes and a check of repeatability for
`BenchmarkSessionRun` and `BenchmarkReusableSession`. The charts retain
custom metrics such as `MB/s` and `output-B` from the combined Go output.

For an opt-in PR run, apply `ci/run-bench-unit` or `ci/run-bench-integration`.
Each label application measures the current PR head once. Remove and reapply
the label to repeat the run. For more samples, dispatch **Benchmark diagnostics**
from `main` and choose the target branch or full commit SHA, suite, and 1–20
samples. Requests above five run in batches of at most five, each with its own
runner metadata and raw artifact. Supply the PR number to associate a run with its verified head.
Diagnostics compare descriptively when a compatible nightly reference is
available. They publish their results to the workflow summary and artifacts.

To replay archived samples locally, set `BENCH_REPLAY_ARCHIVE` to the
directory containing the ten extracted sample artifacts, `BENCH_REPLAY_ACTION`
to a checkout of the chart action at the revision in `benchmark-suite.yml`,
and `BENCH_REPLAY_PAGES_REF` to the matching historical Pages commit. Run
`go -C tools/benchmonitor test -run TestArchivedChartReplay -count=1 -v`.
The test writes both charts into temporary Git history and checks the series
names, retained legacy history, and separate environment datasets. Use
`BENCH_REPLAY_SOURCE` for the source checkout matching the archived inventory.

### Thresholds and qualification

[The reviewed policy](../../../.github/benchmark-policy.json) specifies
qualified scopes, environment compatibility, and threshold overrides. The
default warning and significant increases are 10% and 25% for `ns/op`,
`B/op`, and `allocs/op`. Critical families use 5% and 15%. Each comparison also
requires a one-unit absolute difference by default. For a zero baseline, the
absolute floor applies and the report omits the relative delta. Compare reports
against both the previous successful measurement and the accepted baseline.
When the first stable v2 release is available, the nightly workflow also
measures and compares against its exact published tag in a separate job. A
release that finishes later triggers comparison with the stored candidate.

Threshold overrides specify `warning`, `significant`, and `floor` for a named
metric. Scope a rule by the package import path and optionally a benchmark family
or family glob. Use `name` for an exact series-level threshold override, including
the sub-benchmark path. Put more specific overrides after broader rules.

The first complete nightly run bootstraps existing workloads. A new series or
changed methodology appears in **Unqualified** results until reviewed. To
qualify a package or family, add a `qualified` rule with the run ID and attempt
shown in its complete nightly measurement, such as `12345678-1`. The rule
qualifies the series and methodologies that run contained. An `unqualified` rule
continues collection and chart publication, while `disabled` excludes an entire
family or package. Record a reason and an issue link where available. The
current compiler exceptions track [#1092](https://github.com/MontFerret/ferret/issues/1092).
Give separate cold-start and steady-state workloads distinct benchmark names.
Set `phase` and declare additional repository-relative workload files in
`inputs` when needed. Set `input_import` to apply those inputs only to
families that reach a particular imported helper package. An explicit `renames` entry maps the old
`package#BenchmarkName` to its replacement for reporting.

### Reproduction and incident handling

The monitor screens the five samples with the same distribution-free method
used by benchstat. It confirms significant candidates with 16 alternating pairs
on one runner, precompiling both revisions and running only the affected
selectors. A paired sign test and Holm correction determine statistical
confirmation. Each complete 16-pair selector is checkpointed. Subsequent runs
rotate among families and resume unfinished selectors. A family becomes
eligible for reporting when all of its requested comparisons have evidence.
Pending checks retain the thresholds and references from screening. If recovery
was measured while confirmation was delayed, the monitor checks that recovery
against the original incident baseline.
Incidents include both SHAs, the suspected commit range, matching
environment details, raw artifacts, and an exact Go benchmark selector.
Reproduce from separate checkouts with the recorded Go version and settings.
Compile benchmark binaries with `go test -c` and alternate fresh processes from
their package directories to reproduce the confirmation. Inspect raw samples
and measurement failures before tuning thresholds.

Confirmed regressions open or update one GitHub issue per package and benchmark
family. The reporter groups sub-benchmarks and metrics and adds
`performance`, `regression`, and `automated` labels. A confirmed recovery updates
the issue and maintainers decide when to close it. Resolve related issues
together once their cause is known.

### Accepted baseline maintenance

The accepted baseline is independent of newly observed chart history.
Dispatch **Benchmark baseline maintenance** on `main` with the successful
nightly `run_id`, comma-separated `suite:package#BenchmarkFamily` or
`suite:package#BenchmarkFamily/sub-benchmark` selectors, and a reason. Choose
`accept` for an intentional change within the same environment and methodology.
Choose `reset` for a missing baseline or an incompatible methodology in the
selected measurement’s cohort. For a deliberate runner compatibility change, update `epoch` in
the reviewed policy, collect a successful nightly run, and reset the affected
series. The operation records the exact old and new references, requester,
approver, timestamp, and reason in `gh-pages`.

For suite-wide onboarding choose `establish-missing`, supply exactly one suite,
and leave series selectors empty. Review the preview artifact, including all
exclusions, before approving. The [cohort state model and operational example](benchmark-cohorts.md)
cover migration, chart history and the AMD-to-Intel transition.

Before using maintenance, create a GitHub Environment named
`benchmark-maintenance`, restrict deployments to `main`, and configure
required reviewers. Leave Prevent self-review disabled if one maintainer
handles dispatch and approval. The workflow verifies the approval record before
writing. Baseline maintenance, chart updates, and Core API publication use the
same non-cancelling `gh-pages-writer` queue. Nightly publication reads the
current references after acquiring the queue, preserving an approval that
completed while measurements were running.

## Documentation-only changes

The repository currently has no Markdown formatter or link-check target. For a
documentation-only change, verify relative links and referenced paths directly,
run `git diff --check`, and inspect the complete diff. Do not run unrelated Go
build or integration suites unless the documentation change also touches code,
generated artifacts, or command behavior.

## Related guides

* [Engineering principles](principles.md)
* [Go code style](code-style.md)
* [Testing and performance](testing.md)
* [Local verification](verification.md)
* [Architecture](../architecture/overview.md)
* [Runtime and lifecycle](../architecture/runtime.md)
* [Debugger architecture](../architecture/debugger.md)
* [Modules, SDK, and standard library](../architecture/modules.md)
* [Release automation](../release/process.md)
