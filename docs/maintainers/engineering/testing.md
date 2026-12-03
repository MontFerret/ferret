# Testing and Performance

This guide defines Ferret's shared testing, validation, and benchmark policy.
See [Development workflow](workflow.md) for commands, tool requirements, test
locations, and CI mechanics.

## Contract ownership

Add or update tests for every behavior change. Test at the layer that owns the
contract and add integration coverage when behavior crosses package boundaries:

* Parser syntax belongs in parser tests or fixtures.
* Compiler semantics belong in compiler tests, including diagnostic category and
  span assertions when relevant.
* Bytecode emission requires compiler or integration coverage, not only VM
  behavior tests.
* VM opcode behavior requires VM tests and integration coverage when visible to
  users.
* Stdlib behavior should be exercised through FQL whenever practical.
* Embedding behavior requires top-level API coverage.
* Debugger protocol and inspection behavior should be separable from normal VM
  execution tests.

## FQL specification assertions

Choose the observation that the case promises.

| Observation | Assertion contract |
| --- | --- |
| Decoded output | `exec.S`, `Items`, sequence results and `spec.Exec` observe serialized JSON. Callbacks receive numbers as `encoding/json.Number`, including inside arrays and objects. Use `assert.Equal` for value comparisons and `Items` for positional comparisons. It is possible to assert a numeric-looking string independently of a number. |
| JSON or exact bytes | `Array`, `Object`, `JSON` and artifact round trips compare exact decimal values, array order and object keys. Equivalent decimal spellings compare equal. A Go float used as a JSON expectation supplies its serialized decimal spelling. A valid JSON string argument to `EqualJSON` supplies a document. Other plain strings supply string values. Use `json.RawMessage` to require a document and `Raw()` with a string expectation to check exact encoded text. |
| Native numeric type | Inspect `vm.Result.Root()` while the result is open. Use a Go type assertion and an independent expected value to distinguish `runtime.Int` from `runtime.Float`. For plain Go numbers, `assert.Equal` compares the actual binary float value to integers exactly. |
| Execution error | `exec.Error` checks presence. `ErrorAs(query, target)` and optimizer `OpcodeErr` use `errors.Is` for identity or a sentinel category, including wrapped causes. `ErrorStr` compares the entire `err.Error()` string. Use `ShouldBeRuntimeError` for a typed VM diagnostic and its exact message, note or rendering. Use its explicit `Contains` fields for promised fragments of formatted output. |
| Failure phase | Only `VM.Run` supplies execution faults, including its binding and warmup diagnostics. Check invalid environments and rejected bytecode at their constructors. Program-builder errors are fixture failures. Observation and result/VM close errors independently fail the test. Sequence panic expectations cover the call to `VM.Run`. |

Ordinary specs and sequence steps close the VM result after encoding and before
invoking result assertion callbacks. They also close the result if encoding
fails or panics.

The [harness qualification](core-testing-specification.md#12-task-21-harness-qualification) records the paired controls and the boundary of observable cleanup errors.

## Validation

Run the narrowest relevant command first, then broaden validation in proportion
to risk. Use the [local verification tiers](verification.md) and existing
`Makefile` and `.github/workflows/build.yml` commands. Changes that cross
packages or match CI coverage should finish with the corresponding
repository-level test target.

For generator-input changes, follow the
[parser generation workflow](workflow.md#parser-generation). Re-run affected
validation after every review-driven change.

Run `make fmt` when handwritten Go formatting is affected and inspect its broad
rewrite surface. Run `make lint` for lint-sensitive code or public API changes
when the required tools are available.

## Significant changes and benchmarks

A change is significant when it could reasonably affect execution throughput,
compile time, common-path latency, allocations, memory reuse, pooling, cleanup,
materialization, optimizer output, or code generation.

This commonly includes changes in `pkg/vm`, `pkg/runtime`, `pkg/compiler`,
`pkg/bytecode`, `pkg/encoding`, parser/compiler hot paths, ownership tracking,
caching, pooling, register allocation, or debugger hooks on execution paths.
Documentation-only, test-only, formatting-only, and behavior-neutral rename
changes are normally not significant.

For a significant change:

1. Run the relevant benchmark before implementation and save the baseline.
2. Run the same benchmark command after implementation with the same environment.
3. Compare `ns/op`, `B/op`, and `allocs/op` where available.
4. Investigate meaningful regressions before completing the task.
5. Add a benchmark when no relevant one covers the changed hot path.
6. Record the exact commands and summarized delta.

Never trade clear correctness or maintainability for a speculative
micro-optimization. See [Engineering principles](principles.md#correctness-before-optimization)
for the broader priority of correctness, lifecycle, and ownership.
