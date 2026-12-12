# OWN.X1 experiments

Source, prototype patches and raw results for
[experiments.md](../experiments.md). This is research code. Nothing here is
part of Ferret's build, tests or lint.

| Directory | Content |
| --- | --- |
| [`internal/fake`](internal/fake) | Fake resources that record every open, use and close |
| [`internal/harness`](internal/harness) | Host functions over the fakes, and runners for the public API, the low-level API and debugging sessions |
| [`matrix`](matrix) | The cleanup scenarios |
| [`workloads`](workloads) | FQL workloads as benchmarks, and the retained-heap test |
| [`micro`](micro) | The lifetime mechanisms on their own, without Ferret |
| [`cmd/ownx1`](cmd/ownx1) | The runner |
| [`patches`](patches) | The prototypes, as patches against the baseline revision |
| [`results`](results) | Raw output of every measurement |

## How a build is selected

This directory is a Go module of its own. Its `go.mod` requires Ferret at the
baseline revision `e11ab234`, so a plain `go test ./...` here runs against
the unmodified baseline.

For a prototype, the runner:

1. exports the baseline revision into a scratch directory outside the
   repository;
2. applies that prototype's patches to the copy;
3. writes a second module file that replaces the Ferret requirement with the
   patched copy, and runs the tests with `-modfile`.

Host functions that register what they acquire are compiled in with the build
tag `ownx1_explicit`. The runner sets it for the builds that offer
registration.

## Running

```bash
go run ./cmd/ownx1 -work DIR setup
```

```bash
go run ./cmd/ownx1 -work DIR matrix
```

`DIR` is the scratch directory. All commands, and what each one writes, are
listed in [experiments.md](../experiments.md#reproducing).
