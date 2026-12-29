# OWN.X2c experiments

A nested Go module, so the repository's `./...`, lint and format targets never
see it. It is pinned to the reconstruction baseline
`e11ab2346763e0e873b0bea35af2b45122571aee`, whose `pkg/runtime` and `pkg/sdk`
are byte-identical to alpha.64.

| Path | Content |
| --- | --- |
| [`own/`](own) | The owner core and every candidate: execution context (A), derived scope (B1), region marks (B2), per-call authority (C1), arena (C2), typed control (X2T). Standard library only. |
| [`sdkx/`](sdkx) | The proposed additive `pkg/sdk` surface. Two build variants bind it to `own/` or to the patched export, so fixtures are identical in both tiers. |
| [`fixture/`](fixture) | Providers that implement the released capability interfaces, and native functions with released signatures. |
| [`extmod/`](extmod) | A third-party style module with its own context-aware interface. |
| [`harness/`](harness) | Compiles FQL and runs it on the real VM through the low-level API. |
| [`tier1/`](tier1) | Counterexamples and the capability matrix on the **unmodified** baseline VM. |
| [`tier2/`](tier2) | FQL scenarios on the **patched** baseline (`ownx2c_patched` build tag). |
| [`bench/`](bench) | Micro, density, whole-program and engine-path benchmarks. |
| [`patches/baseline.patch`](patches/baseline.patch) | The research patch: 320 added, 17 removed lines in eight files. `pkg/own` is copied from `own/` by the driver. |
| [`cmd/ownx2c`](cmd/ownx2c) | The driver. Exports the baseline to a scratch directory, applies the patch and produces everything under `evidence/`. |
| [`cmd/retain`](cmd/retain) | Heap retention probes, one fresh process per mode. |
| [`evidence/`](evidence) | Raw outputs of the recorded run. |

See [`../reproduce.md`](../reproduce.md) for commands.
