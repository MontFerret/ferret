# Reproducible experiments and observations

Measured 2026-12-10 on macOS 26.7.3 (25G342), darwin/arm64, Apple M2 Max, Go 1.27.4. Native probes used the Lua 5.4.8 and SQLite 3.50.4 release sources, Apple clang 21.0.0 and Java 21 bytecode on Eclipse Temurin 21.0.3+9-LTS. The Java compiler source reading uses the SE 21 GA tag. The observed runtime is a later patch. The [registry](evidence.md) identifies exact revisions. The [nested module](probes/go.mod) and [checksums](probes/go.sum) isolate these dependencies from Ferret.

## Go embedding experiments

Starting at the repository root, run:

```sh
cd docs/maintainers/architecture/own-r2/probes
go version
GOWORK=off go mod verify
GOWORK=off go test -mod=readonly -count=1 -v ./...
GOWORK=off go test -mod=readonly -race -count=1 ./...
GOWORK=off go vet -mod=readonly ./...
GOWORK=off go test -mod=readonly -run '^$' -bench . -benchmem -benchtime=300ms -count=5 -cpu=1
```

| Probe | What the assertions distinguish | Local observation |
| --- | --- | --- |
| [TestStarlarkLifetime and TestGojaLifetime](probes/lifecycle_test.go) | One registered callback conditionally returns a shared borrow or opens a file. Two guest calls each return the borrow, a distinct acquired file, and a closure aliasing that acquisition. | All identity checks passed. After producer exit the host used the retained closure. The host explicitly closed the first file. The sibling acquisition and shared borrow still admitted Stat. |
| Same tests, failure path | Third acquisition succeeds, guest raises an error before publishing a result. A host-held witness keeps the wrapper reachable for inspection. | Both reported the intended error. Zero close calls had reached the third file, and it was still usable. The host performed rollback. This tests deterministic cleanup at the boundary, not GC after dropping the last reference. |
| Same tests, context path | Starlark reads context through Thread.Local. The goja runtime's host closure captures an existing Go context. Both retain a reference past the callback. | Host cancellation was visible through the retained reference. No ongoing task or new acquisition authority follows from that observation. |
| [TestStarlarkIteratorExit](probes/disposal_test.go) | A host iterable creates an iterator. Its Done counter distinguishes finishing the traversal from closing the source. | The counter was one after break and one after guest failure in separate runs. |
| [TestConcurrentFileClose](probes/disposal_test.go) | Two goroutines issue Close on one actual os.File, starting from the same barrier. | One success, one error matching os.ErrClosed. Race detection passed. This result is specific to os.File. |

The lifecycle tests use real file descriptors. A safety cleanup registered with the Go test harness only closes a file still open at test teardown. Assertions run before that cleanup. Neither guest interpreter receives a host map of resources to settle. Independent reclamation in these cases is supplied by the host and distinct acquisitions. [File fixture](probes/handle_test.go) · [iterator fixture](probes/iterator_test.go)

## Ordinary-call and representation controls

The guest always calls `host(1)` through a precompiled function. Each interpreter uses one callback signature and one switch in every case. Setup, including context construction and creation of the prewrapped borrow, is outside the timed loop. Results escape to a typed sink. The new-handle case constructs a Go wrapper with no open descriptor. This separates representation cost from OS I/O and disposal. The wrap-existing control converts the very same pointer on each call. In Starlark it already implements Value. In goja it goes through ToValue. [Benchmark source](probes/calls_test.go) · [all 50 samples](benchmark.txt)

| Runtime and path | ns/op, median of 5 | B/op | allocs/op | Δ allocs vs same runtime scalar |
| --- | ---: | ---: | ---: | ---: |
| Starlark-Go scalar | 96.1 | 48 | 2 | 0 |
| Existing context | 106.5 | 48 | 2 | 0 |
| Prewrapped borrow | 95.5 | 48 | 2 | 0 |
| Wrap existing | 96.4 | 48 | 2 | 0 |
| Fresh handle | 107.1 | 80 | 3 | +1 |
| goja scalar | 250.7 | 192 | 2 | 0 |
| Existing context | 253.6 | 192 | 2 | 0 |
| Prewrapped borrow | 242.1 | 192 | 2 | 0 |
| Wrap existing | 436.6 | 520 | 7 | +5 |
| Fresh handle | 447.9 | 552 | 8 | +6 |

Within each case the five samples agreed on bytes and allocations. In goja, +5 allocations/op came with conversion of an existing pointer, *before* creating a fresh host object. In both interpreters the fresh host object added 32 B/op and one allocation beyond wrap-existing. This comparison identifies a cost of this specific representation and adapter. It cannot separate every frame, stack growth, compiler escape or GC effect. Reported allocs/op is a whole-number average and can hide rare allocations. It also gives no measure of synchronization. The source traces identify operations and their purpose. Local timings include a mode switch and guest/host call overhead, have no ownership-enabled Ferret baseline, and do not rank the two runtimes.

## Native boundary probes

From the same `probes` directory, the following commands download exact source releases and place all build products in a temporary directory. These commands reproduce the macOS build. Run with assertions enabled.

```sh
r2_tmp=$(mktemp -d)
curl -fsSL https://www.lua.org/ftp/lua-5.4.8.tar.gz -o "$r2_tmp/lua.tar.gz"
curl -fsSL https://www.sqlite.org/2025/sqlite-amalgamation-3500400.zip -o "$r2_tmp/sqlite.zip"
(cd "$r2_tmp" && shasum -a 256 -c <<'SUMS'
4f18ddae154e793e46eeab727c59ef1c0c0c2b744e7b94219710d76f530629ae  lua.tar.gz
1d3049dd0f830a025a53105fc79fd2ab9431aea99e137809d064d8ee8356b032  sqlite.zip
SUMS
)
tar -xzf "$r2_tmp/lua.tar.gz" -C "$r2_tmp"
unzip -q "$r2_tmp/sqlite.zip" -d "$r2_tmp"
make -s -C "$r2_tmp/lua-5.4.8" macosx -j4
"$r2_tmp/lua-5.4.8/src/lua" native/close.lua
javac --release 21 -d "$r2_tmp" native/CloseOrder.java
java -cp "$r2_tmp" CloseOrder
sqlite_src="$r2_tmp/sqlite-amalgamation-3500400"
clang -O2 -I"$sqlite_src" native/results.c "$sqlite_src/sqlite3.c" -o "$r2_tmp/results"
"$r2_tmp/results"
```

| Probe | Observed output or assertion | Interpretation |
| --- | --- | --- |
| [Lua closing](probes/native/close.lua) | `second/body failed,first/close failed,suspended/nil`. Two forced collections added no fourth event. | Reverse close order, changed error passed to next closer, explicit close of a yielded coroutine. Dropping a different suspended coroutine did not invoke its lexical closer in this run. |
| [Java closing](probes/native/CloseOrder.java) | `close b / [close a] / [b, a]`. `body / [close b, close a] / [b, a]`. `acquire / [close a] / [a]` | Successful body, failing body, failing second initializer. Checks assert primary failure, suppressed list and close order independently. |
| [SQLite results](probes/native/results.c) | `3.50.4: busy with live children, sibling readable, copy=one, constraint at finalize` | Two statements shared a parent. Closing the first preserved the second. Copied data survived connection close. Finalize could repeat the preceding step's constraint failure. |

The SQLite probe deliberately ends access to borrowed memory at its documented boundary. A successful read of an invalid pointer would provide no evidence of a longer lifetime. Similarly, no experiment uses one goja runtime concurrently or forces a Java process exit to infer cleanup guarantees. Cancellation timing inside native callbacks, abandoned Go cleanup latency, actual peak retained heap, and per-call lock traffic remain unmeasured. [Applicability tests for OWN.R3](handoff.md#design-targets-and-discriminating-checks)

## OWN.R2a focused corrections

The correction used Go 1.27.4 on darwin/arm64 with CGO enabled and no active Go workspace. The historical audit and upstream tests below predate the correction. The fresh executions are recorded separately from the original research. The Go and goja source and upstream test files used for the race runs match the Git blobs at the revisions in [G](evidence.md#g3) and [J](evidence.md#j3). The cached API source also matches the pinned blob in [F4](evidence.md#f4).

### Historical Ferret result and output replay

Run from the repository root with both historical revisions available. The commands extract the audited source and overlay only the existing VM audit fixture in a temporary directory.

```sh
r2a_history=$(mktemp -d)
mkdir "$r2a_history/ferret"
git archive 8a2f8ac06c404919aff0ca89d48bde1334ccfcca | tar -xf - -C "$r2a_history/ferret"
git show bfdc98015dc8ee29e5aaebf5d4d58fa693d6df8b:docs/maintainers/architecture/resource-ownership-evidence/vm_test.go.txt > "$r2a_history/vm_test.go"
python3 - "$r2a_history" <<'PY'
import json
from pathlib import Path
import sys

scratch = Path(sys.argv[1])
overlay = {str(scratch / "ferret/pkg/vm/resource_ownership_audit_test.go"): str(scratch / "vm_test.go")}
(scratch / "overlay.json").write_text(json.dumps({"Replace": overlay}))
PY
(
  set -e
  cd "$r2a_history/ferret"
  export GOWORK=off GOTOOLCHAIN=local CGO_ENABLED=1
  go test -mod=readonly -race -overlay="$r2a_history/overlay.json" -count=1 -v \
    -run '^TestOwnershipAuditVMOverlappingResults$' ./pkg/vm
  go test -mod=readonly -race -count=1 -v \
    -run '^(TestExecutionMaterializeAndCloseSeparatesErrors|TestOutputPresenceTransferAndOutcomes|TestOutputConsumeBorrowingPresenceAndConsumerFailure|TestOutputCloseCancelsAndWaitsForBorrowedCallback|TestOutputCloseWaitsForCommittedFinalization)$' \
    ./pkg/engine ./pkg/engine/internal/session
)
```

| Check | Fresh observation |
| --- | --- |
| Raw results, distinct acquisitions | Across None, Basic and Full, both handles were usable after VM close. Closing the first raw result left the second usable. Each result released its own handle once. |
| Raw results, same physical handle presented as newly acquired twice | Across all three levels, closing the first raw result made the handle unusable through the second. The fixture recorded close attempts at `first-result` and `second-result`. The passing assertions reproduce the historical defect. |
| Native materialization and output | Both materialization cases released the result once and kept encoding and cleanup outcomes separate. Collection transferred the encoded content. The active callback kept readable bytes after external close requested cancellation. The external closers waited and observed the recorded cleanup error. The separate finalization control and the reentrant Collect admission control passed. |

The two raw outcomes reproduce the independent historical observations. The synchronous consumer self-close restriction comes from the pinned public contract. The focused tests exercise external close and reentrant consumption within that contract. [Raw and encoded lifetimes](evidence.md#f3) · [Public callback contract](evidence.md#f4)

### Goja runtime affinity

Run from the nested `probes` module. The module version and checksum pin the upstream source. The first test runs in the pinned goja module so its own test dependencies apply.

```sh
export GOWORK=off GOTOOLCHAIN=local CGO_ENABLED=1
go mod download github.com/dop251/goja
r2a_goja=$(go list -mod=readonly -m -f '{{.Dir}}' github.com/dop251/goja)
(
  set -e
  cd "$r2a_goja"
  go test -mod=readonly -race -count=1 -v -run '^TestSharedDynamic(Object|Array)$' .
)
go test -mod=readonly -race -count=1 -v -run '^TestGojaRejectsForeignObject$' .
```

The two upstream tests passed under the race detector with separate runtimes and synchronized Go handlers. The new negative control accepted an ordinary object in its own runtime and observed the runtime transition error from the second. Null prototypes and the handler concurrency obligation follow from the pinned constructors. The host supplies any policy for the lifetime of an external resource behind the handler. [Pinned source and tests](evidence.md#j3) · [Negative control](probes/lifecycle_test.go)

### Database SQL RawBytes

With Go 1.27.4 and the [pinned database/sql source](evidence.md#g3), run:

```sh
GOWORK=off GOTOOLCHAIN=local CGO_ENABLED=1 go test -race -count=1 -v \
  -run '^TestContextCancelDuringRawBytesScan$' database/sql
```

All four modes passed under the race detector. The test checks the retained read lock during a successful `RawBytes` borrow, reads the bytes while cancellation may be active, and checks that the lock is released after iteration stops. This identifies the synchronization boundary. The experiment supplies no timing estimate for a Ferret borrow or host invocation. [Cost and Ferret applicability](systems.md#go-and-the-standard-library)
