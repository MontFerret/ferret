# Collection library contracts

The Collections group registers canonical unary `collections::count`,
`collections::count_distinct`, and `collections::reverse`, and binary
`collections::includes`. Their Go implementations live in `pkg/stdlib/collections`.
The same names remain available globally as deprecated compatibility aliases,
with identical signatures and behavior. Separate private forwarders attach
`@deprecated` replacement metadata without deprecating the canonical declarations;
deprecation does not produce compiler or runtime warnings. FQL argument validation
belongs here; collection construction and canonical equality remain runtime contracts.

## Counting read-only sources

`collections::count` and `collections::count_distinct` require only
`runtime.Iterable` in addition to the `runtime.Value` input contract. Read-only host values do not need collection
mutation, cloning, membership, equality, or ordering methods. Native ascending
and descending ranges are supported. Strings and non-iterable scalars remain
invalid counting inputs.

`collections::count` first checks the combined `Iterable` and `Measurable`
capability, then falls back to `Iterable`. This validates both requirements in one dispatch for
measured sources; `Measurable` alone is insufficient. It calls `Length` when available.
It does not create an iterator or retry a failed length operation by scanning.
Negative host lengths fail with `ErrInvalidOperation` without traversal; zero is
valid. Measurement forwards the context and propagates host errors without
additional cancellation polling.
Native ranges use this path, including propagation of range-length overflow.
A host length can perform I/O or take nonconstant time.

Without measurement, `collections::count` and its global alias traverse once.
Default calls use `runtime.ForEach`. In [managed execution](../architecture/own-x3a.md#managed-traversal-in-ownx3b),
count opens a scoped cursor and borrows the iterator through `runtime.ForEachIter`.
A fresh grant shares the execution limit and is released before count returns.
Declared and undeclared loans cost no slot and stay with the lender.
The same loan rules apply to Go `Count` with a request derived from a
registered VM callback, including a private SDK operation or an already
isolated iterator callback. Measurement and iteration receive an isolated
request. Only the original VM callback context can authorize a fresh scan.
An independent `sdk.Standalone` scope keeps the default count behavior.
The FQL bindings preserve the cleanup component for VM recovery. A Go
caller of `collections.Count` receives assigned failures directly. During
a work panic the managed reporter receives any close fault before the
original panic continues.
Checked increments return `ErrRange` before exceeding `runtime.Int`. No partial count is
returned after a failure. Scanning may consume a one-shot source, perform I/O,
or fail to terminate on an unbounded source.

`collections::count_distinct` always traverses yielded values. Objects contribute
values, not keys or key/value pairs. It uses `pkg/internal/valueset`: hashes select
candidates, and canonical equality resolves collisions. Equivalent Int/Float
values share a distinct entry, Duration equality remains strict, and host
equality failures propagate. Stored references are borrowed, never cloned or closed.

## Membership and traversal ownership

`collections::includes` dispatches to string handling first, then
`runtime.Containable`, then an iterable scan. String needles retain textual
conversion, so `collections::includes("123", 123)` is true; the separate string
`contains` remains strict. Object membership searches values. A matching key alone
is insufficient.

In managed VM calls, delegated `Contains` and membership scans receive
isolated requests even inside `sdk.WithPrivate`. As with `count_distinct`,
this isolation leaves the scan's cleanup rules unchanged.

Membership scans use `runtime.ForEach`, which follows the producer's cursor
declaration: a borrowed grant is never released and a fresh grant is settled
exactly once on exhaustion, early match, failure or panic. An undeclared
closable iterator is still released once by the traversal until Task 2.7e.
Iterator creation failure acquires no cleanup obligation. Traversal/equality
and close errors are joined, including a close failure after a match. Sources
and yielded values remain borrowed. Delegated `Contains` owns its own internal
resources.

During managed VM execution, implicit scans and delegated membership
receive the isolated request. A borrowed iterator cannot use `Next` to
open a fresh cursor on the caller's account. This preserves capacity for
later registered calls. The legacy release rule for undeclared membership
iterators still applies.

Counting and membership propagate context without polling, following the
[stdlib cancellation policy](README.md#context-cancellation).
Cancellation during EOF or cleanup does not independently turn success into an
error; errors returned by hosts and cleanup still propagate. Hosts own cancellation
of their blocking work. The VM observes execution cancellation when control
returns to a safepoint. An unbounded host scan that ignores context may never
return control. Global iterator and equality semantics are unchanged.

## Reversal and destination ownership

String reversal reverses Unicode code points, not grapheme clusters. List
reversal obtains length, opens the source's destination, reads descending indexes, and
checks every append error. It propagates context to each host operation without
polling before transferring the completed destination.
Negative host lengths fail before construction. It returns
the same implementation family with the source's
relevant configuration. Only the outer list is new; element references remain
shallow and the source is unchanged. Non-list iterables are not materialized.

The [factory](../architecture/runtime.md#collection-construction-and-migration)
owns failed construction. `runtime.BuildCollection` uses the declared opener
or falls back to `New`. After a successful open, an access or append failure,
cancellation error or panic rolls back a closable destination once. The work
failure precedes cleanup errors. The source and its elements stay borrowed.

During [managed construction](../architecture/own-x3a.md#managed-collection-construction-in-ownx3d)
both `collections::reverse` and `reverse` isolate the request starting at
`Length`. A declared managed destination occupies one slot from before the
opener until rollback or eventual disposal. A plain destination works even
at capacity.

## Verification and compatibility

Package tests use minimal read-only sources, configured lists/maps, deterministic
cancellation hooks, and closable iterators. Tests assert exact cleanup counts,
joined error identity, shallow references, and independent destinations. VM
contracts run at None, Basic, and Full optimization; API analyzer tests verify
capability types and arities. Benchmarks cover measured counting, distinct scans,
membership dispatch, and native/custom reversal, with new iterable-only counting
reported separately from previously supported paths.

Context-sensitive benchmarks also cover empty, singleton, small, and larger
inputs with Background, cancellable, deadline, and layered contexts. Reused
contexts exclude setup and first `Done` access; fresh contexts include creation,
the collection operation, and cancellation. Keep these measurements separate:
first access to a cancellation channel can allocate in downstream components.
Stdlib loops carry no cancellation checkpoints or polling bookkeeping.

The Factory rename intentionally breaks Go implementers of List and Map; existing
FQL names and arities are retained. Counting accepts additional read-only inputs,
and global reverse now preserves custom list implementations. `arrays::reverse`
and `is_empty` are outside this migration.
