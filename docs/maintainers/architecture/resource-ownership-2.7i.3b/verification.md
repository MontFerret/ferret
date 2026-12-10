# Verification and review record

Research basis and review policy: `8a328d479cdc6884420767fca009d9ba7d6b99c0`.
The candidate is the research-only diff from that revision. Source/fixture hashes
identify replay inputs; final publication identity is recorded in the draft PR.
No production package, public interface, FQL syntax, bytecode format or ownership
activation was changed. Existing dirty worktrees and Task 2.7i.3a were preserved.

## Local gates

| Actual command/check | Result | Evidence |
| --- | --- | --- |
| `PATH=<installed go1.26.0>/bin:$PATH make fmt` | Pass | `evidence/format-final.log.gz` |
| `PATH=<installed go1.26.0>/bin:$PATH make verify-full` | Pass: race-enabled repository suites, tool modules, spec harness, lint and CLI build | `evidence/verify-full-final-go1.26.log.gz` |
| `go test ./scripts/invocation-research` | Pass: treatment-order invariants, overlay anchor rejection and incomplete-evidence rejection | Included in full gate; also run directly with Go 1.27.4 |
| `go test -race -count=3 -json -overlay=<variant> ./pkg/vm ./pkg/internal/invocation ./pkg/internal/cleanup ./pkg/internal/ownership ./pkg/engine` | Pass for batched, independent, two-word, frame and frame-merged | `evidence/race-<variant>.jsonl.gz`; 3,489 named test passes per variant, 17,445 total; these counts include parents/repetitions |
| Go 1.26.0 `go test -json -count=1 -overlay=<variant>` with the named research/context/scope selectors | Pass for all five variants, from each variant's own snapshot | `evidence/compat-go1.26-<variant>.jsonl`; mandatory InvocationContracts, SharedLifecycle and NativeRetention passes explicitly checked |
| `go run ./scripts/invocation-research -phase trace` | Pass: twelve named example leaves, with independent clamp/shopping-cart count controls | `evidence/example-traces.jsonl` |
| `go run ./scripts/invocation-research -phase analysis` | Pass: expected benchmark workloads/metric sample counts, identical treatment names, 72 retention cells/variant × 3 samples, and 16 GC cells/treatment × 6 samples | Generated median/GC tables and raw input logs |

Each race variant has twelve opt-in memory-test skips across three repetitions.
The new retention/native controls execute separately rather than being inferred
from those skipped selections. The historical HostAttempt/Lifecycle opt-in
memory fixtures remain historical evidence; their existing skips are retained.

The Go 1.26 compatibility command selects
`TestResearchInvocationContracts`, `TestResearchSharedLifecycle`,
`TestResearchNativeRetention` and `TestHostAttempt.*`; it enables only the
research native-retention flag. It does not accidentally select the separate
count/mode-driven research heap test. View-size observations confirm 8-byte
single-word and 16-byte two-word contexts in the actual overlaid binaries.

## Experimental execution

The replay driver was also prebuilt as `replay` in its disposable work directory;
outer phase invocations below abbreviate that absolute path. The
[command journal](evidence/commands.jsonl.gz) retains exact child argv, working
directories, environment overrides, start times, durations and exit results.

| Phase command | Completed evidence |
| --- | --- |
| `go run ./scripts/invocation-research -phase historical` | Four revisions, eight balanced one-second samples per workload, plus eight three-second sequence samples |
| `replay -phase prototypes` | Four VM variants × sixteen workloads × eight samples |
| `replay -phase components` | Twenty-one component/lifecycle cells × eight direction-balanced samples |
| `go run ./scripts/invocation-research -phase defer-ablation` | Three treatments × three workloads × six samples; additional frame variant race, smoke, retention and profile qualification |
| `go run ./scripts/invocation-research -phase mixed` | Three treatments × six samples; eight escaping resources among 128 callbacks; open/close counts verified |
| `replay -phase retention` and the ablation's retention extension | Five variants × 72 cells × three fresh processes = 1,080 heap points; separate native sibling-parent controls |
| `go run ./scripts/invocation-research -phase gc` | Three treatments × sixteen cells × six order-balanced fresh processes = 288 GC timing points |
| `replay -phase profiles`, ablation profiling and `go run ./scripts/invocation-research -phase cold-profiles` | Twenty-two raw CPU/allocation profiles, symbol summaries and compiler escape diagnostics |
| `go run ./scripts/invocation-research -phase sources` | Forty-four pinned upstream source/document/test files; URL and SHA-256 manifest |
| `go run ./scripts/invocation-research -phase corpus` | 326 Core and 224 contrib syntax-shaped declaration/literal records, plus pinned example hashes |

## Author review and corrections

Reviewed against the owning runtime/lifecycle guides, engineering principles,
testing/verification policy and [REVIEW.md](../../../../REVIEW.md). Source
overlays remain inside the owning package when compiled; the standalone replay
driver imports only the Go standard library. No SDK export or dependency reversal
was introduced to obtain access to internals.

Material experimental findings corrected before qualification:

- Canonicalize macOS work paths so overlays actually apply; require named-test
  discovery and named trace passes rather than trusting a zero exit status.
- Isolate weak-reference observation in separate non-inlined stack frames before
  testing reclamation. Preserve the failed observer preflight separately.
- Supply each example's documented sample parameters and preserve the earlier
  missing-parameter trace separately.
- Run minimum-toolchain tests from each overlay's own snapshot and require all
  mandatory research tests to pass; exclude the earlier working-directory
  preflight from qualification.
- Attribute the frame slowdown to its compiler defer interaction and add a
  matched merged-defer control, preserving the original negative control.
- Balance forced-GC timing across treatments, retain the initial unbalanced
  exploration separately, and distinguish collector wall time from STW pause.
- Reject missing benchmark metrics/workloads/sample counts and incomplete heap/
  GC matrices rather than rendering missing observations as zeroes.

Documentation checks passed for 99 local link targets, excluding code examples;
the complete staged diff passed `git diff --cached --check`. Source/fixture
changes and generated evidence were reviewed together. Raw preflight/exploratory
failures are not passing qualification evidence. Large text logs and assembly
are losslessly gzip-compressed; replay writes their original text form. Every
archive was round-trip checked against its original bytes. The
[compression manifest](evidence/compression-manifest.json) records raw byte
counts and both original/archive SHA-256 hashes.

## Independent review and remaining limits

Fresh independent review of the uncommitted research diff based on
`8a328d479cdc6884420767fca009d9ba7d6b99c0`, under that revision's AGENTS.md and
REVIEW.md policy, found **no material findings**. The reviewer inspected all
replay source and fixtures, prototype settlement/frame cleanup against owning
source, the reports, headline timing/heap claims against raw tables/benchstat,
and selected pinned compiler/Starlark/Goja implementation paths. The historical
materialization fixture hash matched across all four snapshots.

The reviewer independently ran
`GOCACHE=/private/tmp/ferret-27i3b-review-go-cache go test ./scripts/invocation-research`
(pass; 0.219s package time) and `git diff --check` (pass). An initial default-cache
attempt was blocked by sandbox access and was rerun with the isolated cache.
Heavy benchmark, race and full-gate campaigns were assessed from their recorded
evidence, not repeated by the reviewer. No review-driven code fixes were needed.
Research recommendations remain draft and no production acceptance is claimed.

Fresh Linux/amd64, Linux/386 execution, multi-core throughput and external
browser/database/service end-to-end workloads were not run. The report preserves
the available historical evidence and explicitly limits native timing to this
ARM64/Go 1.27.4 environment. The shared lifecycle experiment lacks full
exceptional/concurrency/retention qualification. No hosted workflows were
dispatched; publication uses the supported CI skip instruction.
