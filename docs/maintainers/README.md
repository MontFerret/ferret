# Maintainer Documentation

This directory contains repository-internal documentation for people maintaining
and extending Ferret. It covers architecture, engineering workflows, standard
library contracts, release automation, and maintainer references. Public
user-facing guides are maintained on the [Ferret documentation website](https://ferretlang.org/docs/introduction).

## Architecture

- [Overview](architecture/overview.md) — Execution pipeline, package ownership, and subsystem boundaries.
- [Parser diagnostics review](architecture/parser-diagnostics-review.md) — Original findings, classification and recovery fixes, bounded report construction and the editing corpus.
- [Runtime and lifecycle](architecture/runtime.md) — Runtime values, VM execution, and resource ownership.
- [Beta resource ownership specification](architecture/resource-ownership.md) — Acquisition, extension API, cleanup, migration and qualification.
- [OWN.R3 resource ownership proposal](architecture/own-r3/README.md) — Architectural recommendation, maintainer decisions, and qualification handoff.
- [OWN.R3c acquisition boundaries](architecture/own-r3c/README.md) — Runtime capability inventory, HTML lifetimes, typed producer experiments and proposed amendments for OWN.R4.
- [OWN.R3b managed operations](architecture/own-r3b/README.md) — Scoped producer experiments, comparative costs and the recommended OWN.R4 interaction model.
- [OWN.R3a host interaction research](architecture/own-r3a/README.md) — Alternative Go extension APIs, dispatch measurements and the proposed D1 revision.
- [Resource ownership review](architecture/resource-ownership-review.md) — Task 2.7a evidence, proposed Beta contracts, and maintainer decisions.
- [Debugger](architecture/debugger.md) — Debugger layers, session state, and inspection boundaries.
- [Modules, SDK, and standard library](architecture/modules.md) — Module bootstrap, extension authoring, and built-in function contracts.
- [Universal API](architecture/universal-api.md) — Native-to-Universal adaptation, options, and lifecycle contracts.
- [Codec I/O](architecture/codecs.md) — Context-aware reader/writer contracts, hooks, buffering, and materialization.
- [Output lifecycle](architecture/runtime.md#output-lifecycle) — Error timing, content ownership, consumption, and closure.
- [Engine boundaries](architecture/engine-boundaries.md) — Native exports, internal ownership, and dependency direction.

## Engineering

- [Engineering principles](engineering/principles.md) — Ownership, compatibility, correctness, and documentation policy.
- [Go code style](engineering/code-style.md) — Handwritten Go organization, declarations, comments, and spacing.
- [Testing and performance](engineering/testing.md) — Contract coverage, validation requirements, and benchmark policy.
- [Core testing specification](engineering/core-testing-specification.md) — Audited behavioral evidence, verification costs, and the proposed pre-Beta work.
- [Development workflow](engineering/workflow.md) — Build, generation, testing, lint, and benchmark entry points.
- [Local verification](engineering/verification.md) — Fast, standard, and full local checks, prerequisites, and reporting.
- [Review checklist](../../REVIEW.md) — Checks by change, independent review, and evidence.

## Standard Library

- [Shared contracts and overview](stdlib/README.md) — Standard-library cancellation policy and category navigation.
- [Arrays](stdlib/arrays.md) — Array operations, mutation, ownership, and legacy compatibility.
- [Collections](stdlib/collections.md) — Collection traversal, construction, and destination ownership.
- [DateTime](stdlib/datetime.md) — Date and time comparison, arithmetic, and migration compatibility.
- [Objects](stdlib/objects.md) — Object transformations, mutation, and shared-value ownership.
- [Strings, encoding, and crypto](stdlib/strings.md) — Text operations, formatting, encoding, and crypto contracts.

## Release

- [Release process](release/process.md) — Dependent notifications, website synchronization, and Core API publication.

## Reference

- [Core API artifacts](reference/core-api.md) — API reference authoring, generation, and versioned publication.
