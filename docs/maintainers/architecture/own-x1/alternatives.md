# Five architectures for live resources

Start with the cases for which ownership is already knowable. A function that opens a private file can close it. A consumer that starts a traversal can release it. A module that owns a browser pool can define its shutdown policy. **The architectural choice is what to do when a native operation creates a resource for other code to use.**

All five designs leave ordinary heap allocation to Go, require local rollback on acquisition failure and need the traversal rules in [T1–T4](invariants.md#traversals-and-control-flow). None can safely adopt arbitrary `io.Closer` values without consent. These are models for evaluation. Costs describe operations implied by each design. There are no timings here.

## A common test

A host call checks out a page. An FQL function returns two aliases inside an object. Another host call optionally stores the page in a Go queue. The result is read after `Engine.Run` has closed its temporary session and plan (`engine.go:99–126`). Repeat with 1,000 checkouts and only one page in the answer, then with an after-hook that prevents delivery (`session.go:37–48`, `Session.Run`).

Two product choices change the answer. Does Ferret have to support returning a live page without a surrounding application bracket? Must the other 999 pages be returned before the result is delivered, or even before the loop finishes? A policy should state which of these it buys.

## M · Local cleanup and application ownership

The application or module supplies the lifetime. The native operation either finishes its work locally and returns data, or lends a view backed by an owner known to the application. For example, an embedding can open a browser context, pass it in, run the query, read and close the result, then close the browser context. A module can expose a single fetch-and-extract operation for data-only use.

- **Common test.** Both aliases borrow from the surrounding owner. The queue must finish in time or obtain its own lease. The application's deferred cleanup handles rejection, error, cancellation and Go panic unwind if the operation returns or unwinds. It must cover partial setup too.
- **Cost and retention.** No general per-value or per-run registry. A private acquisition can end within each iteration. A broad application bracket can retain all 1,000 pages. Materializing a page or all rows may add substantial copying, latency and heap use. Charge those costs when the caller requires equivalent data.
- **Compatibility and maintenance.** The VM needs reliable local exits, and results need a clear borrow rule. No new FQL syntax or general function ABI is necessary. A module that previously relied on implicit root close needs an adapter. Ownership is easy to trace at a single call site but spread across applications. A caller that cannot see acquisitions made by several modules may have to build a batch manager.
- **Decision.** Prefer M if real providers can keep all live views inside a natural existing owner. Decline an unsupported live return explicitly. A missing owner cannot be fixed by documenting that callers should close something they never receive.

## R · Transfer one execution scope

A participating producer registers a release when it acquires a resource for use outside its own operation. The invocation keeps the registrations through all calls and hooks. On failed delivery it drains them. On success it gives the outstanding batch to the result. Execution-only iterators still use their shorter boundaries.

- **Common test.** One acquisition survives both aliases and any opaque wrapper. A worker exceeding result lifetime needs its own lease. All 1,000 outstanding registrations move together, even for an empty answer. Rejection drains them in the producing invocation. A caught error that leaves the run successful can still contribute retained leases.
- **Cost and retention.** A lazily allocated list can avoid per-move work. Capability delivery, panic guards and empty scopes may still cost per run. Callback captures can retain more memory than the handles themselves. Handoff can move one list header. Closing can concentrate substantial work in a single caller-visible pause. Local release before publication and a capacity limit are important.
- **Compatibility and maintenance.** Preserve ordinary value types and native signatures with an opt-in context capability. Make acquisition fail safely if that capability is missing. Raw `VM.Run` needs a caller-supplied owner or a separate managed API. The result needs exclusive release authority and a defined life after session teardown. One diagnostic log can tie each accepted duty to the invocation and release outcome.
- **Decision.** R earns its cost when several unrelated producers need to deliver opaque live values through the same result and the outstanding set is acceptably small. It cannot deliver selective early reclamation on its own.

## P · Provider-controlled leases and explicit export

A provider manages its own resource table or pool. It lends local views within a batch. To keep one beyond that batch, the producer or caller explicitly requests a new provider lease while the old one is valid. The provider returns a separately releasable view or an export ticket tied to delivery. Closing a batch releases unexported rights. A provider with few resources can implement this with ordinary Go objects.

- **Common test.** Export the one selected page before ending the batch. Both result aliases must use a supported view. The worker needs its own export. Roll back undelivered exports. A provider may keep the browser alive until all leases finish. It may instead refuse export. If the selection is only known in FQL, an explicit operation, declared return convention or provider-specific result builder has to convey it.
- **Cost and retention.** Live table entries, generation checks, synchronization and pins scale with provider activity. A batch that only closes at handoff still needs room for 1,000 checkouts. Shorter local scopes or streaming operations can bound the peak. One small exported view may pin a large parent. Measure both logical leases and physical provider capacity.
- **Compatibility and maintenance.** No ordinary VM write barriers. Provider-specific wrappers may change type assertions, identity or encoding. Every module needs an export and shutdown protocol. Cross-provider dependencies require coordination. Provider IDs and generation numbers make stale use diagnosable if all access passes through checked views.
- **Decision.** Prefer P for scarce resources with known sharing semantics and a usable export signal. Pricing it with a perfect survivor list hides the hardest integration problem. It can coexist with M or supply the independent leases used by R.

## G · Trace a declared graph at delivery

Producers register new obligations. Containers in a closed domain expose pure, stable child edges and resource tokens. When delivery succeeds, walk output roots iteratively with a visited set. Include provider dependencies and separately declared external roots. Transfer marked tokens and release the rest. On failed delivery, release all pending duties without walking output.

- **Common test.** A transparent object with two references marks one lease. A queue needs an explicit root or independent export. A lazy source that may yield any of 1,000 pages defeats selective release unless it declares its dependencies without reading. Fall back to the whole batch or reject an unknown graph **before** releasing any candidate.
- **Cost and retention.** With no registrations a guard can skip tracing. A single registration can otherwise trigger a walk over the entire ordinary answer. Unique node identities bound visits in a diamond or cycle. A worklist, visited set and dependency marks need space. A failed walk, cancellation during tracing or concurrent mutation must abort the decision safely. Traversal at handoff cannot reduce peak use before handoff.
- **Compatibility and maintenance.** Requires pure edge enumeration for `Array`, `Object`, `FastObject`, datasets and participating proxies, plus a freeze or synchronization rule. `Proxy.Iterate` can run arbitrary host code (`pkg/sdk/proxy.go:168–176`) and `rowsResult.Next` is lazy (`result.go:85–104`). Neither is a safe discovery protocol. Debugging requires a reason for each marked root and fallback.
- **Decision.** Consider only with measured retention pressure, stable graphs and broad coverage. A conservative fallback may cost both the scan and full retention. Later mutations still need explicit rules for newly introduced obligations.

## C · Count managed references

Every tracked slot and container edge owns a counted reference to a managed handle or managed container. Retain the incoming reference before dropping the old one, including self-assignment. Zero releases the lease. Call boundaries, host pins, mutation, unwinds, tail calls and results all participate.

- **Common test.** Two aliases extend one lifetime. A worker must take a pin. The last visible reference can release a page during the loop, provided every incoming edge was counted and dead slots actually drop their references. After-hook failure must release pending output references. Protected unwind and panic must drain precisely the discarded roots.
- **Cost and retention.** Filtering writes by type can spare some increments but still adds tests to ordinary operations. Nested handles require tracking enclosing containers or propagating summaries on mutation. Metadata and pins take space. Last release may trigger expensive cascades or reenter the VM. Strong cycles need a separate policy. Deferring callbacks to safe points changes release timing.
- **Compatibility and maintenance.** Every writer becomes part of the proof, from `OpMove` (`pkg/vm/vm.go:128–137`) to `tailCallUdf` (`pkg/vm/vm_udf_calls.go:163–198`) and shared slices (`pkg/runtime/array.go:252–267`, `Array.Slice`). Optimizer rewrites must preserve observable release points. Unrestricted Go stores bypass barriers. Counts help locate imbalances only with enough instrumentation to reconstruct the missing edge.
- **Decision.** Reject as a universal solution under the present host model. Counts inside a provider with controlled handles are a narrower and more defensible use. Revisit VM-wide counting only if prompt last-use release becomes essential and the language and host APIs can restrict aliasing.

## Compare equal promises

Let `W` count ordinary writes, `A` accepted acquisitions, `L` peak simultaneous obligations, `V` and `E` exposed nodes and edges, and `P` independently retained provider leases. These are bookkeeping models excluding user cleanup time, ordinary VM costs and the actual bytes retained by each reference.

| Design | Extra work to look for | Additional live state | Earliest reliable general release |
|---|---|---|---|
| M | Local or caller cleanup per acquisition | Owner-specific, possibly copied data | End of known operation or caller bracket |
| R | Boundary setup, registration and drain proportional to `A` | Up to `L` entries if spent slots are reclaimed | Failed delivery or result close for outstanding duties |
| P | Provider acquisition, export and return, possibly locks or remote work | Batch plus `P` leases and parent dependencies | Provider scope exit or explicit return |
| G | Registration plus a possible `V + E` scan and partition | Registry, visited nodes and pending edges | Delivery for proven non-survivors |
| C | Tests across `W`, updates on managed edges and release cascades | Counts, tracked containers, host pins and cycles | Last tracked drop in a closed acyclic domain |

Neither register liveness nor a GC finalizer is a sixth general solution. `applyUtilityUseDef` models `OpClose` as a register use and definition (`pkg/compiler/internal/optimization/pass_liveness.go:340–345`, `TestInstructionUseDef` in `pkg/compiler/internal/optimization/pass_liveness_test.go:55–59,74–80`). This says nothing about a sibling alias in a Go map. GC has no delivery deadline. Lexical resource syntax could make M or P easier to express, but would still need an escape rule and a language decision.

The [experiment plan](initial/candidates.md) compares M and R first and prices the extra information needed by P and G. The [preliminary design](initial/assessment.md) identifies which parts can stand on their own if no managed native returns are needed.
