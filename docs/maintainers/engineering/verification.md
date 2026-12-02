# Local Verification

Run these commands from the repository root. Start with the narrowest check
that proves the affected behavior and broaden according to the
[testing policy](testing.md#validation). The [development workflow](workflow.md)
maps the underlying Make, Go, and hosted checks.

| Tier | Command | Scope |
| --- | --- | --- |
| Fast | `make verify-fast` | Fresh named Go test or subtest. By default, `TestQueryPayloadDirectAtomicFormsParse` checks parser handling of direct atomic query payloads. |
| Standard | `make verify` | `go test ./...` in the root module. Make defaults to `CGO_ENABLED=0`. Includes root, package, compatibility, Universal API, scripts, integration, and security tests. Go may use cached results. |
| Full | `make verify-full` | Runs `make test`, `go test ./test/spec/...`, `make lint`, and `make compile` in order. Adds race-enabled suites, both independent API tooling modules, static analysis, and the CLI harness build (`bin/ferret`). `make test` includes the normal non-race security suite, and `go test ./test/spec/...` exercises the specification harness itself. |

Full runs the existing test composition directly. When choosing full for a
change, you can go from focused checks to full without also running standard.
The conditional checks below extend these tiers for changes that need them.

## Prerequisites

- **All tiers** require GNU Make, Go meeting the selected module's `go.mod`, and
  access to its declared dependencies. The targets rely on ordinary Go module
  and toolchain resolution. For offline runs, prepare the module caches, select
  an installed compatible Go toolchain, and set `GOPROXY=off GOTOOLCHAIN=local`.
  None of the tiers installs auxiliary tools.
- **Standard and full** also need Bash, Git, a writable temporary directory for
  test fixtures, and TCP and UDP loopback sockets. The publication
  regression test uses a temporary local Git remote. HTTP and DNS tests use
  loopback listeners or in-process fixtures.
- **Full** also needs a platform that Go supports for `-race`, a working CGO C
  compiler, and `staticcheck` and `revive` on `PATH`. Use the pinned versions
  from `make install-tools` with the Go version in the Static Analysis CI job.
  Preflight checks tool availability. Subsequent commands surface incompatible
  versions, missing compilers, fixture problems, and test or build failures.

## Focus a Go test

```sh
make verify-fast VERIFY_PACKAGE=./pkg/parser \
  VERIFY_TEST=TestQueryPayloadDirectAtomicFormsParse/string_literal
make verify-fast VERIFY_MODULE=tools/apiref VERIFY_PACKAGE=. \
  VERIFY_TEST=TestValidateVersionRequiresCanonicalUnprefixedSemVer
```

Use the exact test or subtest name shown by Go. `VERIFY_MODULE` defaults to
`.` and `VERIFY_PACKAGE` is a single Go package or package pattern interpreted
from that module. Choose an exact subtest when you need evidence for that
subtest. Single-quote command-line assignments that contain shell characters
such as `$`. Use native `go test` for arbitrary `-run` regular expressions or
`-cpu` matrices and check its named results.

The fast target runs `go test -json -count=1 -cpu=` with an anchored selector
for one fresh execution at the default `GOMAXPROCS`. It reports Go test and
build output and requires the exact test to start and finish successfully.
For a parent test, the summary counts passing cases at
the ends of the executed subtest paths and treats a skipped parent as skipping
its branch. Go also runs ancestor tests to discover a requested subtest. Only
fresh named events for the selected path count as evidence. A selection
with no named case, one with only skipped cases, and a Go test or build failure
all return nonzero and have separate diagnostics. A zero exit means at least
one selected case passed. Use the printed names and skip counts when reporting
coverage, especially with a package pattern or a parent containing subtests.

## Add checks when the change requires them

| Change or evidence needed | Existing check and prerequisites |
| --- | --- |
| Grammar or generator inputs | Use `make generate` and inspect the generated and formatting diff. It requires Java, ANTLR 4.13.2, `fieldalignment`, and `goimports`. Follow the [parser generation workflow](workflow.md#parser-generation). |
| Format-sensitive Go changes | Use `make fmt` with its pinned tools, then inspect the rewrites as described in the [review checklist](../../../REVIEW.md). |
| Integer width or Linux/386 compatibility | Use `make compile-32bit` for cross-compilation, then `make test-32bit` where Linux/386 binaries can execute. Record these results separately. |
| Significant performance change | Use `make bench-unit` or `make bench-integration` with equivalent baseline and candidate environments. See the [benchmark policy](testing.md#significant-changes-and-benchmarks). |
| Sustained fuzzing | Run the relevant Go fuzz target with an explicit budget, for example `go test ./pkg/parser -run '^$' -fuzz '^FuzzLexerRecognitionBoundary$' -fuzztime=30s`. Record the target and budget. Ordinary Go tests exercise the fuzz seeds. |
| Hosted checks or coverage publication | Use the existing GitHub workflows. Record the candidate revision, jobs and link. `make cover` belongs to the coverage workflow and invokes the Codecov upload. |

## Run and report the checks

1. Identify the affected contract and choose the smallest command that exercises
   it. Use standard for ordinary pre-PR verification and full when the risk or
   task calls for its additional coverage. Use the
   [docs-only workflow](workflow.md#documentation-only-changes) for prose changes.
2. Run the commands and retain the output and exit codes. For targeted tests,
   confirm the expected test or subtest actually ran. Treat a missing mandatory
   prerequisite as blocked and a missing test selection as empty.
3. Review the candidate with [REVIEW.md](../../../REVIEW.md). Fix material
   findings and rerun affected checks on the revised candidate.
4. Record the candidate SHA from `git rev-parse HEAD`, plus the complete diff
   and untracked source files when testing a working tree. Record the OS and
   architecture, selected tool versions, cache state, relevant environment
   settings, exact commands, and elapsed wall time. For example, with logs stored
   outside the source tree:

   ```sh
   (time -p make verify-fast) > /tmp/ferret-verify-fast.log 2>&1
   printf 'verify-fast exit %s\n' "$?"
   ```

   Use one report row per actual command, with its evidence or limitation.

   | Command | Outcome | Exit | Wall time | Evidence or reason |
   | --- | --- | --- | --- | --- |
   | `make verify-fast` | Pass | `0` | `real` from log | Named tests and skip count from the output |

   Mark failed, empty, skipped, blocked, compile-only, and not-run checks
   explicitly. Include each omitted check's reason when it was relevant to the
   task. Record local tier evidence and hosted results separately.
