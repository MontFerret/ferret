# Reproduce the experiment

Run in a full Ferret checkout with the objects below available. Scratch archives have no Git metadata. No command here applies changes to the checked-out runtime or submits CI. The [builder](testdata/build/main.go) requires a new directory, materializes a pinned archive without docs and uses anchored source edits and Go formatting. A missing source object, fixture or edit anchor should be investigated before continuing.

| Name | Git object | Purpose |
| --- | --- | --- |
| march | `5f387ebcfc956840d42a146f7a55f49766e809ff` | Historical API returning a bare value |
| base | `7ddea06439c4110e5ae54be0cfb09849d267fc7b` | Original comparison merge base |
| main | `6c656a22056df37da4103596ba31510b4801c0f6` | Contemporary control and research branch base |
| feature | `8a328d479cdc6884420767fca009d9ba7d6b99c0` | Published fault-isolated teardown, starting point for all overlays |
| OWN.X1 | `6d933b9d9e317ec254e50341006ac656678b4f6b` | [PR 1190](https://github.com/MontFerret/ferret/pull/1190), unchanged comparison harness and ordinary fixtures |
| Frozen assessment | `ab26af8545642ef1f7537d88f9c6423335b19d8c` | [Historical assessment](https://github.com/MontFerret/ferret/blob/ab26af8545642ef1f7537d88f9c6423335b19d8c/docs/maintainers/architecture/own-x1/initial/assessment.md) |
| OWN.R3b.1 and R3c | `dbd33875a8588b5f17cf185a7295cb94066c4168` | [PR 1189](https://github.com/MontFerret/ferret/pull/1189), design comparison only |
| contrib | `cc618dbf9eadf7afb92bfeee35d382f75c923342` | Separate repository for the browser and database replay |

The measuring host used Go 1.27.4, Darwin 25.6.0 arm64, GOARM64 v8.0, Apple M2 Max, CGO enabled. Use a matching toolchain with race support, Git, tar, Bash, cached dependencies or normal module access and benchstat for the original replay. Provider tests additionally require contrib and a Chromium-family browser. The Go tooling uses standard packages. Compiler, runtime, SDK, browser and database dependencies are those of the archived projects. Test fixtures live under `testdata` and are compiled inside the generated projects.

## Original comparison, then fresh builds

Run from this bundle in Bash. Keep `out` for the rest of the commands. The initial comparison was run before the new integrated trials. [Its raw results](evidence/before/) include ten rounds of each original workload on four builds, including controls that clean up after observation.

```sh
set -eu
repo=$(git rev-parse --show-toplevel)
out=$(mktemp -d)
trees="$out/trees"
mkdir "$trees"
export GOWORK=off GOTOOLCHAIN=local GOFLAGS=-mod=readonly GOMAXPROCS=2 GOGC=100 CGO_ENABLED=1
go version
original=6d933b9d9e317ec254e50341006ac656678b4f6b
git -C "$repo" archive "$original" docs/maintainers/architecture/own-x1 | tar -xf - -C "$out"
(cd "$repo" && bash "$out/docs/maintainers/architecture/own-x1/compare/replay.sh" "$out/before")
for m in march base main feature plain A B C lazy compact
do
  go run testdata/build/main.go "$repo" "$trees/$m" "$m"
  (cd "$trees/$m"
   go test -c -o "$trees/$m.bin" ./ownx1
   go test -count=1 -timeout 180s -v ./ownx1 > "$out/$m.txt")
done
```

[March](evidence/final/march.txt), [base](evidence/final/base.txt), [main](evidence/final/main.txt), [feature](evidence/final/feature.txt), [plain](evidence/final/plain.txt) and the three candidates passed the seven ordinary and 21 scale outputs. The candidate `./ownx1` runs include all 24 named TestXA1 cases, with inapplicable branches identified in the [matrix](qualification.md). [Lazy B](evidence/final/lazy.txt) is a sensitivity test, outside the primary ranking.

## Focused execution checks

```sh
vmtests='^TestXA1Guard|^TestWaitForSubscriptionClosesOnce$|^TestHostAttempt(ScopeIdentity|ConcurrentLookupAndSettlement|CoordinatedScopeSettlement|SettlesBeforeGoexit|RetainedAcrossDebuggerCommands|RetainedAcrossPoolReuseAndRetry)$'
engtests='^Test(DebugCompletionPreservesOutputOnAfterHookFailure|MaterializationPreservesCallerContext)$'
racetests='^TestXA1|^TestWaitForSubscriptionClosesOnce$|^TestHostAttempt(RetainedAcrossDebuggerCommands|RetainedAcrossPoolReuseAndRetry)$|^Test(DebugCompletionPreservesOutputOnAfterHookFailure|MaterializationPreservesCallerContext)$'
for m in A B C
do
  (cd "$trees/$m"
   go test -v -count=1 -timeout 180s -run "$vmtests" ./pkg/vm
   go test -v -count=1 -run "$engtests" ./pkg/engine
   go test -race -count=3 -timeout 300s ./ownx1 ./pkg/vm ./pkg/engine -run "$racetests")
done
for m in lazy compact
do
  (cd "$trees/$m" && go test -race -count=3 -timeout 300s ./ownx1 -run '^TestXA1')
done
(cd "$trees/B" && go test -count=1 ./pkg/internal/ownership ./pkg/internal/materialization)
```

[Package controls](evidence/final/support.txt) and [lazy race checks](evidence/final/lazy-race.txt) passed. The following deliberately runs a second set of unchanged engine contracts. Require seven exact top-level failures per prototype to reproduce the observed incompatibility. A different selection or an unexpected success needs investigation.

```sh
legacy='^Test(SessionAfterRunFailurePreservesOutputAndResourceOwnership|SessionCustomCodecRetainsOwnershipHook|SessionBuiltinAdoptsStoredChildrenBeforeRootHook|SessionRunReturnsOutputWhenResultCleanupFails|SessionRunClosesNestedLiveValuesDiscoveredDuringEncoding|SessionMsgpackOutputAdoptsYieldedResourcesBeforeTraversalFailure|SessionCodecAdoptsResourcesAppendedBySuccessfulChildHook)$'
for m in feature A B C
do
  (cd "$trees/$m"
   go test -count=1 -run '^TestOutput' -timeout 90s -v ./pkg/engine > "$out/$m-output.txt"
   test "$(grep -c '^--- PASS:' "$out/$m-output.txt")" -eq 12
   if go test -count=1 -run "$legacy" -timeout 90s -v ./pkg/engine > "$out/$m-legacy.txt"
   then
     test "$m" = feature
     test "$(grep -c '^--- PASS:' "$out/$m-legacy.txt")" -eq 7
   else
     test "$m" != feature
     test "$(grep -c '^--- FAIL:' "$out/$m-legacy.txt")" -eq 7
   fi)
done
```

Follow [guard replay](traversal.md) for the original stock and helper cases, [provider replay](providers.md) with `trees` as above and [heap replay](heap.md) for the separate fresh-process and profile campaign. Guard replay builds its own temporary trees. Run the provider replay first if reusing shell variables. Browser skip is not browser qualification.

## Timings and analysis

The [campaign](testdata/campaign/main.go) uses separate test processes and opposing rotations. Keep each new output directory absent until its call. Each analysis reads the Go benchmark text files, validates complete process blocks and produces Markdown. The first analysis mode determines the denominator, independent of execution order.

```sh
go run testdata/campaign/main.go "$trees" "$out/ordinary" '^Benchmark(Ordinary|Scale)$' march base main feature A B C > "$out/ordinary.log"
go run testdata/campaign/main.go "$trees" "$out/matched" '^BenchmarkOrdinary$' plain A B C > "$out/matched.log"
go run testdata/campaign/main.go "$trees" "$out/density" '^BenchmarkManaged$' A B C > "$out/density.log"
go run testdata/campaign/main.go "$trees" "$out/deferred" '^BenchmarkManaged$/^Conditional$' B lazy C > "$out/deferred.log"
go run testdata/campaign/main.go "$trees" "$out/layout" '^Benchmark(Ordinary|Managed)$/^(Scalar|Host|Fixed|Overlap|Conversion|Aliases|Eager)$' C compact > "$out/layout.log"
go run testdata/stats/main.go "$out/layout" 14 C compact
go run testdata/stats/main.go "$out/ordinary" 14 feature march base main A B C
go run testdata/stats/main.go "$out/matched" 16 plain A B C
go run testdata/stats/main.go "$out/density" 18 B A C
go run testdata/stats/main.go "$out/deferred" 18 B lazy C
for m in plain A B C
do
  (cd "$trees/$m"
   go test -c -gcflags='github.com/MontFerret/ferret/v2/pkg/vm=-m=2' -o "$trees/$m.escape" ./ownx1 2>"$out/$m.analysis"
   grep -E '^pkg/vm/(xa_lifetime|cleanup_route|call_host|state|result).go.*(escapes to heap$|cannot inline (xInvoke|xPlain|callCachedHostFunction))' "$out/$m.analysis")
done
```

To check published numbers without recompiling any VM, use the recorded directories as inputs to the [analyzer](testdata/stats/main.go).

```sh
go run testdata/stats/main.go evidence/ordinary 14 feature march base main A B C | diff -u evidence/ordinary/table.md -
for series in matched control
do
  go run testdata/stats/main.go evidence/$series 16 plain A B C | diff -u evidence/$series/table.md -
done
for series in density managed
do
  go run testdata/stats/main.go evidence/$series 18 B A C | diff -u evidence/$series/table.md -
done
go run testdata/stats/main.go evidence/layout 14 C compact | diff -u evidence/layout/table.md -
go run testdata/stats/main.go evidence/deferred 18 B lazy C | diff -u evidence/deferred/table.md -
```

The seven-way ordinary run used the first integrated build. The first managed and unmanaged controls preceded the late compatibility fixes. Their raw outputs are kept under `ordinary`, `managed` and `control`. The integrated ordinary workload uses neither conversion nor a managed callback. The final `matched`, `density`, `layout` and `deferred` campaigns use corrected overlays. The earlier candidates are intermediate experiments, not separate historical releases. Rebuilding now uses the final overlays. The [earlier test logs](evidence/qualification/) and [regression failures](evidence/rejected/) are retained observations, not expected failures of the final overlay. The independent assessment, original comparison and all pinned production trees remain unmodified.
