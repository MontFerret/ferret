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

The SQLite probe deliberately ends access to borrowed memory at its documented boundary. A successful read of an invalid pointer would provide no evidence of a longer lifetime. Similarly, no experiment tries competing goja runtime use or forces a Java process exit to infer cleanup guarantees. Cancellation timing inside native callbacks, abandoned Go cleanup latency, actual peak retained heap, and per-call lock traffic remain unmeasured. [Applicability tests for OWN.R3](handoff.md#design-targets-and-discriminating-checks)
