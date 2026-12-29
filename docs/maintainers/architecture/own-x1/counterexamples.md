# Counterexamples

> Part of the independent assessment. Written from the baseline revision only,
> before the contemporary ownership implementation was examined. A second pass,
> added after the comparison, is marked "Post-comparison".

An attempt to break the recommended design. Each entry states the attack, what
happens, and on what the statement rests:

- **Demonstrated**: a scenario or test in [experiments.md](experiments.md)
  shows it. Scenario identifiers are given.
- **Reasoned**: it follows from the construction and was not run.
- **Not verified**: nothing here supports it either way.

## Attacks that succeed

These are real weaknesses. None can be removed by the runtime; each names who
has to deal with it.

| | Attack | What happens | Basis | Falls to |
| --- | --- | --- | --- | --- |
| S1 | A function acquires and does not register. | The resource is never released. Nothing reports it. | Demonstrated: 38 of Ferret's own tests fail on the prototype, 36 of them for this reason | Module author |
| S2 | A module registers a handle and also calls its `Close` directly. | `Close` runs twice: once from the module, once at settlement. | Demonstrated: `C1` | Module author: release through the registration, or make `Close` idempotent |
| S3 | A module registers something it does not own: an argument, or a provider's long-lived handle. | It is closed under its other users. | Reasoned: the scope closes what it is given | Module author |
| S4 | A module registers the same handle on every call that hands it out. | One `Close` per registration. | Reasoned | Module author: one acquisition, one registration |
| S5 | The query releases a parent while a derived handle is still registered. | The derived handle outlives its parent and is closed after it. | Reasoned | Module author: a parent releases its children through their registrations |
| S6 | A dependency runs against acquisition order: the older resource comes to depend on the newer one. | The newer one is released first. | Reasoned | Module author: register again to move the entry, or tolerate it in `Close` |
| S7 | A closer blocks. | Settlement, and therefore `Run`, does not return. Later closers wait. | Reasoned; the baseline behaves the same | Module author: bound the work |
| S8 | A host call ignores its context. | Cancellation waits for the call. Cleanup started about 120 ms after the deadline for a 150 ms call. | Demonstrated: cleanup latency | Module author |
| S9 | A loop or a retry acquires on every pass and releases nothing. | Everything stays open until settlement: five iterations, five open; three retries and a success, four open. | Demonstrated: `I11`, `P6` | Query author, or the module if it can release on its own |
| S10 | A handle does not check whether it was released. | A use after release reaches the dead resource. | Reasoned; `C5` and `G2` show the checked case | Module author |
| S11 | Native code keeps a handle past the run. | The pointer stays valid as a Go value; the resource is gone. | Demonstrated: `G1`, `G2` | Module author |
| S12 | The process is killed. | Nothing runs. | Inherent | The provider of the resource |
| S13 | A value panics while a debugging session encodes its result. | The panic reaches the caller and the result is never closed. The baseline and every prototype behave this way. On the public API the panic reaches the caller too, but a deferred call closes the result first. | Demonstrated: `P11` in debugging sessions | Ferret: the debugger closes the result only after encoding returns |

S1 is the one that matters. It is the cost of not guessing, and it has the
property that makes it manageable: a function either registers or it does not,
whatever the query looks like. One test per acquiring function finds it. The
baseline's leaks depend on how the query uses the value, so no module test can
find them.

## Attacks that fail

| Attack | Result | Basis |
| --- | --- | --- |
| Hide the handle: in arrays, objects, sorted or grouped data, closures, host containers, opaque wrappers, the result | Released once at settlement | `R1`–`R5`, `N1`–`N6`, `F2`–`F4`, `H1`–`H3`, `E1`–`E4` |
| Return a value together with an error | Released | `F6` |
| Return something that reads from the resource while it is encoded | Still open during encoding, released after | `E5`, `E6` |
| Acquire while the result is being encoded | Registered with the same execution, released after | `E7`, `E8`, `E10` |
| Pass a host-owned value through functions, containers and the result | Never closed | `X6`–`X9`, `H4` |
| Hand out a provider's long-lived handle | Never closed | `V1`, `V2` |
| Forward a value into a nested run, which returns it | The outer run's resource survives the inner run | `X5` |
| Fail the run at any point: host error, host panic, cancellation, deadline, iterator failure, UDF unwinding | Everything registered is released | `P1`–`P4`, `I3`, `I6`, `I9` |
| Fail after the run: encoding error, encoder panic, after-run hook error | Released, except for S13 | `P8`, `P9`, `P11` |
| Run any of this in a debugging session, to the end | The same outcome as on the public API, scenario by scenario, except for S13 | 77 scenarios on the debugging path |
| Close a debugging session while the query is stopped with resources open | Released | `D1`–`D6` |
| Replace the context in a before-run hook | Host functions still find the scope | `P10` |
| Make a closer fail, or panic | The others run; the failure is reported with the outcome | `L1`–`L3` |
| Register from a goroutine after the run | Refused; the goroutine keeps ownership | `G3` |
| Race registration, early release and settlement | Each closer is closed exactly once | Unit test, race detector, 20 rounds of 16,000 registrations |
| Race the first registration against the settlement of a scope that holds nothing | Refused or released, never missed | Unit test, race detector, 20,000 rounds |
| Keep a registration from one use of a scope and release it after the scope's storage was reused | No effect | Unit test |
| Register or release from inside a closer | Refused, or no effect; no deadlock | Unit test |
| Use a handle after releasing it | Refused by the handle; nothing else is disturbed | `C5` |
| Take a resource out of the run | The host owns it and it stays open | `X10` |
| Reuse a session; run eight sessions of one plan in parallel | Independent scopes | `C3`, `C4` |
| Release in an order other than acquisition order | Each entry closed once | Unit test |

## Defects found in the prototype

Found during this review. Those marked fixed were fixed before the
measurements that are reported. The rest are open and are properties of the
prototype, not of the design.

| | Defect | Status |
| --- | --- | --- |
| D1 | The scope was closed as soon as a run ended with nothing registered. A value that acquired while being encoded was then refused, but only if the run happened to have registered nothing. | Fixed: the scope stays open until the result is closed (`E7`) |
| D2 | The encoder received a context without the scope. A lazy list that opened resources while being encoded could not register them; the baseline handles this case through encoder discovery. | Fixed: the materialization context carries the scope (`E8`) |
| D3 | Release by identity compared closers with `==`. For a struct closer holding a non-comparable value in an interface field this panics, and it left the scope locked. | Fixed: identity lookup accepts pointers only; guarded by a test |
| D4 | A failed run returned `errors.Join(err, nil)`, which wraps the error and broke 13 tests that compare errors. | Fixed: joined only when cleanup failed |
| D5 | A `WAITFOR` stream was closed twice, once through its iterator and once through the stream value. The baseline has the same defect (`I7`, `I8`). | Fixed: every `Close` of a subscribed stream goes through its registration |
| D6 | Entries released out of order leave empty slots until the entry above them is released. A run that keeps opening long-lived resources between short-lived ones holds one slot per acquisition, not per live resource. | Open. Entries are ordered by sequence number, so a registration can be found by binary search and the list compacted |
| D7 | The sequence number is 32 bits. After 2³² registrations in one execution a stale registration could match a new entry. | Open. Use 64 bits |
| D8 | Iterators that the VM opens are released by identity lookup, not through a stored registration. | Open. Correct for the pointer types the VM uses; a stored registration would not need the lookup |
| D9 | The baseline's tracking code is left in the tree, unreferenced. The encoder still calls its adoption hook, which does nothing. | Open. Deleting them is mechanical |
| D10 | No compatibility mode for functions that return an unregistered closer. | Open by design in `P2`. A separate build, `PT`, keeps inference as a fallback and was measured; see the transition in [recommendation.md](recommendation.md#transition) |
| D11 | Debugging sessions ran without a scope. The VM created the run's context on the path of an ordinary run, and the debugger enters by another. Host functions were refused registration and closed their resource; the query went on with a closed handle. 41 of 83 runs in debugging sessions were clean, while the two API levels showed 147 of 149. | Fixed: the context is created on every entry. 81 of 83 |
| D12 | The scope cost every execution something, three times over: an allocation; then a compare-and-swap at settlement; then a result object half as large again, which made the collector run half as often again. Programs of about 100 ns were 9% to 22% slower than the baseline. | Fixed in three steps; see [experiments.md](experiments.md#cost-per-execution) |
| D13 | The VM has a benchmark-only mode that reuses one result object. The scope is reused with it, so a goroutine left over from one run can register with the next, and reads a context that the next run is writing. | Open. Ordinary runs allocate their own result and are not affected |

D1 and D2 are worth noting for what they say about method. Both were found by
reading why Ferret's own tests failed, not by the scenario matrix, which at
that point contained no acquisition during encoding. The matrix was written
with the design in mind and had a blind spot exactly where the design did.

D11 and D12 repeat the lesson, later and at greater cost. The matrix had two
ways into the runtime and Ferret has three. The workloads had no
resource-free program shorter than 0.19 ms, so a cost paid once per execution
could not show in them. Both defects were present in every measurement made
before the final batch, and both were found by Ferret's own tests and
benchmarks, not by the harness built for this investigation. A debugging path
and a set of tiny programs were added afterwards, and all measurements were
repeated.

## Not verified

- **Debugging sessions beyond running, stepping and abandoning.**
  Breakpoints, stepping into and out of functions, and pausing were not
  exercised. Inspection and expression evaluation while stopped pass the
  debugger caller's context to the values they read, not the execution's. A
  value that acquires when it is read would find no scope there. The baseline
  does not track such an acquisition either.
- **The 38 failing tests.** 36 of them pass on the transition build, which
  adds inference and encoder discovery to the prototype. That shows what they
  depend on. They were not audited one by one, so it does not show that each
  assertion is one the design is right to drop. A real regression could hide
  among them.
- **Real modules.** No `contrib` module was changed or run against the
  prototype. The migration estimate comes from reading.
- **A transition with some modules migrated and others not**, in one run.
  The transition build was measured with no module migrated and with all of
  them.
- **The cost per execution on other processors.** One of the effects found
  depends on how this processor handles a store followed by a wider load.
- **The benchmark-only mode of the VM** with resources (D13).
- **Other platforms.** Everything ran on one machine, darwin/arm64.
- **Other codecs.** The matrix encodes JSON only.
- **Contention.** Many goroutines registering with one scope were tested for
  correctness, not for throughput.
- **Very long executions.** The longest measured run opened 100,000 resources.

## Threats to the comparison

- **The scenarios are mine.** They follow the twelve situations in the brief,
  and they include cases the prototype fails and cases where all three
  implementations agree. They were still chosen by someone who had a design in
  mind. Ferret's own test suite is the counterweight, and it is reported in
  full.
- **The baseline was not tuned.** `P1` shows that a small change to the
  baseline removes its container leaks. Comparing only `I0` and `P2` would
  overstate the gap that belongs to the architecture.
- **Six scenarios cannot pass on the baseline as written.** `E7`, `G3` and
  `X10` need registration, refusal of a late registration, and `Forget`, none
  of which the baseline offers. `I10`, `C2` and `C5` release early, which on
  the baseline can only be a direct `Close` that the run then repeats. They
  show what the API adds, not a defect in the baseline's bookkeeping. Without
  them the counts are 82 of 137 for the baseline and 135 of 137 for the
  prototype.
- **Some fixes in the prototype do not depend on its architecture.** Closing a
  stream once, reporting cleanup errors of a failed run, and containing a
  panicking closer (`I7`, `I8`, `L2`, `L3`) could be applied to the baseline as
  it is. They account for 8 of the baseline's 67 failing scenario runs.
- **A second `Close` is not always damage.** The fake resources count every
  call. A module whose `Close` is idempotent, as the `contrib` database modules
  document theirs to be, is not harmed by the repeat. `io.Closer` itself leaves
  the second call undefined.
- **The fake resources are cheap.** Real `Close` calls cost far more than any
  bookkeeping measured here. The performance differences matter for
  resource-free executions and matter little once a real resource is involved.
- **The prototype was tuned and the baseline was not.** The scope's cost per
  execution was reduced in three steps, guided by profiles. One change made
  along the way has nothing to do with resources and also speeds up the
  baseline. A diagnostic build measures it, so that it can be subtracted; see
  [experiments.md](experiments.md#cost-per-execution).
- **A few percent can be code layout.** Two effects of that kind were found,
  each worth 3% to 7% on the programs it touched. The noise floor compares
  one binary with itself and cannot see them. The direction of the result is
  better supported than its size.

## Claims narrowed during the review

| Earlier claim | Now |
| --- | --- |
| The runtime releases everything a run acquired. | Everything that was registered. |
| A resource is closed exactly once. | The runtime closes each registration at most once. Direct `Close` calls by the module are extra. |
| Handles are invalid after the run. | The resource is released. Whether the handle refuses is up to the handle. |
| Reverse order is dependency order. | Only when dependencies follow acquisition order. |
| Encoder discovery is unnecessary. | It is, provided the encoder's context carries the scope. |
| Registration from anywhere works. | From anywhere that holds a context of the execution, until settlement. |
| An execution that opens nothing pays nothing for the scope. | It pays two atomic operations and a context of the runtime's own: 2 to 7 ns more than `P1`, which has no scope, and nothing measurable against the baseline. |
| The matrix covers the ways into the runtime. | It covers three. It covered two until Ferret's own tests failed on the third. |

## Post-comparison

> Added after the comparison with the contemporary implementation and the
> study of rebuilding from the baseline. Everything above this heading is
> unchanged. This is a second review, with `main` and the probes written
> while reading it as additional attackers.

### Attacks that succeed, added

| | Attack | What happens | Basis | Falls to |
| --- | --- | --- | --- | --- |
| S14 | A helper opens an iterator for its own use, and its callback panics. | The iterator is never released. The baseline behaves the same; `main` does not. | Demonstrated: `OP3` | Fixed in `RC` |
| S15 | A conversion opens an iterator and returns normally. | The iterator is never released, as on the baseline. | Demonstrated: `OP9` | Fixed in `RC` |
| S16 | An embedder asks a live result to adopt the same closer twice. | It is closed twice. The baseline closes it once. | Demonstrated: `OP10` | Fixed in `RC` |
| S17 | A registered resource is its own iterator, and a `FOR` loop or `COUNT` traverses it. | It is closed twice: by the traversal and at settlement. The baseline and `main` do the same. | Demonstrated: `OP13`, `OP15` | Module author: a `Close` that tolerates a second call, or a handle that closes through its lease (`OP16`). No build prevents it |
| S18 | The old tracker is replaced on `main` before the December API is connected. | A resource made through the December SDK is registered nowhere and stays open. | Demonstrated: `M3` on `P2m` | Whoever sequences that route |
| S19 | A module relies on a conversion leaving its cursor open. | `RC` closes the cursor; the baseline and `main` leave it. | Reasoned; no such module was found, and `contrib` was not searched for one | Maintainers: which rule the conversions follow |
| S20 | A worker outlives its host call and registers afterwards. | Accepted until the execution settles. The staged December design refuses. | Demonstrated for the December side: `MS5` | Maintainers: whether late registration is wanted |
| S21 | A query opens resources without bound. | Nothing stops it. The staged December design has a budget. | Demonstrated for the December side: `MS4` | Maintainers: whether a limit is wanted |

### Attacks on the comparison

| Attack | Answer |
| --- | --- |
| It sets a prototype against a migration that is not finished. | True. The cleanup matrix compares two revisions, not two designs, and [comparison.md](comparison.md#confounders-and-limits) says so. The staged design is described from its code and exercised through its own test scope. |
| The December API was probed in a test scope, not in an execution. | True. No execution on `main` uses it. What it does when connected is not known here. |
| The mechanism benchmarks compare different work. | True. The ledger's figures include a budget and a reservation that the scope does not have. The table is labelled as what each design charges, not as a race. |
| The low-level workloads flatter `main`. | True, and found late. They run under `context.Background()`, for which `main` avoids an allocation. Ferret's own benchmarks do not, and show 10% to 19% on small programs that call a host function where the workloads show 6.5%. Both are reported. |
| Part of `main`'s slowdown may be code layout. | For one of the four groups of slower benchmarks, yes: straight-line programs whose instruction was not changed. It is reported as not established. The other groups have a cause that was read from the code. |
| "Appears unnecessary" was judged without the specification. | True. Every such item is a statement about what the code and the modules show a need for, and the decision is left to the maintainers. |
| The author of the proposal wrote the comparison. | True. The comparison lists ten respects in which `main` is better and five amendments taken from it. Someone who knows the December design should check the tables against it. |
| `RC` scores the same 147 as `P2`, so its fixes show only in probes written afterwards. | True. The matrix had no scenario for them, which is itself a finding. The probes run on every build, including the baseline. |
| The two sessions disagree about the size of `main`'s slowdown. | True: 1.7% and 1.2% on the workloads, 3.5% and 4.7% on Ferret's benchmarks. They agree on its direction, on the benchmarks most affected and on the one cause that was established. Both are reported and neither is preferred. |
| The fixes in `RC` are not free. | Not shown either way. On the workloads six of 54 are 0.6% to 2.3% slower than on `P2`, and no cause was found. On Ferret's 265 benchmarks none is slower and five are faster. |
| `P2m` is not as fast as `P2`. | True. It keeps the call context that `main` allocates per execution. 34 small programs that call a host function are 2.5% to 15% slower on it than on the baseline, where `P2` is faster than the baseline on the same programs. |

### Defects found in the prototypes after the first commit

| | Defect | Status |
| --- | --- | --- |
| D14 | A result registered a closer once per adoption, so a closer adopted twice was closed twice (`OP10`). The baseline's result recognised it. | Fixed in `RC`. Open in `P2` and `P2m` |
| D15 | `ForEach` and the conversions were left as on the baseline, with its leak (`OP3`, `OP9`). | Fixed in `RC` |
| D16 | The first version of `RC` left an iterator that is the source itself to the holder of the source, in every traversal. Seven of Ferret's tests failed: they pin that a traversal closes such a cursor. | Withdrawn. `RC` applies the rule only in the conversions. Record: [rc-identity-rule-withdrawn.txt](experiments/results/reconstruction/rc-identity-rule-withdrawn.txt) |
| D17 | `P2m` leaves a resource made through the December SDK open (`M3`). | Open. The bridge from the December API to the scope is not built |
| D18 | The scope's benchmark called a test helper inside the timed loop. `FixedPeak8` read 1,054 ns instead of 266 ns. | Fixed and run again before any figure was reported |

### Claims narrowed by the comparison

| Earlier claim | Now |
| --- | --- |
| `P11` is a defect of the baseline's debugger that no build fixes. | `main` fixes it, and so does `RC`. |
| No build breaks a scenario that an earlier one passes. | True of the 149 scenario runs. Outside them `P2` breaks one case that the baseline passes (`OP10`). |
| A second `Close` after a direct close by the module cannot be prevented (`C1`). | Not by a bare `Own`. A handle that closes through its lease prevents it, as the December SDK's resource value does. |
| The matrix covers the twelve situations of the brief. | For resources that host functions return. It did not cover iterators that helpers open; the operation probes do. |
| A closer that panics is reported. | It is. The December error also keeps the panic's value and stack, and the proposal's does not yet. |

### Not verified, added

- **The connected December design.** It does not exist at the contemporary
  revision.
- **The in-place route beyond its first step.** The bridge from
  `CallContext.Adopt` and `sdk.Acquire` to the scope was not built.
- **`contrib` against either design.** Its modules were read, not built.
- **The specification and the research behind the December work.** Not read,
  by design.
- **Branches other than `main`.** Not examined.
- **`P2m` on the benchmarks of `pkg/vm`, and Ferret's tests on `P2m` one by
  one.** The package's tests do not compile on it, and its 31 failing tests
  were read from their first messages only.
