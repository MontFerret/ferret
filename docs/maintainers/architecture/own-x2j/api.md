# Compatibility in two directions

[X2f checker and partner runs](evidence/api/official.log) · [Independent comparison](evidence/api/surface.log) · [Full inventories and deltas](evidence/api/surface/) · [Invocation status](evidence/api/status.log) · [Contrib traces](providers.md)

| Compiled surface | Before | G | Same | Added | Removed | Changed |
|---|---:|---:|---:|---:|---:|---:|
| [alpha.64 → G](evidence/api/surface/eight-alpha-to-G.tsv.gz) | 1,733 | 1,759 | 1,730 | 29 | 3 | 0 |
| [P → G](evidence/api/surface/eight-P-to-G.tsv.gz) | 1,837 | 1,759 | 1,718 | 28 | 106 | 13 |
| compat/runtime/core from either reference | 61 | 61 | 61 | 0 | 0 | 0 |

The historical eight are the root, pkg/runtime, pkg/sdk, pkg/module, pkg/vm, pkg/engine, pkg/encoding and uapi. B0 matched alpha's export digest. X in the unmodified [X2f checker](https://github.com/MontFerret/ferret/blob/bf7fc3f25af78b77f440b6dac0f16007ea09a05f/docs/maintainers/architecture/own-x2f/cmd/api/main.go) points to G. [The extension](cmd/surface/main.go) reads each compiled export with go/types and fails on import errors. It counts exported names, struct fields, aliases, functions including generic signatures, plus value [0] and pointer [1] method sets. Non-generic function result names are normalized. A supplementary [type comparison](evidence/api/surface/eight-P-to-G-typeinfo.tsv.gz) checks alias targets and type parameter constraints separately. Counts are checker keys, including duplicate method appearances. Signatures may name an alias whose target changed without expanding it. This comparison does not prove semantic equivalence, ABI, docs, struct literals using positional fields or packages beyond the stated sets.

### Released result callers

[One consumer](testdata/api/released_test.go) and [common backing](testdata/api/common_test.go) compile and close each duty once on [alpha](evidence/api/alpha-released.log) and [P](evidence/api/P-released.log). [Compilation on G](evidence/api/G-released.log) rejects all three references.

| Removed entry | [G replacement exercised](testdata/api/g_author_test.go) |
|---|---|
| (*vm.Result).AdoptValue | Preserve the value separately and offer its own exclusive claim via vm.TransferToResult before materialization. An arbitrary Value alone cannot confer ownership. |
| (*vm.Result).AdoptCloser | Transfer an existing fresh duty with sdk.NewGrant(closer.Close). Keep exactly one grant per physical duty and let the source retain refused offers. |
| vm.Materialized[T].Closers | Use vm.MaterializeContext and register at actual acquisition with sdk.Acquire, or transfer an existing grant to the conversion context. |

[G execution](evidence/api/G-g_author.log) accepted two transfers and a third publication at conversion. A fourth transfer was refused before acceptance. Conversion failed with its original cause. All four backings still read. The raw result retained the first three until Close, which attempted each once across two calls. Only the original producer released the fourth. Legacy Materialize adopts returned extras only on success. Explicit acceptance has an earlier commitment point. A compatibility bridge cannot simply mint independent grants for every visited alias or hide a capacity refusal behind a void method.

### P authors and ordinary callers

* P → G removes 86 runtime, 17 SDK and three VM entries. It adds 5, 20 and 3 respectively. All 13 signature changes are runtime.Function and Function0–4 plus sdk.Acquire, Bind and Bind0–4. The [P producer](testdata/api/p_author_test.go) registers a typed Bind0 as a native function and uses a canonical Acquisition. [P accepts the source](evidence/api/P-p_author.log) but VM, compat wrapper and direct AcquireHost refuse authority with zero factory starts. [G rejects it](evidence/api/G-p_author.log), including CallContext, ManagedResource, Acquisition, StreamGrant, BorrowedStream and AcquireHost. The compiled inventory establishes the Acquire signature change independently of earlier undefined names.
* The released [ordinary partner](https://github.com/MontFerret/ferret/blob/bf7fc3f25af78b77f440b6dac0f16007ea09a05f/docs/maintainers/architecture/own-x2f/testdata/partner/ordinary_test.go) returns 42 on alpha, B0 and G. [P fails to compile](evidence/api/P-ordinary.log) at Bind1 and Bind because it requires runtime.CallContext. G also passed the catalog and optional-method controls. P's [compat.WrapFunction](https://github.com/MontFerret/ferret/blob/6c656a22056df37da4103596ba31510b4801c0f6/compat/runtime/core/core.go#L266-L308) creates a direct, rejecting call context. G passes the context through. The adapted G author refused an ordinary parent but accepted a Standalone parent through the same compat seam. Both UnwrapFunction implementations forward an incoming callback context into the legacy signature.
* An [unchanged closer-only producer](testdata/api/unchanged_test.go) compiled on [alpha](evidence/api/alpha-unchanged.log), [P](evidence/api/P-unchanged.log) and [G](evidence/api/G-unchanged.log). All three failed the proposed cleanup assertion. One fresh element in a returned array remained readable after raw result close, zero attempts. Its ordinary loan and opaque borrowed wrapper stayed usable. There was no encoder. Alpha vm.go:766–769 and [P](https://github.com/MontFerret/ferret/blob/6c656a22056df37da4103596ba31510b4801c0f6/pkg/vm/vm.go#L773-L776) retire element tracking on array insertion, removing the key in state.go:568. G never acquired it. This is a shared limitation of the tested route. The **direct root** TestRunResultKeepsReturnedDirectCloserAliveUntilClose [passed B0, failed G and passed full MG](evidence/baseline/join/cases.tsv). Legacy hooks and discovery create other silent differences [at encoding](routes.md#output-and-codecs).
* [G's explicit producer](evidence/api/G-g_author.log) opens once in the native path, invalidates the backing once on disposal and leaves both borrows usable. The compat control separately opened and released once. [P stream grants](https://github.com/MontFerret/ferret/blob/6c656a22056df37da4103596ba31510b4801c0f6/pkg/runtime/stream_grant.go#L8-L45) express loans but actual [dispatch](routes.md#streams-and-grouped-waits) bypasses them. Deleting the declaration would lose an existing author choice.

### Minimal change in the test producers

The P [SDK](https://github.com/MontFerret/ferret/blob/6c656a22056df37da4103596ba31510b4801c0f6/pkg/sdk/acquire.go#L11-L32) requires a stable managed identity, Close through that handle and factory-owned partial cleanup. The G example registers the independent release at opening. The snippets omit counters. The files above contain the compiled versions.

```go
// P, ctx is runtime.CallContext
return sdk.Acquire(ctx, func() (*managed, error) {
    b := opened()
    return &managed{b, r.NewAcquisition(b.Close)}, nil
})
```

```go
// G, ctx is context.Context
return sdk.Acquire(ctx, func(context.Context) (*backing, func() error, error) {
    b := opened()
    return b, b.Close, nil
})
```

On G return a rollback action for partial work on error. Protect unreturned work locally on panic. A Go-only closer that previously needed AcquireHost still needs a suitable runtime view to enter FQL. A published action does not replace every managed alias, stream or destination protocol.

### Order requiring maintainer approval

1. Choose the supported P and release surfaces, deprecation window or version boundary, callback authority, error and refusal rules. Go has no overload for the two Acquire signatures. A separately named opt-in path or coordinated version change requires a design decision.
2. Preserve and test SDK binding, direct calls and managed identity first. Then qualify compat, native, stream, cursor and destination adapters with a single release authority per action. Verify both old and new consumer modules.
3. Migrate cooperating producers, then raw result users, materializers, codecs and retained consumers with explicit transfer on success. Audit shared-page and downstream obligations before enabling new behavior. Retire legacy tracking only after one owner covers every active path and downstream packages pass. No change or removal has approval here.
