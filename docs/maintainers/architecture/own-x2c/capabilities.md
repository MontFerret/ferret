# Capability compatibility matrix

Every row uses the alpha.64 declaration with its released method set
([`pkg/runtime`](https://github.com/MontFerret/ferret/tree/e48730424a7c1466c81b4fb34c826180b9c65be3/pkg/runtime),
byte-identical at the baseline `e11ab234`). The providers are in
[`experiments/fixture/providers.go`](experiments/fixture/providers.go) with
compile-time assertions against the released interfaces. They import only the
additive helper surface. The assertions are
[`TestCapabilityMatrix`](experiments/tier1/capabilities_test.go) and run on the
**unmodified** baseline VM. Each acquiring row is repeated at exhausted
capacity and must start no factory.

| Capability | Released method | Lends | Acquires independently | Refused before opening at capacity | Notes |
| --- | --- | --- | --- | --- | --- |
| KeyReadable | `Get(ctx, key) (Value, error)` | yes | yes | yes | Provider errors are returned unchanged. |
| KeyLookup | `Lookup(ctx, key) (Value, bool, error)` | yes | yes | yes | Present `None` and absent stay distinct. |
| IndexReadable | `At(ctx, idx) (Value, error)` | yes | yes | yes | |
| IndexLookup | `LookupAt(ctx, idx) (Value, bool, error)` | yes | yes | yes | Presence bit preserved. |
| Iterable | `Iterate(ctx) (Iterator, error)` | yes | yes, fresh cursor | yes | An `Iterate` that acquires nothing is a loan. No declaration interface. |
| Iterator | `Next(ctx) (value, key, error)` | yes | yes, per row | yes | Rows belong to the execution and outlive the cursor. `io.EOF` unchanged. |
| Queryable | `Query(ctx, Query) (List, error)` | yes | yes | yes | Live backing published. Nested `QUERY` on a result document and `QUERY COUNT` work. |
| Factory | `New(ctx) (Value, error)` | n/a | yes, external destination | yes | `REVERSE` on an external list. A later population failure releases the destination once. |
| Cloneable | `Clone(ctx) (Cloneable, error)` | n/a | yes | yes | Clone has its own duty. |
| Mutation | `Set`, `Append` with `ctx` | n/a | yes | yes | Publish, then fail or panic: the duty stays and is released once (`TestCX07…`). A producer that rolls back its own partial work restores capacity. |
| Observable | `Subscribe(ctx, Subscription) (Stream, error)` | yes | yes | yes | Partial grouped setup ends under one scope (`TestObservablePartialGroupSetup`). |
| Stream | `Read(ctx) <-chan Message`, `Close()` | yes | yes, payloads on the stream goroutine | refusal is reported in the message | `Close` settles the subscription's grant early. If the consumer never closes, the terminal does. |
| Codec, conversion | `sdk.Encoder[T].Encode(ctx, T)` and friends | yes | yes | yes | Acquire, then fail or panic (`TestCodecAcquiresBeforeFailureOrPanic`). Result conversion uses the result's own authority (`TestCX09…`). |
| Custom interface | Any method with a `context.Context` | yes | yes | yes | A third-party interface, no VM dispatch, no managed counterpart (`TestCX12ExternalCustomInterface`, [`extmod`](experiments/extmod/extmod.go)). |

## Compound operations

Operations that reach a capability indirectly, through shared runtime helpers.

| Operation | Unmodified VM | Patched VM |
| --- | --- | --- |
| `LENGTH` over a provider that counts remotely | Private scope inside the provider: nothing open at return. | Same. |
| `COUNT` over a fresh cursor | Cursor published, released at the terminal. Released at EOF if the producer settles its own grant. | Released when `COUNT` returns. |
| `TO_ARRAY` over a fresh cursor | As `COUNT`. | Released when the conversion returns. Rows that were acquired stay with the execution. `runtime.ToMap` carries the same bracket but was not exercised through FQL. |
| `REVERSE` and other `Factory` users | Destination published. Released once on a later failure. | Same. |
| `FOR` over a fresh cursor | Cursor published, released at the terminal. Three sequential cursors with room for two are refused. | Released at loop exit on exhaustion, early exit, read failure, body failure, panic and cancellation. Nested loops run within a limit of two. |
| `FOR` over a borrowed or published source | Never closed by the loop. | Never closed by the loop. A published self-iterator is traversed twice and closed once at disposal. |
| `WAITFOR EVENT` | Subscription closed once at wait exit. | Same. |

Patched-VM rows are [`TestFORTraversal`](experiments/tier2/tier2_test.go),
`TestCompoundConsumers` and `TestEnginePublicPath`. The last one goes through
the public `engine.Run` with an unchanged embedder.

## Genuine incompatibilities

These methods have no context or no error result, so they cannot acquire under
any context-based design. None of them acquires today.

| Method | Limitation | Consequence |
| --- | --- | --- |
| `Value.String`, `Hash`, `Copy`, `MarshalJSON` | No context. | A copy that needs a new backing resource goes through `Cloneable.Clone(ctx)`. |
| `Unwrappable.Unwrap`, `Resource.ResourceID`, debug info | No context. | Must stay pure. |
| `io.Closer.Close` | No context. | Release actions cannot acquire. This matches X2. |
| `Message.Value`, `Message.Err` | No context. | A payload is acquired by the stream before it sends the message. |
| `Stream.Read` | Context but no error result. | Works under execution-scoped authority, with refusal reported in the message. It would not work under strict per-callback revocation. |

Consumer cooperation is the other boundary. A third-party consumer that
traverses a capability and wants prompt release brackets it with `sdk.Scope`.
One that does not is still safe: the work is released at the terminal.
