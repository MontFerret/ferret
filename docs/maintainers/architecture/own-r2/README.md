# OWN.R2 — Comparative resource management models

Independent architectural research for the Ferret v2 Beta ownership decision, 10 December 2026.

## Executive summary

**An ordinary value can refer to a resource without acquiring the duty to close it.** Starlark-Go and goja both returned a host-opened file through a container and a closure. The file remained usable after the producer returned. Both also left cleanup to the host when evaluation failed after acquisition. Starlark supplied a stronger guarantee at a narrower boundary: its loop called `Iterator.Done` on both break and failure. A host API can expose context on every invocation while imposing a specific cleanup obligation only on a successful acquisition. A host that omits rollback under that contract still leaks. [System investigations](systems.md) · [reproducible observations](experiments.md)

**The important result question is what stays usable after the producer ends.** Go SQL rows can hold a pool connection and protect a `RawBytes` borrow from cancellation-driven close. SQLite permits separately prepared statements to be finalized independently. goja can retain a callable with its runtime or expose a shared host object without tying that object to a runtime. Ferret’s native `Output` holds detached encoded bytes. Supporting independent use of a live physical dependency shared by raw VM results remains a contract decision. [Comparative matrix](matrix.md) · [OWN.R3 handoff](handoff.md)

**Additional allocations can come from representation alone.** In five samples per case, returning a prewrapped borrow or reading an existing context added 0 allocations/op over each Go interpreter's scalar case. Both scalar cases still allocated. Converting the *same existing* Go pointer to goja again added 5 allocations/op and 328 B/op. Creating the new host object added one allocation beyond conversion in each interpreter. The experiment used contexts and wrappers built before timing. Allocation and synchronization costs for revocable invocation authority in Ferret still require measurement. [Allocation controls and results](experiments.md)

**Deterministic release requires a specified exit, owner and failure policy.** Java preserves the ordinary body exception and suppresses secondary close failures. Lua can replace the body error with a close error, and a suspended coroutine can be collected without executing its lexical close. SQLite can repeat a statement execution error at finalization. These are three observably different outcomes. Ferret’s public output contract already defines concurrent external close and prohibits synchronous close from its consumer callback. Cleanup-hook reentry and failure precedence require decisions at their owning boundaries. [Failure behavior](systems.md) · [candidate restrictions and approval points](handoff.md)

## Method and selection

1. Define the concepts below. Trace an ordinary callback, conditional acquisition, borrowed argument and escaping handle. Follow each through normal and exceptional exit, exposure to another caller, and abandonment.
2. Prefer a language specification or versioned API for a guarantee. Follow the implementation through dispatch, error/unwind and release. Use host probes when a wrapper's behavior or the differential cost is unclear. Keep a failed or contradictory observation alongside its narrower interpretation. The [evidence registry](evidence.md) distinguishes contract, implementation, observation and inference.
3. Give Go the largest share. The standard library supplies both minimal interfaces and a production query cursor. Starlark-Go and goja each expose dynamic guest values and public Go embedding APIs, with different context and conversion choices. PUC-Lua isolates lexical close from finalization in an embedded VM. Java specifies a detailed failure policy and has inspectable compiler lowering. SQLite exposes borrowed rows, explicit handles, callback state and parent/child disposal through a C API.
4. Bound the comparison to those six implementations. Tengo and Wren would broaden the scripting sample. Rust/C++ would add static move/destructor semantics. DuckDB would add another query-result implementation. None is necessary to test the distinctions selected here. Their omissions limit generalization, especially to streaming engines with workers that outlive a calling thread.
5. Use Ferret for the applicability check at `8a2f8ac0`, including the tracked audit evidence for that revision. The check concerns documented public values, host calls and observed result behavior. The bundle records evidence and candidate mechanisms for the maintainer decision. [Historical comparison evidence](evidence.md#f1) · [Focused correction replay](experiments.md#ownr2a-focused-corrections)

## Comparison vocabulary

Suppose a host query opens a cursor, places it in a record and returns the record. A second consumer stores the same cursor before the first finishes.

| Concept | Meaning in the example |
| --- | --- |
| Managed memory lifetime | How long the runtime keeps the record or wrapper's storage valid. Reclamation may lag last use. |
| External resource lifetime | When the database connection, cursor or file descriptor is acquired, usable and released. Its pool may be exhausted while plenty of heap remains. |
| Object reachability | Whether a live root can still reach the wrapper. A closed cursor can remain reachable. |
| Ownership | Authority and obligation to determine release under the API contract. It may belong to a result, operation or application. |
| Borrowing | Permission to use the cursor or row bytes during a specified interval. The lender keeps the disposal duty. |
| Aliasing | Two access paths refer to the same underlying acquisition. A second pointer alone grants no second close right. |
| Resource acquisition | A successful operation creates or obtains a release duty. Opening the same filename twice can create two duties. |
| Cleanup responsibility | Which actor must attempt release, at what boundary, and where it reports failure, including after partial construction. |
| Resource escape | A reference or a need to use the cursor survives the producer. A retained reference and a valid retained right to use it are distinct. |
| Deterministic disposal | A specified operation attempts release by a defined boundary. An attempted close can fail, and a documented parent close may defer underlying destruction. |
| Cancellation | A request to stop work. Completion of cleanup or of an in-flight reader needs its own guarantee. |
| Error propagation | How acquisition, iteration and close outcomes reach the caller, including which failure remains primary. |
| Resource budgets | Admission or exhaustion limits for live connections, cursors, bytes or work. A count of active calls is usually a poor proxy for live handles. |
| Host interoperability | How the embedding API conveys context, values, borrow windows and close duties across the language/host boundary. |

## What every usable contract must answer

For each externally acquired obligation, identify a responsible actor, how long users may rely on the resource, what ends that use, and the outcome of a failed acquisition or release. A system can delegate those answers to the embedding application. Static uniqueness, VM discovery, a shared registry, graph traversal, per-invocation settlement and an identity for every ordinary call are possible implementation choices. The six cases supply narrower alternatives for particular guarantees. Whether those alternatives preserve Ferret's existing behavior is a separate decision. [Problems Ferret may not need to solve](handoff.md#problems-ferret-may-not-need-to-solve)
