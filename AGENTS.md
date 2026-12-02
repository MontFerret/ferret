# AGENTS.md

## Scope and invariants

This guide applies to Ferret v2. Verify behavior against current v2 code and
tests before carrying over assumptions from the separate v1 branch.

Identify the owning subsystem, the contract, and the behavior or invariants the
change must preserve. Keep the change within the request and use the smallest
coherent implementation. Preserve package ownership, dependency direction,
compile-time/runtime boundaries, and public and FQL compatibility unless the
task explicitly changes them. Follow the
[engineering principles](docs/maintainers/engineering/principles.md).

Use current code and tests for behavior, `go.mod` for the module and minimum Go
version, `Makefile` for local targets and tools, and `.github/workflows/build.yml`
for the primary CI path and tested Go versions. The grammar under
`pkg/parser/antlr` owns FQL syntax.

## Find the owning guide

Start with the [maintainer index](docs/maintainers/README.md) and
[change routing](docs/maintainers/architecture/overview.md#change-routing).
Read the relevant subsystem guide before making a substantial change. For Go
changes, follow the [code style guide](docs/maintainers/engineering/code-style.md).
For stdlib changes, read the [shared contracts](docs/maintainers/stdlib/README.md)
and the relevant category guide. For grammar or generator input changes, follow
the [parser generation workflow](docs/maintainers/engineering/workflow.md#parser-generation)
and review the source and generated changes together.

## Verify

Use the [testing and performance policy](docs/maintainers/engineering/testing.md)
and [development workflow](docs/maintainers/engineering/workflow.md). Add or update
tests at the owning layer for behavior changes. Run focused checks first, broaden
them in proportion to risk, and benchmark significant changes under the policy.
For [docs-only changes](docs/maintainers/engineering/workflow.md#documentation-only-changes),
check links and paths, run `git diff --check`, and inspect the complete diff.

Evaluate [documentation impact](docs/maintainers/engineering/principles.md#documentation-as-part-of-changes).
Update affected repository and public docs within the authorized task. Identify
any required documentation updates that could not be made.

## Review and handoff

Before handing off the work, review the complete final diff using [REVIEW.md](REVIEW.md).
Check scope, ownership, behavior, compatibility, coverage, and affected docs.
Fix material findings within scope and rerun any checks the fix invalidates.

Report the owning subsystem and files changed, intentional behavior changes
including FQL semantics, and the tests, benchmarks, and docs affected. Give the
actual verification commands and results, benchmark deltas where applicable,
and the review outcome and material fixes. Identify skipped or blocked checks
and outstanding limitations.
