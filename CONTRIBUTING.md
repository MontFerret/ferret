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

### Suggesting Features

- Open an issue describing the feature
- Explain the use case and benefits
- Be open to discussion about implementation approaches

### Pull Requests

1. Create a branch for your changes:
   ```bash
   git checkout -b feature/your-feature-name
   ```

2. Make your changes following the coding guidelines below

3. Write or update tests for behavior changes and run the applicable checks above

4. Review the complete diff using [REVIEW.md](REVIEW.md) and record what you verified

5. Commit your changes with a clear message:
   ```bash
   git commit -m "Add feature X that does Y"
   ```

6. Push to your fork and open a pull request. Include the verification results
   and any skipped or blocked checks.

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

- [Discord](https://discord.gg/kzet32U)
- [Telegram](https://t.me/montferret_chat)

## License

By contributing to Ferret, you agree that your contributions will be licensed under the Apache 2.0 License.
