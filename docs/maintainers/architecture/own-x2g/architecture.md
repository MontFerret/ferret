# Admission and storage

## Stage A transition argument

The run starts idle only with a fresh policy. A resumed ledger starts active, even
at zero occupancy. No transition restores idle. The ledger pointer is always
protected by the root mutex. Empty fast paths inspect only the atomic state and
immutable limit.

| Operation | Ordering |
| --- | --- |
| First acquisition or transfer | After request checks under the root mutex, contend for idle → active. If an empty seal won, return expired before allocating or invoking. Otherwise retain the mutex through ledger installation, path activation and charging. A refused charge may leave the root active. |
| Admitted work | Before the factory starts, publish the ledger, busy count and pending references on both paths by unlocking. Commit rechecks liveness and cancellation. A losing commit retains its charge and references through rollback. Checked transfer claims the source record by CAS and links it before unlocking, or leaves custody with the winner. |
| Stop | Idle → empty-stopped seals admission. An active stop serializes on the mutex, then seals. Neither path promises settlement. The VM still unwinds its guards after Stop. |
| Detach or End | CAS idle or empty-stopped → ended hands the exact limit to one caller. Concurrent empty disposers cannot win it twice. Otherwise use the locked drain, joining pending work, children and cleanup before taking publications. A contender observing a completed drain receives no policy. |
| Result | Close and admission for conversion or transfer still serialize on the result mutex. Close returns busy during a callback. Both conversion routes share one attempt. BeginResult marks result custody before any reservation, including after an empty handoff. The outgoing policy returns before busy clears. |
| Disposal | Competing private-scope drains wait for the active drain. Root and result disposal detach publications once. The caller taking custody waits for their release callbacks and receives their errors. A concurrent repeated disposal may return before that cleanup finishes. |

Provider methods and physical callbacks stay outside ownership locks. A retained
context always leads to its original root. An idle child can still finish by CAS,
and a later admission through an unused child checks its expired ancestors.

## Stage B layout and escape

The [fixed-path generator](main.go) changes only root admission and disposal.
The [compact layout](compact.go) also changes the two fresh constructors'
call sites and the VM traversal carrier. On this arm64 build the measured
layouts are as follows. Sizes precede allocator rounding.

| Object | X | R | G |
| --- | ---: | ---: | ---: |
| Standalone or embedded boundary | 56 | 56 | 48 |
| Complete root including its boundary | 56 | 56 | 64 |
| VM traversal including iterator | 112 | 112 | 96 |
| Iterator / guard entry / result | 48 / 40 / 48 | 48 / 40 / 48 | 48 / 40 / 48 |
| Account / node / record | 88 / 48 / 48 | 88 / 48 / 48 | 88 / 48 / 48 |

In G the parent context (16), structural parent (8), node (8) and root-only
metadata pointer (8) occupy the first 40 bytes. The state word and two flags
fit in the last eight. Only the root points to the mutex and full-width int
limit coallocated beside it. Its self-reference does not extend lifetime
past the last external reference. The unpooled allocation stays in the same
64-byte class. A child needs no reference to that metadata beyond the existing
upward chain. Its destination flag replaces the previous child limit sentinel.
The immutable result flag is set by BeginResult, even for a fresh result.
The experimental default stays 256.

The VM uses the address of its one embedded child directly. Initialization
still requires managed authority, nests under the last enclosing guard and
precedes Iterate. Unwind zeroes the entire iterator before ending the scope.
The retained guard can keep its context ancestry, but the carrier holds no
second pointer, extra backing buffer or released iterator payload. A general
host may retain the context. Neither the child nor the carrier can be reset
for the next operation. See the [X audit](evidence/probe-X.txt),
[R audit](evidence/probe-R.txt) and [G audit](evidence/probe-G.txt).

### Development record

1. The [baseline](evidence/screen-X.txt) and [R screen](evidence/screen-R.txt)
   justified carrying R forward for paired testing. Its root avoids both lock
   acquisitions on an empty VM run. It retains the result mutex and both
   allocations. The extra result Root read in the audit is absent in timing.
2. [The first field order](evidence/padding/compact.go.txt) placed a bool
   before the atomic word. [The layout probe](evidence/padding/probe-G.txt)
   found a 56-byte child, 72-byte root and 104-byte carrier. Grouping the flags
   after the word avoids the additional padding.
3. With the [corrected order](evidence/inline/compact.go.txt) the original
   combined constructor tipped the unchanged standalone wrapper above the
   inlining budget. [Compiler diagnostics](evidence/inline/caller.txt) showed
   cost 82 against 80 and the escaping method value. The destination preflight
   counted 14 allocations. [A literal alone](evidence/inline/literal.txt) still
   cost 83. Fresh SDK and VM callers now enter the same small internal
   BeginFresh constructor. Begin also uses it before restoring a policy.
   No fixture or public signature changed. The [G screen](evidence/screen-G.txt)
   returned to 13 destination allocations.
4. These were corrections within the root/child split. No replacement design
   or alternative custody protocol was attempted. Superseded builds and
   checks are preserved under [padding](evidence/padding/) and
   [inline](evidence/inline/). Short screens and two-iteration preflights
   support development decisions only.

The [X escape report](evidence/escape-X.txt) and [G escape report](evidence/escape-G.txt)
show heap escape for the root, general child and traversal. The
[compiled callers](evidence/calls.txt) show the general path into Open,
the subsequent indirect provider calls and allocation sites. The
[fixture compiler report](evidence/fixture.txt) records the standalone
wrapper decisions. These observations establish the measured call shape.
They do not assign individual nanoseconds to locking or dispatch.
