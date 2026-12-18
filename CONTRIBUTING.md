# Contributing to Ferret

Thank you for your interest in contributing to Ferret! This document provides guidelines and instructions for contributing.

## Code of Conduct

Please read and follow our [Code of Conduct](CODE_OF_CONDUCT.md).

## Getting Started

### Prerequisites

- Go 1.26 or later
- Make (optional, for running Makefile commands)

### Setting Up the Development Environment

1. Fork the repository
2. Clone your fork:
   ```bash
   git clone https://github.com/YOUR_USERNAME/ferret.git
   cd ferret
   ```
3. Add the upstream remote:
   ```bash
   git remote add upstream https://github.com/MontFerret/ferret.git
   ```

### Building

```bash
go build ./...
```

### Running Tests

Start with the checks closest to your change and broaden them according to the
[testing policy](docs/maintainers/engineering/testing.md#validation). Use
`make verify-fast` for a focused Go test, `make verify` for root-module
verification, and `make verify-full` when the change calls for race tests,
independent API tooling tests, lint, and a CLI harness build. The
[local verification guide](docs/maintainers/engineering/verification.md)
covers prerequisites, targeted test examples, and results to report.
You can also run the standard suite directly with `CGO_ENABLED=0 go test ./...`.

### Documentation-only changes

Check relative links and referenced paths, run `git diff --check`, and inspect
the complete diff. See the
[documentation-only workflow](docs/maintainers/engineering/workflow.md#documentation-only-changes).

## How to Contribute

### Reporting Bugs

- Check if the bug has already been reported in [Issues](https://github.com/MontFerret/ferret/issues)
- If not, create a new issue with:
  - Clear title and description
  - Steps to reproduce
  - Expected vs actual behavior
  - Your environment (OS, Go version, Ferret version)

### Before You Start

For new features, architectural changes, or changes to the public API, open or
join an issue and agree on the approach with a maintainer before implementing
it. Describe the use case and any compatibility concerns. You can submit a
focused bug fix or documentation correction directly.

Keep each pull request focused on one problem. Leave unrelated refactoring for
a separate change. To help us keep up with reviews, please follow through on
open pull requests before starting several more.

Get maintainer agreement before using automation to open pull requests
unattended or in bulk.

### AI-Assisted Contributions

We use AI tools in Ferret development and welcome AI-assisted contributions.
You are responsible for the entire change, including code, tests, and
documentation that a tool generated.

If AI substantially shaped the design, implementation, tests, or documentation,
briefly describe what it helped with and what you verified yourself. Routine
autocomplete and proofreading need no disclosure.

> AI helped draft the parser fix and tests. I checked the precedence rules and
> confirmed the regression test fails on the base branch and passes with the fix.

### Pull Requests

1. Create a branch for your changes:
   ```bash
   git checkout -b feature/your-feature-name
   ```

2. Make your changes following the coding guidelines below

3. Write or update tests for behavior changes and run the applicable checks
   above. For bug fixes, show the regression test failing before the fix and
   passing afterward when practical.

4. Personally review the complete diff, including tests and generated files,
   using [REVIEW.md](REVIEW.md). Record what you verified.

5. Commit your changes with a clear message:
   ```bash
   git commit -m "Add feature X that does Y"
   ```

6. Push to your fork and open a pull request using the
   [PR template](.github/PULL_REQUEST_TEMPLATE.md). Report the commands you ran
   and their results, including failures. Explain any relevant checks you
   skipped or could not run.

Be ready to explain why your change works, discuss trade-offs, and address
review feedback. Maintainers may ask you to narrow the scope or may close a
pull request if the change lacks verification, you cannot explain it, or its
scope makes a thorough review impractical.

### Coding Guidelines

- For repository architecture and subsystem-specific workflows, start with the
  [maintainer documentation](docs/maintainers/README.md).
- Follow the shared engineering guidance:

  - [Engineering principles](docs/maintainers/engineering/principles.md) for
    ownership, compatibility, and documentation policy.
  - [Go code style](docs/maintainers/engineering/code-style.md) for code
    organization, comments, and formatting conventions.
  - [Testing and performance](docs/maintainers/engineering/testing.md) for
    coverage, validation, and benchmark requirements.
  - [Development workflow](docs/maintainers/engineering/workflow.md) for
    commands, tools, generation, and test locations.

## Community

Ask questions and share ideas in [GitHub Discussions](https://github.com/MontFerret/ferret/discussions)
so others can find the answers later. For informal chat, join the
[Telegram group](https://t.me/montferret_chat).

## License

By contributing to Ferret, you agree that your contributions will be licensed under the Apache 2.0 License.
