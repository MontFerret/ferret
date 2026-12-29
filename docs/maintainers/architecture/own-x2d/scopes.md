# Exact private scopes

A generic consumer cannot know whether `Iterate`, `New` or another capability
call will acquire until the producer runs. Private cleanup must still be
attributed to the right operation and end at the right boundary. OWN.X2c left
this open: the exact mechanism cost an allocation per traversal, and the cheap
mechanism was not exact.

## The constraint

The only channel from a consumer to a producer that every released signature
already has is the `context.Context` parameter. An exact attribution therefore
needs one distinct context object per private lifetime, and the producer must
receive that object. Everything else the brief excludes: acceptance-sequence
windows, goroutine-local or current-operation state, unsafe context
inspection, reusable authority tokens, counterpart interfaces, and inference
from cursor identity or closability.

So the question is not whether a scope object exists. It is where its memory
comes from and what its empty path costs.

## Alternatives

All four are exact. They differ only in footprint and placement, and the
running program selects one with `OWNX2D_SCOPE`, so they are measured on the
same binary.

| ID | Representation | Where the 48 bytes come from |
| --- | --- | --- |
| S0 | The OWN.X2c reference footprint: authority and an eagerly reserved private set in one object | Its own 112-byte allocation, everywhere |
| S1 | Slim scope: authority only, private set created by the first reservation | Its own 48-byte allocation, everywhere |
| S2 | S1 embedded in the iterator wrapper the VM allocates for every traversal anyway. Other consumers allocate S1 | The wrapper grows from 48 to 96 bytes. No extra allocation in the VM |
| S3 | S2, and no consumer opens a scope around a Ferret-owned value, whose `Iterate` and `New` do not acquire: `*runtime.Array`, `*runtime.Object`, `*runtime.Range`, and in the VM the values it builds for object literals, loop results, `SORT` and `COLLECT` | Nothing for Ferret-owned values. S2 for host collections |

S3 is the candidate.

### How each question is answered

The answers are the same for S0 to S3 unless a row says otherwise.

| Question | Answer |
| --- | --- |
| How does a producer identify the private lifetime? | It does nothing special. It acquires with the context it was given. That context is the scope |
| How does a consumer settle it? | `End` releases what was acquired through it. `Commit` promotes it to the enclosing authority. The VM ends a traversal's scope at loop exit, on a caught failure and on a protected unwind. An uncaught failure ends it at the abort |
| What happens when nothing is acquired? | `End` is one compare-and-swap from idle to sealed. No lock, no ledger record, no account. S0 and S1 also allocate the scope. S2 and S3 allocate nothing in the VM. S3 does not open a scope at all for Ferret-owned values |
| How do nested and concurrent acquisitions stay isolated? | Each scope is its own context object. A nested scope's duties belong to the nested scope. An acquisition made concurrently elsewhere uses a different context and lands elsewhere. Nothing is attributed by time or order |
| How is early termination handled? | The consumer ends the scope on every exit. A reservation that races the end either wins the state word, and the end then waits for it, or loses and is refused before its factory runs |
| How do retained contexts behave after termination? | Sealed for good. Acquisition through them is refused before opening. The scope object is single-use and is never reset or reused, so a retained context cannot regain authority. In S2 and S3 the wrapper drops its cursor and row references when the loop or a terminal ends it, so a retained context keeps the dead 96-byte wrapper and its Go parent |
| Is lazy acquisition after `Iterate` returned supported? | Yes. The scope stays open for the whole traversal. There is no "end if unused" step, which is what made the OWN.X2c variant incompatible with lazy cursors |
| Can independently acquired rows outlive their cursor? | Yes. A row acquired through the context that `Next` received belongs to the execution. A row that must be private can use the cursor's saved context instead |
| How is an external destination rolled back? | Construction and population run inside one scope. Success commits. An error or a panic ends the scope, which releases the backing at once |

### Exactness of the lock-free end

`End` on an unused scope and the first reservation through that scope compete
for one atomic word. The reservation's transition from idle to used happens
under the account lock, after the seal and cancellation checks. The end's
transition from idle to sealed happens without a lock.

| Order | Result |
| --- | --- |
| The reservation wins | The scope is used. `End` seals, takes the locked path and waits for the pending action. A duty already accepted is released by `End`. An acquisition still in its factory finds the scope sealed, rolls back and returns `ErrExpired` |
| The end wins | The scope is sealed. The reservation fails its transition and is refused as expired. Its factory never ran |

There is no third outcome, so the fast path cannot miss a duty. Each order is
tested deterministically. `own/TestIdleEndWinsAgainstAdmittedReservation`
parks a reservation between its lock-free admission check and the ledger lock,
ends the scope, and requires that the end did not need the lock and that the
reservation is refused before its factory.
`own/TestReservationWinsAgainstIdleEnd` holds a factory open and requires the
end to wait for it. `own/TestIdleEndIsExactAgainstConcurrentReservation` races
the two undirected for 2,000 rounds under the race detector and logs how often
each order occurred. There is no negative control for the fast path: the tests
show that the implemented mechanism holds its invariants, not that they would
detect a different broken one.

A reservation through a nested scope marks every enclosing scope used in the
same step, so an enclosing end also waits.

## Not pursued

| Alternative | Reason |
| --- | --- |
| Acceptance-sequence capture (OWN.X2c B2) | Excluded by D3. It attributes by time and captures concurrent acquisitions |
| Pooling or resetting scope objects | A retained context to a recycled object would regain authority. A generation counter in the context needs a second object, which is the allocation again |
| Goroutine-local or current-operation state | Excluded. Wrong for producers that acquire on another goroutine |
| A marker interface for "may acquire" | A counterpart interface, and inference from the value |
| Co-allocating the execution authority with `vm.Result` | The context would pin the result graph for as long as any module retained it |
| Stack allocation of the scope in helpers | The scope context is passed to an interface method, so it escapes |

## Measured cost

Cost of one scoped operation that acquires nothing, on the candidate against
B3, which has no ownership mechanism. Each cell is time and allocations. The
method and the noise floor are in [performance](performance.md).

| Workload | S0 | S1 | S2 | S3 |
| --- | ---: | ---: | ---: | ---: |
| `host-long-traversal-128` | +146 ns, +1 | +79 ns, +1 | +71 ns, +0 | +119 ns, +0 |
| `host-short-traversals-128` | +49 ns, +1 | +28 ns, +1 | +24 ns, +0 | +31 ns, +0 |
| `nested-host-11x11` | +55 ns, +1 | +35 ns, +1 | +32 ns, +0 | +37 ns, +0 |
| `count-host-128` | +42 ns, +1 | +24 ns, +1 | +24 ns, +1 | +24 ns, +1 |
| `to-array-host-128` | +45 ns, +1 | +25 ns, +1 | +26 ns, +1 | +28 ns, +1 |
| `reverse-host-128` | +40 ns, +1 | +22 ns, +1 | +23 ns, +1 | +25 ns, +1 |
| `native-short-traversals-128` | +54 ns, +1 | +32 ns, +1 | +29 ns, +0 | +4 ns, +0 |
| `count-native-128` | +1 ns, +0 | +0 ns, +0 | +1 ns, +0 | +0 ns, +0 |
| `reverse-native-128` | +44 ns, +1 | +27 ns, +1 | +27 ns, +1 | +4 ns, +0 |

The same scopes in isolation, without a VM around them. `S2-embedded`
allocates the 96-byte carrier that `carrier-only` allocates as 48 bytes, so
the scope's own share is the difference between those two rows:

| `own/BenchmarkEmptyScope` | 1 processor | 2 processors | Memory | Allocations |
| --- | ---: | ---: | ---: | ---: |
| `carrier-only` | 11.1 ns | 7.3 ns | 48 B | 1 |
| `S2-embedded` | 31.2 ns | 24.4 ns | 96 B | 1 |
| `S1-separate` | 21.5 ns | 14.1 ns | 48 B | 1 |
| `S0-reference-footprint` | 31.6 ns | 24.8 ns | 112 B | 1 |
| `callback-RunScope` | 25.8 ns | 19.9 ns | 48 B | 1 |
| `unmanaged-context` | 3.2 ns | 3.2 ns | 0 B | 0 |

| Finding | Evidence |
| --- | --- |
| The eager private set of the OWN.X2c scope is most of its cost. Creating the set at the first reservation takes 112 B to 48 B and removes 10 to 21 ns | S0 against S1 |
| Embedding the scope in the VM's iterator wrapper removes the allocation. The wrapper grows by 48 B | S1 against S2 on the three `FOR` workloads |
| Not scoping Ferret-owned values removes the scope from ordinary loops and constructions altogether. S2 pays 27 to 29 ns there. S3 pays about 4 ns, which is the deeper context and not a scope | S2 against S3 on the two native workloads |
| A helper has nothing to embed the scope in, so S1, S2 and S3 cost the same there | The three helper workloads |
| S3 pays for its static type check on host values: up to 7 ns per traversal, 2.8% on `host-short-traversals-128` | S2 against S3 on the host workloads |
| An unmanaged context gets no scope and pays 3 ns | `unmanaged-context` |

S3 is the cheapest exact representation found over the whole set. It gives up
to 7 ns to S2 on a host traversal and saves 23 to 25 ns on every Ferret-owned
one.

## The residual cost

| Consumer | Value | What an operation that acquires nothing pays on S3 |
| --- | --- | --- |
| VM `FOR` | Ferret-owned | Nothing |
| Runtime helper, SDK decode, stdlib construction | Ferret-owned | One static type check |
| VM `FOR` | Host | About 30 ns and 48 B more in the wrapper it already allocates. No allocation |
| Runtime helper, SDK decode, stdlib construction | Host | About 25 ns and one 48-byte allocation |

The last row is the narrow trade-off that remains. The brief's target is no
additional allocation for an operation that acquires nothing, and this row
misses it. The allocation cannot be removed inside the constraints.

| Way out | Why it is closed |
| --- | --- |
| Put the scope on the helper's stack | The scope's context is passed to `Iterate` or `New`, which are interface methods, so it escapes |
| Embed it in something the helper already allocates | `ForEach` allocates nothing. `ToList` and the constructions allocate the public result value, whose type cannot carry it |
| Reuse scope objects | A context retained from an earlier use would regain authority |
| Let the caller provide the carrier | A new parameter on released helpers |
| Ask the value whether it may acquire | A counterpart interface, and inference from the value |

What a maintainer can choose instead of accepting the allocation is to leave
helpers unscoped for host values. That stays safe: what a producer acquires
there is published and released with the result. It is late, and it restores
the inconsistency between VM loops and helpers that review finding F1
removed. The recommendation is to accept the allocation
([decisions](decisions.md#outstanding-decisions), E1).

Against the baseline the affected workloads are within about 3%, because the
candidate also removes the legacy tracker. That is a property of the
combination. The scope's own cost is the 18% to 32% that the same workloads
lose against B3 when they do nothing but scoped operations on collections of
one to four elements ([performance](performance.md#scope-representations)).
