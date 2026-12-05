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
| Native result | Use `exec.Native`, `Expect().ExecNative` or `spec.NativeStep` with an independently specified Go literal. For example, `exec.Native("RETURN 1", int64(1))` requires a Ferret Int and `exec.Native("RETURN 1.0", float64(1))` requires a Float. |
| Explicit host or resource behavior | Use `Expect().ExecResult` or `spec.InspectResultStep` for synchronous inspection of an open `*vm.Result`. The callback may explicitly adopt fixture-owned resources or materialize once under the VM ownership contract. The runner closes the result. |
| Execution error | `exec.Error` checks presence. `ErrorAs(query, target)` and optimizer `OpcodeErr` use `errors.Is` for identity or a sentinel category, including wrapped causes. `ErrorStr` compares the entire `err.Error()` string. Use `ShouldBeRuntimeError` for a typed VM diagnostic and its exact message, note or rendering. Use its explicit `Contains` fields for promised fragments of formatted output. |
| Failure phase | Only `VM.Run` supplies execution faults, including its binding and warmup diagnostics. Check invalid environments and rejected bytecode at their constructors. Program-builder errors are fixture failures. Observation and result/VM close errors independently fail the test. Sequence panic expectations cover the call to `VM.Run`. |

Use `ExpectedRuntimeError.Kind` for the structured VM category and
`ExpectedError.PrimarySpan` for the exact primary byte range. For an exact
ordered diagnostic collection, set `ExpectedMultiError.Number` and provide
one expected entry per position. With the count omitted, each supplied entry
must match its position in the diagnostic prefix.

Encoded assertions run after encoding and result closure. Native assertions run
before result closure. Both runners close results on success, failure and panic
and report close errors independently. A sequence closes each result before
advancing to the next step.

Native literals use `nil` for None, `bool`, `int64`, `float64`, `string`,
`time.Time`, `time.Duration`, `[]byte`, `[]any` for Array, `native.List` for a
buffered List such as a `FOR` result, and `map[string]any` for Object. Float
observations preserve the binary representation. DateTime observations preserve
the instant (including nanoseconds), location name, zone name and offset at the
instant. Array order and object key presence are significant. Object order is
unspecified. Use `test/spec/native.Capture` within the source value's lifetime
to retain a detached observation, then `Match` against a literal or `Compare`
against another capture.

When composing specs, an expectation-only extender inherits the input. An
extender with a source expression or a program builder replaces the input.
Sibling specs keep independent option lists when extended with `Env`, `VM`
or `Compose`. A factory owns mutable values captured by those options.
A value-only override inherits the existing assertion.
Set the extending spec's `Exec.Result` to `spec.NewExpectation(nil, nil)` to
expect None with a native assertion. `spec.NewExpectation(nil)` preserves the
inherited value.

The capture uses only concrete native values. It allows 32 levels below the
root, 4,096 value visits and 1 MiB of string, key, binary and time-zone data.
Nonempty objects must pass the runtime's bounded backing check, which accounts
for dictionary allocation history, property names and sparse VM shapes.
Cycles, malformed values, lazy ranges, regexps, opaque host values and resources
fail observation. Capture invokes no host hooks and takes no ownership. A
specialized callback can inspect host objects using the fixture's explicit
contract. Keep live values and the result inside the callback's lifetime.
Use synchronous checks, with no `t.Parallel` or live-result access in `t.Cleanup`.

The [Task 2.1 harness qualification](core-testing-specification.md#12-task-21-harness-qualification)
and [Task 2.3 native observation qualification](core-testing-specification.md#14-task-23-native-observation-qualification)
record the paired controls and the boundary of observable cleanup errors.

## Optimization and fixture isolation

Use `exec.RunSpecsLevels`, `exec.RunSequencesLevels` or
`exec.RunRoundTripsLevels` for source execution at explicitly selected levels.
Pass `spec.AllOptimizationLevels()...` for None, Basic and Full, or pass the
required levels in order. Each selected level configures its own compiler.
The runners check successful compilation against the effective optimization
and debug metadata before running the program. Use separate single-level
calls for mode-specific expectations. A named skip with a reason records
an exclusion and supplies no passing evidence for that level.

The legacy execution, sequence and round-trip helpers default to None and
Full for source. The compile helpers require at least one case.
`compile.RunSpecs` defaults to None, as does `compile.RunSpecsLevels` when
levels are omitted. Compile-only cases may require successful compilation
implicitly or supply program or diagnostic expectations. They
publish `Compiler/<level>` outcomes. A compile-only case passed to a legacy
mixed runner is identified by a `CompileOnly/` prefix. Fixed bytecode in a
static case list uses `VM/Program` once. Legacy per-level case factories can
supply distinct fixed inputs on separate invocations, each under `VM/Program`.
A custom program builder owns its program construction, including any
compilation it performs. Its caller-supplied label does not establish an
effective optimization level. For the debug compiler profile, use
`exec.RunDebugSpecs`. It validates source-point emission with an explicit
return and executes with effective None under `VM/Debug`. Sources with no
executable statements can have zero points. Use the debugger suites for
stepping and retained debug execution behavior.

An execution fixture owns mutable parameters, collections, host closures,
recorders, resources and VM option state. Attach a factory with `WithFixture`
or `RoundTrip.Fixture`. Allocate those objects inside the factory or an
environment registrar that the runner invokes for each new environment. A
static `WithParam` or `WithFunction` option can capture the same mutable value
or closure across executions. Share immutable dependencies through static
options. Option order is stdlib, runner, case, then fixture.

```go
probe := exec.ErrorAs(`RETURN FAIL_ONCE()`, sentinel, "host fault").WithFixture(
    func(*testing.T) (spec.Fixture, error) {
        calls := 0
        return spec.Fixture{
            Env: []vm.EnvironmentOption{vm.WithFunction("FAIL_ONCE",
                func(runtime.CallContext, ...runtime.Value) (runtime.Value, error) {
                    calls++
                    return nil, sentinel
                })},
            After: func(t *testing.T) {
                if calls != 1 {
                    t.Errorf("host calls = %d, want 1", calls)
                }
            },
        }, nil
    },
)
exec.RunSpecsLevels(t, []spec.Spec{probe}, spec.AllOptimizationLevels()...)
```

`Fixture.After` observes the attempt after result and VM closure, including
an expected runtime failure. Keep expectations independent of execution and
use detached values for arguments and traces. Keep runner callbacks
synchronous. Constructors report their own
errors. A factory can register `t.Cleanup` as it acquires resources that it
owns, including during partial setup.

`Sequence.Fixture` constructs the shared fixture once for the sequence. The
runner constructs one VM and a fresh environment for each step. An existing
step `EnvFactory` supplies the entire environment when set. `SequenceStep.After`
observes the step after its result closes and before the next execution, and
the sequence fixture's `After` observes state after VM closure. Select the
whole sequence when qualifying its shared state and VM reuse. The explicit
source runner rejects a later step selected without its prerequisites.

Round trips compile once for each selected level and decode before execution.
The `original` and `decoded` leaves construct independent fixtures, run in
separate VMs and each check the authored expectation. Use `ExpectNative` for
type-faithful results or `Expected` for encoded JSON assertions. Set
`MessagePackArtifact` to exercise the framed binary codec. Use `Check` for
program metadata or opcode contracts.

Use exact named `verify-fast` selections for individual executions and
`go test -json -count=1` to verify all required leaves of a matrix. Account for
the authored case, level, artifact variant and sequence step. A passing parent
alone does not show that a required child ran. Count compile-only, debug and
prebuilt outcomes under their own paths. See the
[Task 2.4 qualification](core-testing-specification.md#15-task-24-execution-isolation-qualification)
for controls and cost measurements.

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
