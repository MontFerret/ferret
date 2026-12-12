# Behavioral qualification and adversarial review

**No candidate qualifies as a drop-in replacement.** The control for existing output semantics passed twelve top-level tests on each build. The separate control for legacy implicit cleanup passed seven on teardown and failed all seven on *each* prototype. This is a capability gap even where changing native extension code is allowed. An unmanaged echo of a loan and an unmanaged return of a new obligation can be indistinguishable to their consumer. Preserving both requires information from the producer or a verified compatibility rule at that boundary.

## Hold the caller fixed

| Build | Public output tests | Legacy cleanup tests | Explicit producer, VM and engine checks | Race runs |
| --- | --- | --- | --- | --- |
| Published teardown | [12 pass](evidence/compatibility/feature-output.txt) | [7 pass](evidence/compatibility/feature-legacy.txt) | [Ordinary](evidence/final/feature.txt), [traversal](evidence/guards/feature.txt), [provider](evidence/providers/feature.txt) | [Provider](evidence/providers/feature-race.txt) |
| A | [12 pass](evidence/compatibility/A-output.txt) | [7 fail](evidence/compatibility/A-legacy.txt) | [FQL](evidence/final/A.txt), [VM](evidence/final/A-vm.txt), [engine](evidence/final/A-engine.txt) | [×3](evidence/final/A-race.txt) |
| B | [12 pass](evidence/compatibility/B-output.txt) | [7 fail](evidence/compatibility/B-legacy.txt) | [FQL](evidence/final/B.txt), [VM](evidence/final/B-vm.txt), [engine](evidence/final/B-engine.txt) | [×3](evidence/final/B-race.txt) |
| C | [12 pass](evidence/compatibility/C-output.txt) | [7 fail](evidence/compatibility/C-legacy.txt) | [FQL](evidence/final/C.txt), [VM](evidence/final/C-vm.txt), [engine](evidence/final/C-engine.txt) | [×3](evidence/final/C-race.txt) |

The legacy cases cover custom codec visitation, stored children before hooks, successful child mutation, MessagePack yielded resources before failure, delivery of a cleanup error, nested live results and after-hook failure. For example, the custom codec still visits the list and its leaf, but the leaf gets zero releases. With automatic discovery removed, an undeclared mutation can abandon both initial and appended resources. The new producer cases demonstrate an alternative protocol for specific workloads. They do not retroactively pass those tests. A migration needs declared adapters at creation and mutation, or a separately specified legacy bridge. Converting an arbitrary closer back to an acquisition by scanning it would reintroduce the SQLite loan defect.

## What the positive runs actually assert

The [instrumented provider](testdata/src/matrix.txt) creates independently readable handles with counters for factory entry, active, peak, release, duplicate attempts and refusals. The counters measure real method calls in a scripted provider. [Provider qualification](providers.md) separately checks physical database and browser effects. Core result, loan, opaque failure, factory and conversion probes run at None, Basic and Full. Other checks use selected optimization levels as specified in the fixtures.

| Observation or attempted failure | A | B | C |
| --- | --- | --- | --- |
| Caller loan through parameter, retained native argument, UDF and nested object | Same pointer usable after result and VM close, zero Ferret closes | Same | Same |
| Fresh open returned directly, aliased three times, discarded before `RETURN 7` or held behind a query child | Two overlapping results keep two active. Shutdown refuses the third. After VM close, closing result 2 leaves 1 readable. Release order 2, 1. | Same | Same |
| Mutation into opaque argument followed by failure | Protected continuation reads 42 through the box. Unprotected failure retires immediately. Both leave one expired view after disposal. | Same | Same |
| Two requests on one shared physical resource, shutdown and both possible close orders | Two provider leases, one per result. Aliases add none. One surviving view reads 42. Last return closes one physical root. | Same | Same |
| Real SQLite plus CDP child in one raw result | Single domain cannot admit second provider. Fixed SQL-first pair succeeds. | Succeeds | Succeeds |
| One open followed by REVERSE with a fresh destination, limits one and two | One or two physical factories under provider limit. Successful destination is `[9,8]`. | Same under execution limit | Same under execution limit with one known factory per recipe |
| Two-stage parent then child, limit one or two | One rollback on terminal failure or two closes in order 2, 1 | Same counts, private until publication | Same as B |
| Stale attempt during next call, after return, after close and on VM reuse | Domain expired. No factory entry. | Scope and retained adoption denied | Scope denied |
| Open blocked inside factory through return and close | No equivalent permit | One outstanding charge refuses conversion at limit one. Late factory rolls back once. | Same as B |
| Implicit fresh cursor via direct and derived native contexts | Both enter standalone | Only direct MayAcquire enters. PrivateOnly requires explicit API. | Neither enters |
| Ordinary implicit cursor inside explicit query producer | Standalone open | Denied | Denied |
| Private body tries to publish | No general publish API | Refused, one private close | Accepted and survives until raw close. Different guarantee. |
| Data and operation returned together, with and without callback error | No Outcome ABI | No Outcome ABI | Error takes precedence, otherwise invalid operation. Zero recipe executions. |
| Three published resources and a middle close panic plus another close error, during success, failure, native panic and cancellation | Reverse 3, 2, 1, all attempted, typed panic with stack, release error preserved | Same | Same |
| Late diagnostic deposited through previous context during next run | Original reporter receives it once. Neither result inherits it. | Same | Same |
| Conversion after VM reuse with zero or one initial open | Provider cap applies within its own domain. One attempt even after failure. | Result keeps its remaining capacity. At one of one, no conversion factory starts. At one of two, returns 42. | Same as B |
| JSON and MessagePack opening fresh cursor while one publication is live | Separate admission succeeds even at run limit one. No shared bound. | Refused before cursor factory at one. At two decodes to `[42]`, one cursor close. | Same as B |
| Native eager, custom prefix and cleanup failure | Raw duties retired before Collect. Prefix `42` survives error. A second Collect fails. Repeated public Close preserves cleanup failure. | Same | Same |
| Native after-hook and debugger stops | Native hook sees one active before encoding. Debug step exposes live locals. Error stop keeps resource until close. Completed debug hook sees zero. Output survives hook failure. | Same | Same |

[Adversaries](testdata/src/adversary.txt) · [Factories and registrations](testdata/src/author.txt) · [Conversion and debugger](testdata/src/delivery.txt) · [Shared resource and regressions](testdata/src/regression.txt) · [Pressure and private permissions](testdata/src/managed.txt)

A passing log means the stated observation was reproduced, including negative observations. A logs an inapplicable late-factory check, A and B log an inapplicable malformed-Outcome check. There is no credit for those paths. [Guard results](traversal.md) separately cover nested catches, LIMIT, stream cancellation and a legacy helper that actually closes an undeclared loan. Declaring every unknown iterator borrowed would conversely leak an undeclared fresh cursor.

## Failed experiments and fixes confined to the prototypes

1. [First codec attempt](evidence/qualification/alias-failure.txt) lost the producer method behind a codec alias. Following the base codec fixed the wrong content and missing acquisition. Calling the codec directly then bypassed the configured custom pre-hook in both [native and debug execution](evidence/qualification/A-engine.txt). The final adapter retains the configured encoder for ordinary custom codecs and uses the explicit branch for a declared step. Built-in cursor conversion now consults the detached account. Arbitrarily composed decorators remain unqualified.
2. [Direct cached callback](evidence/qualification/C-vm.txt) panicked in an existing Goexit test because the fixture constructed a cache slot without warmup. The final C dispatch accepts that ordinary legacy slot and still uses Outcome on warmed targets. The provider's first version of A recovered the release panic [without its type](evidence/qualification/A.txt). The final domain captures the payload and stack and all candidates assert the type.
3. Regression tests on the earlier builds found a reentrant Close leaving one fresh conversion resource live, failed warmup followed by execution of the wrong producer, and a nil environment merge panic. [A](evidence/rejected/A-regression.txt) · [B](evidence/rejected/B-regression.txt) · [C](evidence/rejected/C-regression.txt). The experiments guard conversion, invalidate the previous registry before updating slots and skip nil environments. The [earlier race executions](evidence/qualification/B-race.txt) include logical test failures. Final normal and race runs are separate above. These are observations of disposable builds.
4. Direct non-native query dispatch could pass through a parent admission or select standalone work. B and C now pass a marked context without a usable permit to that producer. The new indirect query check verifies refusal before opening. This protects only that boundary. Explicitly constructing a fresh direct context, arbitrary Go I/O, other runtime methods, an unsupported encoder or a provider retaining unjoined work remain outside universal enforcement.

## Remaining objections

- Publication is conservative. A discarded live acquisition can occupy a slot until close. Reclaiming at the failed call would break the opaque-box continuation. Exact last use is unknown without restrictions on exposure.
- A provider slot alone cannot dynamically compose independent families. A typed pair works but its partial initialization, reverse registration order and close fault isolation have not been qualified. The shared provider here is deterministic. Real CDP uses separate pages.
- The limit counts admitted obligations. It cannot bound subordinate remote objects, blocked factories or the number of open results retained by a host. A running factory can finish after Close. The test proves charge retention and one late rollback, not timely completion or delivery of every possible late error.
- The execution tests cover retained contexts over retries, pooled reuse, debugger commands, diagnostic sealing and Goexit. They do not establish all combinations of concurrency, nested VM calls, private failures during conversion or legacy ordering. An expired scope can retain memory even when all future opens fail. [Heap evidence](heap.md) explains why diagnostics need their own bound.
