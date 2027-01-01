# OWN.X3e.3 · Resource lifetimes in managed runs

**Recommendation for OWN.X3f.** Keep the [current contract](own-x3a.md)
and use the [file examples](resource-ownership-examples.md#choose-a-file-lifetime)
to guide module authors. The bounded review below found no production
producer proven safe to change and no demonstrated need for a new SDK
operation. These counts measure live backings. They establish no CPU, heap
or throughput improvement. Managed ANY and the historical +3.27% nested
traversal hold remain open.

## Same work, different release points

The [integration tests](../../../test/integration/vm/lifetime_test.go)
compile this query at None, Basic and Full. Each successful call opens an
independent backing, reads one byte and returns 65.

```fql
RETURN FOR i IN 1..256 RETURN workx(i)
```

| Acquisition | Limit | Calls | Opens | Peak live | Live at return | Final closes |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Private per call | 256 | 256 | 256 | 1 | 0 | 256 |
| Publish, save no view | 256 | 256 | 256 | 256 | 256 | 256 |
| Publish, save every view | 256 | 256 | 256 | 256 | 256 | 256 |
| Private per call | 1 | 256 | 256 | 1 | 0 | 256 |
| Publish, second call refused | 1 | 2 | 1 | 1 | 0 | 1 |

The last row returns `sdk.ErrResourceLimit` and no result. The second
factory never starts. The first release precedes the failed return.
All successful rows return the same 256 integers. The tests also run at
N = 4. The [observer](../../../test/integration/vm/lifetime_probe_test.go)
records identities and release order without keeping extra views alive.

With N opens in **one host call**, a private scope per open peaks at one.
A single scope around the batch peaks at N. Both settle before control
returns from their respective `WithPrivate` calls. A disposable control
used the outer context inside the private callback. Rows and final totals
still matched, but the first backing survived scope exit and the peak rose
to N at both sizes and all three optimization levels.

## Producer review

The audit followed registered callbacks in this repository's opt-in raw
`vm.Run` path. The SDK hooks for fresh acquisition and transfer have no
production host callers here. The four registered builders below can
publish destinations supplied by a provider. The tests exercise those
production functions with synthetic providers. External modules and
their factories remain unknown.

| Producer or example | Owner and evidence of escape | Earliest safe and observed release |
| --- | --- | --- |
| [Private file read](../../../pkg/sdk/file_lifetime_examples_test.go) | The operation owns the file. Only the byte leaves. | After reading, at private scope exit. The next open can use the same slot. |
| [Published file and loan](../../../pkg/sdk/file_lifetime_examples_test.go) | The isolated scope owns the returned file. A separate file belongs to the caller. | Scope disposal closes the publication. The lender can still read the loan and closes it after use. |
| [Retry setter](../../../test/integration/vm/ownership_test.go) | The run publishes A before a failing setter saves its copy in an array. Retry opens B. The first result owns both, then adds C during failed conversion. | First result disposal attempts C, B, A once. The setter's copy survives retry, scalar 7, VM reuse and VM close. It fails to read after disposal. |
| [Reverse](../../../pkg/stdlib/collections/reverse.go) and [shuffle](../../../pkg/stdlib/random/shuffle.go) | The source supplies a list destination. A host can retain the returned list and return 19. | After successful publication the raw result owns disposal. Both destinations survive VM close and release once on result close. |
| [Merge](../../../pkg/stdlib/objects/merge.go) and [deep merge](../../../pkg/stdlib/objects/merge_deep.go) | The first map supplies the destination for both variadic and list arguments. The host saves the actual map. | The same disposal rule holds in all four cases. The host can still read the merged field after VM close. |

The [builder checks](../../../pkg/vm/managed_builder_lifetime_test.go)
compare the saved object with the opened destination. The legacy names
`reverse`, `merge` and `merge_recursive` delegate to these same builders.
The [overlap control](../../../pkg/vm/managed_construction_overlap_test.go)
passes the list to `acceptx` before returning 19. Disposal releases the
two later publications first and the destination last. A failed append
instead rolls back the destination before subscription and cursor cleanup.
Plain destinations carry no managed charge.

Publishing a file used only for detached data is avoidable in the
synthetic comparison. No contract violation was observed in these cases.
Before recommending a producer change, identify every possible escape and
demonstrate earlier release on that producer with equivalent values,
valid alias reads, error and retry behavior, and one release per owned
backing. A scalar result alone cannot prove this.

## Replay

Run from the repository root with Go 1.26.9 and 1.27.4. Repeat each
`go test` command with `-race`. Check named outcomes and exit status.

```sh
export GOWORK=off GOFLAGS=-p=2 GOMAXPROCS=2
go test -count=1 -v -run '^TestManaged(Lifetime|CopiedRetryHandoff|RetryHandoff)$' ./test/integration/vm
go test -count=1 -v -run '^TestManaged(BuilderLifetime|ConstructionOverlap|PrivateRecovery)$' ./pkg/vm
go test -count=1 -v -run '^Test(FileLifetimes|ResourceAuthoringExamples)$' ./pkg/sdk
```

The 45 lifetime cases, six copied handoffs, six builder cases and SDK
example test are separate from the [108 flow cases](own-x3e2.md#replay)
and [258 inventory variants](own-x3e-coverage.md#reading-the-report).
The external file probe covers the last four rows of the table at all
three levels. It requires 256 spare descriptors. OS open failures leave
that observation inconclusive. Routine CI uses instrumented backings for
the large runs.
