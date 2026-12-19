# OWN.X1 experiments

Source, prototype patches and raw results for
[experiments.md](../experiments.md), [comparison.md](../comparison.md) and
[reconstruction.md](../reconstruction.md). This is research code. Nothing here
is part of Ferret's build, tests or lint.

| Directory | Content |
| --- | --- |
| [`internal/fake`](internal/fake) | Fake resources that record every open, use and close |
| [`internal/harness`](internal/harness) | Host functions over the fakes, and runners for the public API, the low-level API and debugging sessions |
| [`matrix`](matrix) | The cleanup scenarios |
| [`workloads`](workloads) | FQL workloads as benchmarks, and the retained-heap test |
| [`micro`](micro) | The lifetime mechanisms on their own, without Ferret |
| [`scope`](scope) | The prototype's scope, benchmarked in the shape of the contemporary ledger's own benchmarks |
| [`cmd/ownx1`](cmd/ownx1) | The runner |
| [`patches`](patches) | The prototypes, as patches against the baseline revision; one patch against the contemporary revision |
| [`results`](results) | Raw output of every measurement of the independent assessment |
| [`results/contemporary`](results/contemporary) | Raw output of the comparison with the contemporary revision |
| [`results/reconstruction`](results/reconstruction) | Raw output of the reconstruction study |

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

The builds added after the first commit:

| Build | Revision | Patches | Tags |
| --- | --- | --- | --- |
| `i3` | Contemporary, `6c656a22` | None | `ownx1_i3` |
| `rc` | Baseline | Those of `p2`, then `rc-fixes.patch` | `ownx1_explicit` |
| `p2m` | Contemporary | `p2m-core.patch` | `ownx1_i3`, `ownx1_explicit` |

`p2m` has no patch for Ferret's tests. Two of Ferret's four benchmark
packages test deleted internals from the inside and do not compile on it; the
runner records them in `bench-ferret-unbuilt.txt` and leaves them out for
that build.

On the contemporary revision the first parameter of a host function is
`runtime.CallContext`. The tag `ownx1_i3` selects that type for the host
functions of the experiments through one alias (`callctx_*.go`), and compiles
the probes of the contemporary acquisition API in
[`matrix/contemporary_test.go`](matrix/contemporary_test.go).

## Running

```bash
go run ./cmd/ownx1 -work DIR setup
```

```bash
go run ./cmd/ownx1 -work DIR matrix
```

`DIR` is the scratch directory. All commands, and what each one writes, are
listed in [experiments.md](../experiments.md#reproducing).
