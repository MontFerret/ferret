# OWN.R3b.1 · Managed operation return ABI

**Recommend `func(context.Context, ...runtime.Value) (Outcome, error)` for OWN.R4**, with the same result type on fixed-arity callbacks. Keep one registration family. Both representations carry the same synchronous operation recipe into the same OWN.R3b runner. Only `Outcome` keeps the request out of the runtime data interface, which prevents an ordinary forwarding callback from turning escaped data into an acquisition. The recommendation closes the return representation question. It carries forward the returned-operation model, D1 scope expiry and D2–D10 from OWN.R3b. [Interaction decision](README.md) · [Outcome resolver](testdata/returnabi/outcome.txt) · [Value resolver](testdata/returnabi/value.txt)

## Data and control

The critical witness starts with a callback that accidentally returns an array containing a fresh, never-run request. FQL traverses the array, Go extracts the element, and the array survives a shallow copy. Hashing, comparison and encoding start zero operations. The first result closes. A second FQL execution receives the copied array as data and calls `VISIT(@loan[0])`. VISIT is a plain Go identity callback. Its top-level return is the exact descriptor type, so the Value resolver runs the recipe, opens one resource on the second execution’s account and closes it when that result is disposed. Scope safety holds and the operation still starts without producer intent. [Counterexample](testdata/returnabi/value_contract.txt) · [Value probe output](evidence/return-abi/value-probes.txt)

The same dynamic type and callback return appear for an intentional request and an accidental relay. A consumed bit would miss the never-run case. A per-function allowlist would fail when a function intentionally produces on one branch and accidentally forwards on another. A descriptor could be tied to a fresh identity supplied to its original callback, but that introduces per-callback provenance, new construction and context lifetime rules, and a binding on every descriptor. That mechanism was outside the paired experiment. Walking result graphs would still leave parameters, custom host values and other ingress points to police. Embedding a request is a producer error. Even so, an ordinary identity function should be able to return borrowed data without asking the runtime to open a resource. That guarantee justifies the migration cost of a distinct return type. `Outcome` makes the callback express intent through its return channel. The scoped operation itself still returns `(runtime.Value, error)`. [Outcome separation witness](testdata/returnabi/outcome_contract.txt)

| Case | Outcome | Specialized Value |
| --- | --- | --- |
| Scalar, borrowed resource view or conditional return | Immediate branch preserves the value or loan. The same callback can choose an operation. | Ordinary values pass through unchanged. Only the exact private pointer type chooses an operation. A wrapper or lookalike stays ordinary. |
| Nil and malformed results | A nil `Run` selects the immediate branch, including the ordinary zero outcome. Populating both `Value` and `Run` is invalid. | Ordinary nil and unrelated typed nil follow existing data handling. The resolver rejects a typed-nil request, a missing operation or the result of calling `Copy` on a request. |
| Callback returns an error | Error wins before the value or request is interpreted. Protected FQL calls use their existing error recovery. | Same precedence, including when the discarded request is malformed. |
| Copy, hash, comparison and encoding | The outcome and operation are Go types outside `runtime.Value`. Ordinary data keeps its existing behavior. | Outside the supported data contract. Diagnostic text omits captured state. Direct Copy yields a non-runnable request and Hash returns a constant. Comparison within the request domain and JSON/MessagePack encoding as a value reject use. Different-type equality can short-circuit and map-key encoding can emit diagnostic text. These paths never invoke the recipe. |
| Requests embedded in arrays or objects | The request cannot be passed directly as a `runtime.Value`. Constructing a separate host value that captures a Go operation does not add executable meaning to that value. | Invalid extension behavior. Shallow copies retain references. Containers and unrelated VM instructions never execute embedded requests. A later top-level native return has the counterexample above. |
| Result of a running operation | The operation returns a data value. Its signature cannot return a second outcome. | Reject a top-level request before the runner drains private resources. This keeps the invalid-return error primary and joins a private cleanup error. The resolver never recursively executes. |
| Reuse across independent invocations | A reusable recipe is supported if its captures and factories are safe for the intended lifetime and reuse. Each run issues a fresh scope. | Same for intentionally returned recipes. Prior admission is never retained. Reuse does not make escaped descriptors safe. |
| Direct Go call | An ordinary Go caller can call the existing value-returning helper. A call to the registered producer returns an outcome without running it. | The direct callback returns a value or inert descriptor. Execution in either experiment requires the caller to use an explicit owner-backed resolver and arrange disposal. |
| Cancellation and panic | VM preflight returns the existing cancellation error before entry. From operation resolution onward the runner preserves the cause and rolls back as necessary. VM recovery or propagation remains in effect around both callback and operation. | Same as Outcome. Callback defers run before the operation starts. A defer or recover meant to surround the operation belongs inside its Go function. |

The dependent producer witnesses reuse the exact same recipe. At capacity one, the dependent factory never enters and the first acquired obligation closes. At capacity two, each run holds its own result and disposes transaction before database even when the VM is reused. The borrower in the ordinary test is a non-closing view. The prior control still closes a true closable loan through legacy discovery. The paired result establishes no cutover claim for lenders. [Shared witnesses](testdata/returnabi/contract.txt) · [Prior loan control](behavior.md)

## Extension author impact

Both examples compile and register a scalar, borrowed identity, conditional constructor, dependent pair and private cursor traversal. Both use the existing R3b `Fresh`, `Transaction` and `CountCursor` operation bodies. The author test directly invokes the registered functions and confirms that constructing a request enters no factory. The VM-side direct call witness explicitly resolves a cursor request on its own execution account and closes it once, including when settlement reports a close error. [Side-by-side author code](testdata/returnabi/author/examples.go) · [Author tests](testdata/returnabi/author/examples_test.go) · [Direct owner and cursor witness](testdata/returnabi/contract.txt)

| Surface | Move from CallContext to context.Context | Return ABI effect |
| --- | --- | --- |
| Existing ordinary helper or direct scalar/identity caller | Update the callback parameter type or adapt at the registration boundary. Helpers already receiving a plain Go context need no change. | Value retains the post-context-migration signature and body. Outcome can lift a value-returning helper at registration, so its body and ordinary direct calls keep returning `runtime.Value`. |
| Fixed `A0`–`A4` and `Var` | Existing named arity families, argument order, overload choice and scratch staging can be reused. Their callback type definitions need the context change. | Value preserves the return shape of `Function0`–`Function4` and variadic `Function`. Outcome changes the registered return type at every arity and can reuse arity-specific dispatch and argument staging. |
| `sdk.Func` and `sdk.RegisterFunctions` | The generic constraint and type switches refer to the callback aliases. They follow changes to those aliases. | Both keep the registration calls, arity switches, overload lookup and atomic name validation. With Outcome, adapt a value-returning helper once at registration or change the registered function’s return type. Both routes yield the same callback type. |
| Typed `sdk.Bind` and `Bind0`–`Bind4` | Change the typed input’s context and the returned closure’s context. Keep argument conversion and error checks. | Value retains the `R runtime.Value` constraint. Ordinary Outcome bindings can normalize the same typed results and wrap them as `Outcome{Value: v}`. A producer returning `Outcome` falls outside that constraint. It can register directly with native `runtime.Value` arguments. Typed arguments still require conversion in an adapter. |
| Producer with existing acquiring code | Validate inputs before returning. Move each acquiring region and the defers that govern it into the operation, preserving explicit private settlement and publication. | Both keep operation bodies and factory contracts. The conditional ordinary branch returns its loan immediately. The producing branch returns either a descriptor or a typed outcome. |

The current SDK normalizes nil and typed-nil results to `runtime.None`. The [binder witness](testdata/returnabi/author/examples_test.go) passes an experimental request through the real `sdk.Bind0`. A valid request survives unchanged. A typed-nil request becomes `None` before the resolver can reject it. The Value experiment’s malformed-request check therefore covers raw callback returns. Extending that guarantee to typed binders would require preserving this distinction through normalization. [Current binder tests](../../../../pkg/sdk/authoring_test.go) · [Typed binders](../../../../pkg/sdk/bind.go)

The research registry exercises one fixed arity and a variadic callback. The migration inventory also covers the [native aliases](../../../../pkg/runtime/function.go), [function constraint](../../../../pkg/runtime/function_collection.go), [SDK registration](../../../../pkg/sdk/function_registration.go) and [VM dispatch](../../../../pkg/vm/call_host.go) by source inspection. Testing all production adapters and downstream callers with the proposed ABI remains future work. [Context and producer migration](migration.md)

## Paired cost

Four alternating-order rounds ran on Darwin/arm64, Apple M2 Max, Go 1.27.4 and one Go CPU, with 100 ms per sample. The table gives median **ns/query · B/query · allocations/query**. Ordinary paths held at two allocations in every sample. Query timing ranges overlapped for every pair. Across query cohorts, the median of the per-round timing changes for Value ranged from −4.76% to +5.61%. Cached Value requests added 16 bytes and one allocation per operation to the query under this implementation. A dependent pair pays that increment once for its two acquisitions.

| Query workload | 8 Outcome | 8 Value | 128 Outcome | 128 Value |
| --- | ---: | ---: | ---: | ---: |
| Fixed scalar | 610.4 · 104 · 2 | 607.2 · 104 · 2 | 4,057.5 · 104 · 2 | 3,894 · 104 · 2 |
| Five-argument variadic scalar | 944.25 · 104 · 2 | 945.55 · 104 · 2 | 6,378.5 · 106.5 · 2 | 6,633.5 · 107 · 2 |
| Borrowed identity | 780.35 · 104 · 2 | 784.85 · 104 · 2 | 5,902 · 104 · 2 | 6,012 · 104 · 2 |
| Conditional, zero opens | 609.4 · 104 · 2 | 612.45 · 104 · 2 | 3,934.5 · 104 · 2 | 3,847.5 · 104 · 2 |
| Conditional, one in eight opens | 1,373 · 880 · 22 | 1,412.5 · 896 · 23 | 14,898 · 9,041 · 247 | 15,785 · 9,297 · 263 |
| Single open | 5,363.5 · 4,688 · 127 | 5,522 · 4,816 · 135 | 78,167.5 · 69,977 · 1,927 | 83,072 · 72,025 · 2,055 |
| Dependent pair | 8,346 · 7,056 · 199 | 8,623 · 7,184 · 207 | 124,973 · 107,870 · 3,079 | 131,010 · 109,918 · 3,207 |

Components report median **ns/op · B/op · allocations/op**.

| Component | Outcome | Value |
| --- | ---: | ---: |
| Return cached request | 1.895 · 0 · 0 | 1.915 · 0 · 0 |
| Construct captured request | 19.445 · 24 · 1 | 32.445 · 32 · 2 |
| Resolve ordinary value | 2.9305 · 0 · 0 | 3.314 · 0 · 0 |
| Resolve cached operation on existing owner | 155.8 · 184 · 5 | 179.2 · 200 · 6 |

The warmed queries use the same compiler, VM, experimental fixed and variadic dispatch, provider, budget and operation bodies. Compilation, registration and cached request construction are outside the timed query. Every query evaluates and disposes its result. The call, physical open and close counters validate all cohorts. The query cases use fixed and five-argument variadic scalar calls, borrowed identity, a conditional branch with either zero or one open per eight calls, one open per call and a dependent pair per call. The components compare an escaping captured request, copying an already built request, and resolving either an ordinary return or a cached no-factory operation on an existing account. [Shared workloads](testdata/returnabi/cost.txt) · [Paired driver](testdata/returnabi/campaign.go) · [Raw samples](evidence/return-abi/bench.txt) · [Medians and ranges](evidence/return-abi/medians.tsv)

Both callback paths already carry an interface-valued scalar or loan. The Outcome constructor places that interface in a returned struct. The Value path returns the same interface. Neither ordinary resolver allocated in the component tests. The disassembly shows an error check followed by a nil operation check for Outcome or an inlined concrete interface type assertion for Value. Both ordinary branches return before `managed`, even if a previous call created an owner. They neither lock the account nor access the scope’s atomic pointer. In scalar-only and loan-only queries, `begin` skips allocation, `detach` skips handoff for a zero owner and `Close` skips its drain. The witnesses check the empty owner at entry and on the result. Legacy VM resource tracking and closure remain active. [Operation overlay](testdata/overlay.go) · [Dispatch and handoff](../own-r3a/testdata/protocol.txt) · [Result disposal](../own-r3a/testdata/result.txt) · [Runner](testdata/managed.txt)

Escape diagnostics show one escaping closure that captures the existing value interface in both construction benchmarks. The Value conversion to an interface carries the descriptor pointer without a second boxing allocation, but constructing that escaping pointer costs an extra 8 bytes and one allocation. The Value resolver's separate escaping closure checks the operation's result before private drain. Its 16 bytes and one allocation account for the managed-path increment observed with cached descriptors. These measured allocations describe this descriptor and guard implementation. [Compiler and dispatch excerpts](evidence/return-abi/compiler.txt)

A separate four-round replay of the focused comparison reproduced the allocation counts. The median paired change for Value on 128 fixed scalar calls moved from −4.76% to +8.08%. The change in direction makes the timing evidence too weak to select an ABI on ordinary dispatch speed. The replay again measured one additional allocation for constructing the captured Value request and one for guarding the result of each managed operation. [Replay samples](evidence/return-abi/replay.txt) · [Replay medians](evidence/return-abi/replay.tsv)

These results are local to one pinned toolchain, CPU and deterministic provider. They do not qualify production throughput, real storage I/O, every arity or every codec and custom value shape. The standalone component costs describe their own workloads. The query deltas include surrounding VM work and are not obtained by subtracting component medians.

## Reproduction and verification

From the repository root, use the previous research fixtures at `5646077655ca34297c2deaca33a73f1f781d2ff6` plus this addendum. The generator composes the unchanged R3b overlay and writes its only new dispatch and resolver sources into a temporary overlay. The addendum is confined to maintainer research and its executable fixtures. [Generator](testdata/returnabi/overlay.go) · [Prior verification and independent review](reproduce.md)

```sh
root=$(pwd)
bundle="$root/docs/maintainers/architecture/own-r3b"
out=$(mktemp -d)
export GOCACHE="$out/gocache"
probes='^(TestR3ABI|TestR3b(RegisteredSQL|PrivateTraversal|ExecutionAndResumeCancellation|PropagatingVMPanic|RevokedWorker|Detached|LegacyLoan)$)'
for mode in outcome value; do
  (cd "$bundle" && go run testdata/returnabi/overlay.go "$root" "$out/$mode" "$mode")
  go test -c -overlay "$out/$mode/overlay.json" -o "$out/$mode/vm.test" ./pkg/vm
  "$out/$mode/vm.test" -test.run "$probes" -test.cpu=1 -test.v > "$out/$mode/probes.txt"
done
go run "$bundle/testdata/returnabi/campaign.go" "$out/outcome/vm.test" "$out/value/vm.test" > "$out/bench.txt"
python3 "$bundle/testdata/returnabi/summarize.py" < "$out/bench.txt" > "$out/medians.tsv"
for mode in outcome value; do
  go test -race -c -overlay "$out/$mode/overlay.json" -o "$out/$mode/race.test" ./pkg/vm
  "$out/$mode/race.test" -test.run '^TestR3ABI' -test.count=3 -test.cpu=1 -test.v > "$out/$mode/race.txt"
  go test -c -overlay "$out/$mode/overlay.json" -o "$out/$mode/escape.test" \
    -gcflags='github.com/MontFerret/ferret/v2/pkg/vm=-m=2' \
    -gcflags='github.com/MontFerret/ferret/v2/docs/maintainers/architecture/own-r3b/testdata/returnabi/author=-m=2' \
    ./pkg/vm 2> "$out/$mode/escape.txt"
  go tool objdump -s 'vm\.\(\*r3Execution\)\.resolveABI$' "$out/$mode/vm.test" > "$out/$mode/dispatch.s"
done
go test -count=1 -v ./docs/maintainers/architecture/own-r3b/testdata/returnabi/author
go test -race -count=3 ./docs/maintainers/architecture/own-r3b/testdata/returnabi/author
go test -v -count=1 -run '^(TestRegisterFunctions|TestRegisterFunctionsAllowsArityOverloads|TestRegisterFunctionsIsAtomic|TestTypedBinders|TestTypedBinderErrorsAndNilResults|TestTypedBinderArgumentPositions)$' ./pkg/sdk
go test -v -count=1 -run '^(TestCallContextAfterFunc|TestCallContextWithoutAfterFunc|TestAcquireRevokedWorkerRetainsChargeDuringRollback|TestMaterializerAdmission|TestOverlappingDetachedResults|TestLateMaterializerFactoryRollsBack)$' ./pkg/internal/invocation ./pkg/internal/materialization ./pkg/sdk
python3 "$bundle/testdata/returnabi/summarize.py" < "$bundle/evidence/return-abi/bench.txt" | diff - "$bundle/evidence/return-abi/medians.tsv"
python3 "$bundle/testdata/returnabi/summarize.py" < "$bundle/evidence/return-abi/replay.txt" | diff - "$bundle/evidence/return-abi/replay.tsv"
git diff --check 5646077655ca34297c2deaca33a73f1f781d2ff6
```

The regular runs passed eight Outcome and ten Value ABI probes plus seven unchanged R3b controls per overlay. The race detector passed three repetitions of all 18 ABI probes. Both external registrations and the current SDK binder witness passed normally and under the race detector. Six stock integration controls and six SDK registration and binder tests passed. The original comparison and replay each validated 144 records and regenerated their 36 summary rows exactly. [Outcome probes](evidence/return-abi/outcome-probes.txt) · [Value probes](evidence/return-abi/value-probes.txt) · [Outcome race run](evidence/return-abi/outcome-race.txt) · [Value race run](evidence/return-abi/value-race.txt) · [Author run](evidence/return-abi/author.txt) · [Stock controls](evidence/return-abi/controls.txt)

## Independent review

The reviewer inspected the original staged 24-file candidate against the review policy and baseline at `5646077655ca34297c2deaca33a73f1f781d2ff6`. The review traced both resolvers through the same operation runner and disposal path, checked the SDK migration inventory, and found no material issues. Both `vm.test -test.run '^TestR3ABI' -test.cpu=1 -test.count=1` and `race.test -test.run '^TestR3ABI' -test.cpu=1 -test.count=3` passed in each overlay. An independent decimal parser reproduced all 144 samples and 36 summary rows. The supplied summarizer reproduced the TSV exactly. Formatting, 41 relative links and anchors, the staged whitespace check, and the research-only scope check passed. Final wording also records the existing JSON and MessagePack map-key stringification path. [Review policy](../../../../REVIEW.md)

## Publication checks

The follow-up added the SDK normalization witness and replay above. A separate decimal calculation found that the summarizer’s six-significant-digit default rounded the replay’s 128-call dependent Value median from 127,627.5 to 127,628 ns/query. Increasing the output precision preserved that half nanosecond and left the original summary unchanged. Both sets of medians, ranges, allocations and paired changes then matched the decimal calculation. The resolvers, runner and timed workloads are unchanged from the independent review.
