# Core testing architecture and behavioral verification

## 1. Executive summary

Ferret already has tests that can distinguish a bad implementation from a good one. For example, a mixed-number comparison test specifies which of two adjacent large values is greater, a host-call test records the order of three calls, and an engine construction test injects failures and counts cleanup. The main weakness is that an FQL author can express an equally precise expectation in the shared runner and receive a pass for the wrong answer. The first pre-Beta investment should be making those expectations enforceable, then using them on a small set of high-risk contracts.

The most urgent language decision is the original loop variable's lifetime after `COLLECT`. Public documentation takes it out of scope. An isolated program still returned grouped values through that variable at None, Basic and Full. Related acceptance cases are skipped. The [reproduction and assertion controls](#4-confirmed-test-effectiveness-findings) explain how these results coexist with a passing standard tier.

This is the Stage 1 audit of v2 Core at `49c1ad8cd9e5016d6e353d752283054ede2d4196` on 2026-12-03. Sections 2–4 describe evidence at that revision. Sections 5–10 propose work for maintainer approval. Section 11 identifies decisions that affect what can count as a pass. The report qualifies the sampled contracts and verification paths. It does not certify v2 for release. [Audit issue][s1] · [Pre-Beta initiative][parent]

## 2. Existing architecture and measured baseline

| Layer | Where a maintainer finds the evidence | What actually runs |
| --- | --- | --- |
| Package contracts | [Package ownership](../architecture/overview.md#package-ownership), [testing policy](testing.md) | Go discovers `Test*`, executable examples and `Fuzz*` seeds in the selected packages. Table tests, local fakes, errors.Is/As, exact literals and call counts cover positive and failure paths. Compiler, runtime and VM internals have direct tests. |
| Cross-package FQL | [Integration suites](../../../test/integration), [specification helpers](../../../test/spec) | Compiler suites inspect diagnostics, metadata and bytecode. Optimization suites can assert register/opcode shape and execute the result. VM suites run source and prebuilt programs. Formatter suites check text, reparsing or idempotence as specified by the case. Each Go test chooses its runner. |
| Public surfaces | [Root API](../../../embedding_public_test.go), [portable adapter](../../../uapi), [compatibility](../../../compat) | Downstream-style imports exercise the façade, UAPI exercises adaptation and native delegation, and compatibility tests exercise v2 wrappers. These are distinct from running an external implementation of FQL. |
| Host boundaries | [Security suite](../../../test/security), [SDK](../../../pkg/sdk), [native engine](../../../pkg/engine) | Local fixtures exercise filesystem roots, network policy, request counts, resource ownership and session limits. Some tests require loopback TCP/UDP, temporary files, or a working local Git remote. |
| Existing generation | [Parser editing corpus](../../../test/integration/compiler/compiler_diagnostic_classification_test.go), [runtime object model test](../../../pkg/runtime/object_backing_test.go), [HTTP fuzz targets](../../../pkg/net/http/policy_fuzz_test.go), [lexer fuzz target](../../../pkg/parser/lexer_listener_test.go) | Five native fuzz targets. Ordinary root tests run their seeds. The editing test checks 116 named cases and derives 727 distinct edits. `TestObjectBackingMixedWritesAndRemovals` already generates 600 operations per capacity hint against an independent Go map with fixed PCG seeds. |
| Tooling and CI | [Make targets](../../../Makefile), [build workflow](../../../.github/workflows/build.yml), [workflow inventory](../../../.github/workflows), [local guide](verification.md) | Root `./...` stops at nested module boundaries. Full adds `apiref`, `apipublish` **and** `benchmonitor`. The guide's reference to two API tooling modules omits the third tool from its account of full. `make test` alone omits the harness's own `test/spec/...` tests. |

**Measurement conditions.** Repository root, initially clean, Darwin 25.6.0 arm64, Go 1.27.4, GNU Make 3.81, Apple clang 21.0.0, Git 2.56.1, `GOTOOLCHAIN=auto`, no active Go workspace. The root and three tooling modules specify Go 1.26.0. Make defaults to `CGO_ENABLED=0` and explicitly enables CGO for the race suites. We retained the existing build/module caches. Standard forced fresh test results. Full used normal cache policy. The installed staticcheck 0.8.2 and revive 1.17.1 differ from Make's pinned 0.7.0 and 1.15.0. Hosted evidence covers the CI setup. No cold-build or repeatability distribution was measured.

| Local command, run from root unless noted | Exit and elapsed wall time | Interpretation |
| --- | --- | --- |
| `/usr/bin/time -p make verify-fast` | 2, 0.07 s on first attempt | Sandbox denied the Go build cache before test execution. |
| `/usr/bin/time -p make verify-fast`, with normal cache access | 0, 14.35 s | Seven fresh leaf cases in `TestQueryPayloadDirectAtomicFormsParse`, zero skips. |
| `/usr/bin/time -p env GOFLAGS='-count=1 -json' make verify` | 0, 68.52 s | Fresh root tests. Of 95 package outcomes, 81 passed and 14 reported no test files. Package elapsed times overlap. Compiler integration took 33.386 s and VM integration 24.776 s. |
| `/usr/bin/time -p make verify-full` in the original workspace | 2, 208.08 s | Race/unit, integration, security and harness phases passed or used normal cached results. Revive reported 216 findings in two generated files in a pre-existing, ignored `bin/website-output-docs/core-snapshot` directory. The CLI build was not reached. |
| `/usr/bin/time -p env PATH="$audit_bin:$PATH" GOTOOLCHAIN=go1.26.9 make verify-full` in a clean detached clone of the audited SHA | 0, 259.36 s | All phases completed, including the three nested tooling modules, harness checks, lint and CLI build. `$audit_bin` was a temporary directory containing staticcheck 0.7.0 and revive 1.15.0. Checkout, toolchain, binaries and cache hits differ between the full attempts. Their times are not a performance comparison. |

For the clean run, set `audit_dir=$(mktemp -d)` and use `git clone --local --no-hardlinks --no-checkout . "$audit_dir/clean"` from the audited repository and `git -C "$audit_dir/clean" checkout --detach 49c1ad8cd9e5016d6e353d752283054ede2d4196`. Set `audit_bin="$audit_dir/bin"` and run `mkdir "$audit_bin"`. Build the two lint tools there with `GOBIN="$audit_bin" GOTOOLCHAIN=go1.26.9 go install honnef.co/go/tools/cmd/staticcheck@v0.7.0` and `GOBIN="$audit_bin" GOTOOLCHAIN=go1.26.9 go install github.com/mgechev/revive@v1.15.0`. A preliminary offline install could not resolve module deprecation metadata. The normal pinned installs succeeded.

**Counting the standard run.** Group `go test -json` terminal events by package and test name. Names beginning with `Test` yielded 2,626 top-level passes and three skips, and 14,419 passing and 31 skipped subtest events (including intermediate parents). Six examples, five fuzz parents and 41 seed cases passed. Of 34 named skips, 24 were in VM integration, six in compiler integration and four in width-dependent SDK, object and VM data tests. The three `fail` events named `unexpected panic` and its descendants came from the deliberate inner `testing.RunTests` in `TestSequenceRunnerFailsUnexpectedPanics`. The enclosing assertion and package passed. Counting raw failure strings or adding parents to leaves as independent contracts would misreport this run. [Sequence control](../../../test/spec/sequence_runner_test.go) · [Named selection evidence](../../../scripts/verify-test/evidence.go)

**Hosted baseline.** The push build on this exact SHA passed all seven jobs in 4m29s workflow wall time. Job start-to-finish durations were 20s for security, 4m25s for race, 1m27s for static analysis, 2m17s/1m58s for builds on Go 1.26/1.27 and 2m00s/2m11s for Linux/386 on those versions. The builds generate parser output, compile and run package/UAPI coverage. The 386 jobs both compile and execute tests. The race job runs unit and integration targets. Query with `gh run list --repo MontFerret/ferret --commit 49c1ad8cd9e5016d6e353d752283054ede2d4196` and `gh run view 47010199569 --repo MontFerret/ferret --json headSha,event,jobs`. These are hosted push measurements for the same workflow used by PRs. CodeQL, benchmark diagnostics/nightly/maintenance and release publication or notification workflows have other responsibilities. [Hosted build](https://github.com/MontFerret/ferret/actions/runs/47010199569) · [Workflow definitions](../../../.github/workflows)

## 3. Behavioral contract coverage assessment

Each row names the **owner and contract source**, a concrete test and its oracle, its configurations and the limit of the evidence. **Covered** applies to the stated observation. **Partially covered** identifies an untested observation or mode. **Missing** means the named evidence path could not be found in the audited scope. **Ambiguous contract** requires an owner decision. **Not applicable** excludes a configuration for a documented reason. High priority means the issue can admit a wrong public result, side effect or lifetime. Medium means the sampled behavior already has a usable control or has narrower applicability.

| Owner and contract source | Executable evidence and oracle | Applicability, status and priority |
| --- | --- | --- |
| Lexer/parser — [grammar](../../../pkg/parser/antlr) and [diagnostic policy](../architecture/overview.md#diagnostics-and-formatting) | [`TestLexerRecognition` and `TestParserDiagnosticBudgets`](../../../pkg/parser/lexer_listener_test.go) count listener events and assert retained diagnostics. [`TestParserDiagnosticClassification`](../../../test/integration/compiler/compiler_diagnostic_classification_test.go) supplies literal messages and byte bounds for malformed and repaired neighbors. | **Covered, high** for these recognition/recovery cases, including eager buffering and finite limits where tested. Optimizer modes are **not applicable** to recognition. General edit checks enforce span bounds, internal-error absence and Compile/Analyze agreement, a weaker oracle for the intended repair. |
| Compiler — [shared source validation](../architecture/overview.md#shared-source-validation) and [FQL UDFs][udf] | [`TestAnalyzeCapturesResolveOriginalSymbolsAndRejectFalseIdentities`](../../../pkg/compiler/analysis_test.go) checks the referenced declarations. [`TestUDFTransitiveCaptures`](../../../test/integration/vm/vm_udf_test.go) supplies literal results for forward calls, recursion and shadowing. | **Partially covered, high**. Analysis and execution check different obligations. Default exec covers None/Full. Parameterize the capture examples for Basic as well. |
| Compiler/VM — [grouping and binding lifetime][for], [aggregate lowering](../architecture/runtime.md#vm-execution) | [`TestCollectAggregateReductionEmission`](../../../test/integration/compiler/compiler_aggregate_reduction_test.go) counts required instructions/host calls and checks protected targets. [`TestCollectAggregateIndependentOfMath`](../../../test/integration/vm/vm_aggregate_independence_test.go) checks literal outputs with no public math registration, also after JSON/MessagePack artifact round trips. | **Covered, high** for sampled lowering and grouped/empty results at all three levels. **Partially covered, high** for post-`COLLECT` scope. The [loop-binding cases](../../../test/integration/vm/vm_for_in_collect_test.go) skip before compilation. See section 4. |
| Compiler optimizer — [optimization policy](../architecture/overview.md#optimization-policy), [concat lowering decision](https://github.com/MontFerret/ferret/pull/903) | [`TestConcatChainPreservesLeftToRightEvaluationOrder`](../../../test/integration/vm/vm_concat_chain_test.go) independently expects both `a-x-b-y-c` and the trace `a,b,c`. [`TestBasicDoesNotCoalesceRegisters`](../../../test/integration/optimization/register_coalescing_test.go) also checks the intended pass boundary. | **Partially covered, high**. Concat constructs a fresh log for None/Full. Basic has a pass-specific test. **Missing** in the shared exec runner is one way to require all three actual compilations with an independent typed value, error and per-run trace. |
| Bytecode — [program representation](../../../pkg/bytecode/program.go), [validation contract](../../../pkg/bytecode/validation.go) | [`TestValidateProgram`](../../../pkg/bytecode/validation_test.go) constructs invalid register, opcode, jump and catch operands and checks sentinel errors. Compiler aggregate emission above checks catch coverage before VM execution. | **Covered, high** for listed structural faults and example compiler/VM agreement. A hand-built program has no optimization mode. Validator acceptance alone proves little about what a valid instruction computes. |
| VM — [execution, frames and ownership](../architecture/runtime.md#vm-execution) | [`TestResetDrainsLeakedFramesBetweenFailedRuns` and `TestStrictWarmupFailureIsRepeatableUntilEnvironmentFixed`](../../../test/integration/vm/vm_runtime_regressions_integration_test.go) reuse one VM. They check stable reported frame depth across failures, then, in the warmup case, a repaired environment returning 7. [Cell overwrite test](../../../pkg/vm/vm_cell_lifecycle_test.go) checks register ownership and exact close counts. | **Covered, high** for the selected transitions in the sequence's None/Full and the direct VM case. Equal stack depths alone cannot establish that the stack was correct on the first failure. |
| Runtime values — [integer width and comparison](../architecture/runtime.md#equality-comparison-and-hashing) | [`TestMixedNumericComparisonIsExact` and `TestEqualNumericValuesHaveEqualHashes`](../../../pkg/runtime/numeric_compare_test.go) exercise both directions, signed zero, representability and hand-selected equal pairs. [`TestToDuration`](../../../pkg/runtime/duration_conversion_test.go) supplies typed time values and error neighbors. | **Covered, high** for these direct runtime cases. **Partially covered** when observed through generic FQL output. Encoded digits and mathematical equality cannot establish native result type. |
| Collections — [array order and copy](../stdlib/arrays.md), [traversal ownership](../stdlib/collections.md) | [`TestMutableArrayOperations` and `TestMutableArrayPartialRemovalFailure`](../../../pkg/stdlib/arrays/mutable_contract_test.go) check mutation and intermediate state. [`TestKeyGroupCollectorSeparatesHashCollisions`](../../../pkg/vm/internal/data/collector_hash_collision_test.go) gives two distinct labels hash 7 and expects independent stored values. [`TestOwnedScans`](../../../pkg/stdlib/collections/scan_contract_test.go) observes iterator cleanup. | **Covered, high** for those direct contracts. Test ordering only where the operation promises it. A reference Go map supplies lookup/size expectations, not an iteration order. |
| Standard library — [category contracts and cancellation](../stdlib/README.md), [object operations](../stdlib/objects.md) | [`TestObjectContracts`](../../../test/integration/vm/vm_object_contract_test.go) checks merge/keep behavior, absent versus present-`none` keys and arity messages. [Canonical math](../../../test/integration/vm/vm_math_canonical_test.go) explicitly asks FQL for type and precision at numeric boundaries. | **Partially covered, high**. Both suites include all three modes. Catching any error suffices for several invalid object arguments, so category/argument attribution could regress. Package tests are needed for host ownership and joined failures. |
| Resource management — [acquisition, rollback and close](../architecture/runtime.md#resource-ownership) | [`TestNewRollsBackResourcesAtEveryConstructionStage` and `TestEngineResourceCleanupIsOnceOnly`](../../../pkg/engine/engine_resource_test.go) inject failures, record callbacks and re-close. [`TestNativeCanceledEnvironmentConstructionReleasesCapacity`](../../../pkg/engine/native_lifecycle_test.go) checks capacity after cancellation. | **Covered, high** for injected native transitions. Direct native, race and 386 have different evidence. Do not infer heap-leak freedom or the ability to interrupt arbitrary blocking hosts from these checks. |
| Embedding — [native lifecycle](../architecture/runtime.md#engine-plan-and-session-lifecycle), [portable ownership](../architecture/universal-api.md) | [`TestPublicEngineRunPreservesOptionsOutputAndCleanup`](../../../embedding_public_test.go) checks the public result and session/plan close order. [UAPI close tests](../../../uapi/close_test.go) verify borrowed ownership, once-only cleanup and causes. [`TestRealOutputContextsAndSessionReuse`](../../../uapi/output_execution_test.go) exercises real output. [Compatibility registration](../../../compat/compiler/compiler_test.go) checks callable behavior and reported spelling. | **Covered, high** for these façade, native, portable and adapter promises. They run in root-module verification. Wire transport, installed clients and v1 runtime parity are outside this evidence. |
| Debugger — [debug compilation and inspection](../architecture/debugger.md) | [`TestNewDebugExecutionObservesSourcePointsWithoutMutatingPlan`](../../../pkg/vm/source_point_test.go) compares instructions before/after attachment and checks stops. [`TestAdmittedResumeReleasesStoppedValues`](../../../pkg/debugger/inspection_page_test.go) and [portable reference lifetime](../../../uapi/debug_contract_test.go) check invalidation. | **Partially covered, high**. Effective debug level is None. A normal-versus-stepped pair with the same literal result and host trace would test execution transparency beyond the plan/handle assertions. Basic/Full debug code generation is **not applicable**. |
| Host functions and services — [engine boundaries](../architecture/engine-boundaries.md), [capacity and cancellation](../architecture/runtime.md#engine-plan-and-session-lifecycle) | [`TestQueryExpressionClausesEvaluatedOnce`](../../../test/integration/vm/vm_queryable_test.go) records calls and arguments. [Public network policy](../../../embedding_public_test.go) checks denial identity and server request count. [Plan capacity tests](../../../pkg/engine/plan_test.go) check admission and release. The [security tests](../../../test/security) exercise configured boundaries through the public surface. | **Partially covered, high**. A shared query log spans None/Full. Roots, HTTP policies and pool permits have specific limits. General instruction/memory quotas and termination of arbitrary hosts require a separately agreed contract. |
| Formatter — [canonical layout and meaning](../architecture/overview.md#diagnostics-and-formatting) | [Coalesce layout and round trip](../../../test/integration/formatter/formatter_coalesce_test.go) compares literal expected text and formats twice. | **Partially covered, medium**. A stable but meaning-changing rewrite can pass idempotence. Pair reviewed original/formatted programs with a value or error oracle. |
| Parser recovery across independent incomplete statements — [diagnostic qualification](../architecture/parser-diagnostics-review.md) | The qualification records an incomplete WAITFOR comparison followed by an incomplete LET. Correcting the first exposes the second. [WAITFOR ownership tests](../../../test/integration/compiler/compiler_errors_syntax_waitfor_test.go) check specific spans and sibling errors for selected inputs. | **Ambiguous contract, medium** for requiring both reports in that particular edit state. The earlier qualification documents a limit. The parser owner must decide the recovery promise before adding a required expectation. |

## 4. Confirmed test effectiveness findings

| Finding | Evidence at the audited revision | Consequence and disposition |
| --- | --- | --- |
| An explicit error expectation can pass for the wrong error. | `exec.ErrorStr` and `exec.ErrorAs` pass their expectation to `ShouldBeError`, a unary assertion. The extra argument becomes failure-description text. [Constructors](../../../test/spec/exec/spec.go) · [Assertion wiring](../../../test/spec/assert/assertions.go) · [Destructuring cases](../../../test/integration/vm/vm_destructuring_test.go) | Division and modulo controls below demonstrate the false pass. Review existing call sites against the promised message, cause or class before strengthening the helpers. A rejection-only expectation still needs proof that execution reached the intended phase. [Harness][s2] |
| Fixture setup can satisfy an expected FQL failure. | In a disposable test, `RunSpecs(t, []spec.Spec{Error("RETURN 1").Env(vm.WithParam("", runtime.None))})` passed at None and Full. The empty parameter name fails environment construction before the VM runs. The runner forwards the error to the execution assertion. The ordinary and sequence helpers also discard deferred VM close errors. [Environment option](../../../pkg/vm/env_options.go) · [Execution path](../../../test/spec/exec.go) · [Sequence runner](../../../test/spec/sequence_runner.go) | Require evidence of the expected phase. Report setup, observation and cleanup failures separately and preserve each cause even alongside an expected VM fault. [Harness][s2] |
| Generic result comparisons lose runtime information. | `RunInstance` materializes JSON. `RawOutput` means encoded text. Otherwise `ExecInstance` unmarshals to `any`. `Equal` also converts scalar numeric arguments to `float64`, and `EqualJSON` normalizes both operands. [Execution path](../../../test/spec/exec.go) · [Comparisons](../../../test/spec/assert/checks.go) | Distinct consecutive 64-bit integers passed the same expected result in both modes. JSON also cannot prove that a returned number was an Int rather than a Float. Observe native values for semantic claims. Keep byte/text comparisons for serialization. [Harness][s2] |
| A mode label can overstate what ran. | Default exec, sequence and artifact round-trip helpers select None and Full. Compile-spec defaults to None and supports explicit levels. `NewProgramInput` returns the same program without consulting its compiler. The [round-trip self-test](../../../test/spec/exec/roundtrip_test.go) deliberately uses such a program. [Exec selection](../../../test/spec/exec/runner.go) · [Compiler selection](../../../test/spec/compile/runner.go) · [Inputs](../../../test/spec/input.go) | Count source compilations by effective mode. Report “prebuilt” for a fixed artifact. Several suites already instantiate all three compilers explicitly, so extending every default would duplicate work and break count-based fixtures. [Differential verification][s4] |
| A new environment can contain the same mutated object. | The query clause test shares counters and one mock across both runs. Its combined trace cannot assign each event to its mode. The concat test allocates its log inside a per-mode factory. `WithParam` converts once when the option is built. `StateFn` stores state in a package map keyed only by context, with no removal or lock. [Query trace](../../../test/integration/vm/vm_queryable_test.go) · [Parameter helper](../../../test/spec/helpers.go) · [State helper at the audited revision](https://github.com/MontFerret/ferret/blob/49c1ad8cd9e5016d6e353d752283054ede2d4196/test/spec/fn.go) | Keep intentional VM reuse in sequences. Build mutable fixture values, callbacks and recorders per run elsewhere. Shared context state also constrains parallel or long-running harness uses. No observed current data race or measured heap leak is claimed. [Harness][s2] |
| Some diagnostics and selections admit incomplete evidence. | `DiagnosticErrors` iterates over actual items and stops at the expected prefix. Unless `Number` is positive, it can accept a shorter or longer list. The ordinary runner accepts successful compilation with no execution expectation. Sequences require one outcome per **step**, but a zero-step sequence enters no step. [Diagnostic checks](../../../test/spec/assert/checks.go) · [Runner](../../../test/spec/runner.go) · [Sequence runner](../../../test/spec/sequence_runner.go) | Use explicit count and ordered fields for a contract promising the whole list. Keep compile-only cases intentional. A selected parent passing does not prove a required child ran. Require named outcomes for the applicable modes/steps. [Harness][s2] · [Local tiers][local] |
| A skipped case conceals a reproducible contract discrepancy. | Public documentation removes the original loop binding after `COLLECT`. `TestForCollect` skips original-loop-variable access in both modes. In an isolated test, `RETURN FOR i IN [1,2] { COLLECT g = i RETURN g }` returned `[1,2]`. Replacing the final `g` with `i` compiled and returned `[[1],[2]]` at **None, Basic and Full**. [Published contract source][for] · [Skipped case](../../../test/integration/vm/vm_for_in_collect_test.go) | Keep this open for the language owner. All three modes agree on the discrepancy. Before qualifying grouping scope, resolve whether to enforce the published rule or approve a compatibility change. Reuse the skipped cases and record a reason/owner for the disposition. [Language][language] · [Regression corpus][s5] |
| Several green cases establish less than their names suggest. | [Object contracts](../../../test/integration/vm/vm_object_contract_test.go) catch multiple argument failures with the same `"caught"` marker. [Assertion diagnostics](../../../test/integration/vm/vm_testing_diagnostics_test.go) check both `"assertion error"` and stored rendering. [Register coalescing](../../../test/integration/optimization/register_coalescing_test.go) repeats the same `a,b,c,d` program and expectations. | Catch cases prove recovery, golden files protect rendering, and register counts check a pass's output. Credit stronger error identity, semantic correctness or a second distinct case only when an independent expectation establishes it. Review golden changes against the intended text, spans and cause. [Harness][s2] · [Corpus][s5] |

**Isolated controls.** An archive of the audited SHA received two temporary Go test files. The first substituted deliberately wrong observable results in tiny FQL programs, leaving Core and its harness intact. Each cell below ran with `exec.RunSpecs` at None and Full. The second performed the `COLLECT` probe with `compiler.New(compiler.WithOptimizationLevel(level))`, `Compile` and `spec.Run` at each of the three levels. The combined command `/usr/bin/time -p go test -count=1 -v -run '^TestAudit(Controls|Collect)$' ./test/spec/exec` returned 1 in 5.02 s, with the expected assertion failures and the separately identified scope discrepancy. No intentionally broken Core implementation was committed.

| Expected observation | Good FQL | Deliberately wrong FQL | Ordinary assertion on wrong input | Precise control on wrong input |
| --- | --- | --- | --- | --- |
| Integer 9007199254740993 | `RETURN 9007199254740993` | `RETURN 9007199254740992` | `S(query, int64(9007199254740993))` passed | `S(query, "9007199254740993")` with `Exec.RawOutput = true` failed on the different digits |
| Division-by-zero error | `RETURN 1 / 0` | `RETURN 1 % 0` | `ErrorStr(query, "division by zero")` passed | `spec.NewSpec(query).Expect().ExecError(ShouldBeRuntimeError, &ExpectedRuntimeError{Message: "division by zero"})` failed with `modulo by zero` |

Both assertion paths passed on both good inputs. The raw-digits control establishes this integer distinction. Other native types need inspection before encoding. These test-fixture substitutions do not supply a production mutation score.

<details>
<summary>Replay both experiments from the audited source</summary>

Run `audit_src=$(mktemp -d)` and `git archive 49c1ad8cd9e5016d6e353d752283054ede2d4196 | tar -xf - -C "$audit_src"` from the repository root. Save the following as `test/spec/exec/audit_test.go` there and run the combined command above from its root. The `Wrong/Exact` failures show discrimination. The updated scope probe checks both group keys in either order and uses `z` as a known unbound name. Only an undefined-name diagnostic at the final use qualifies as the published rejection. The three `i` failures expose the language discrepancy. [Existing name diagnostic](../../../test/integration/compiler/compiler_errors_test.go)

```go
package exec

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/compiler"
	"github.com/MontFerret/ferret/v2/pkg/diagnostics"
	parserd "github.com/MontFerret/ferret/v2/pkg/parser/diagnostics"
	"github.com/MontFerret/ferret/v2/pkg/source"
	"github.com/MontFerret/ferret/v2/test/spec"
)

func TestAuditControls(t *testing.T) {
	for _, c := range []struct{ name, number, failure string }{
		{"Good", "RETURN 9007199254740993", "RETURN 1 / 0"},
		{"Wrong", "RETURN 9007199254740992", "RETURN 1 % 0"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Run("Legacy", func(t *testing.T) {
				RunSpecs(t, []spec.Spec{S(c.number, int64(9007199254740993)), ErrorStr(c.failure, "division by zero")})
			})
			t.Run("Exact", func(t *testing.T) {
				digits := S(c.number, "9007199254740993")
				digits.Exec.RawOutput = true
				fault := spec.NewSpec(c.failure).Expect().ExecError(ShouldBeRuntimeError, &ExpectedRuntimeError{Message: "division by zero"})
				RunSpecs(t, []spec.Spec{digits, fault})
			})
		})
	}
}

func TestAuditCollect(t *testing.T) {
	for _, level := range []compiler.OptimizationLevel{compiler.None, compiler.Basic, compiler.Full} {
		c, err := compiler.New(compiler.WithOptimizationLevel(level))
		if err != nil {
			t.Fatal(err)
		}
		for _, name := range []string{"g", "i", "z"} {
			t.Run(level.String()+"/"+name, func(t *testing.T) {
				q := "RETURN FOR i IN [1,2] { COLLECT g = i RETURN " + name + " }"
				p, err := c.Compile(t.Context(), source.New("scope.fql", q))
				if err != nil {
					var d *diagnostics.Diagnostic
					var set *diagnostics.DiagnosticSet
					if name == "g" || (errors.As(err, &set) && set.Size() != 1) ||
						!errors.As(err, &d) || d.Kind != parserd.NameError ||
						d.Message != "Variable '"+name+"' is not defined" {
						t.Fatalf("unexpected diagnostic: %v", err)
					}
					start := strings.LastIndex(q, name)
					want := source.Span{Start: start, End: start + len(name)}
					if !slices.ContainsFunc(d.Spans, func(s diagnostics.ErrorSpan) bool {
						return s.Main && s.Span == want
					}) {
						t.Fatalf("missing primary span %v in %v", want, d.Spans)
					}
					return
				}
				got, err := spec.Run(p)
				if err != nil {
					t.Fatal(err)
				}
				if name != "g" {
					t.Fatalf("out-of-scope name compiled, result %s", got)
				}
				var keys []int
				if err := json.Unmarshal(got, &keys); err != nil {
					t.Fatal(err)
				}
				slices.Sort(keys)
				if !slices.Equal(keys, []int{1, 2}) {
					t.Fatalf("group keys %v, want one each of 1 and 2", keys)
				}
			})
		}
	}
}
```

</details>

**Nondeterminism and hypotheses.** The harness supplies a seeded random context and codec registry per execution. Wall time, goroutine scheduling, external host behavior, map enumeration and mutations captured by closures remain relevant. In particular, `assertBlocked` treats 25 ms without a completion as evidence of blocking, and WAITFOR tests poll with timers. A slow worker could satisfy the first observation without reaching the operation being checked. There was no observed flake in this single baseline. Use channel handshakes at admission when strengthening these cases, keep deadlines as outer bounds, and record a failure on its first attempt. Formatting snapshots may share mistakes with the implementation, but source inspection established no incorrect stored golden here. [Debugger timing](../../../pkg/debugger/session_concurrency_test.go) · [WAITFOR fixtures](../../../test/integration/vm/vm_waitfor_event_test.go) · [Session randomness](../architecture/runtime.md#session-randomness) · [Reporting][s7]

## 5. Proposed testing architecture

**Package and FQL evidence.** Keep internal representation assertions at the layer that owns the representation. A compiler test can require a valid catch target or a particular lowering. Pair it with an independently specified FQL result, failure or trace when observable behavior is at stake. Keep native/portable lifecycle tests at the embedding boundary and use public callers for public promises. Attach each acceptance case to its contract row and owner. The concat trace and engine rollback fakes provide working patterns. [Testing policy](testing.md) · [Harness][s2]

**Initial property catalog.** For PRs, replay a finite reviewed seed set with at least one success and one discriminating boundary per applicable class. Reuse current cases first. The scheduled starting allowance per property below is **one target, two workers, 30 seconds of fuzzing** (`-parallel=2 -fuzztime=30s`) with an outer package timeout and runtime calibration as described in section 8. This is a proposed pilot allocation. Only the existing target has measured throughput. Preserve the seed/input, exact options and failing relation. Retain the smallest input that still falsifies the same oracle. Each entry belongs to [property/fuzz verification][s3], with minimized failures promoted under [the corpus issue][s5].

| Property and owning layer | Domain and generator constraints | Independent oracle, plausible failure and minimization |
| --- | --- | --- |
| Mixed numeric order, equality and compatible hashes, runtime | Generate signed 64-bit integers and finite binary64 neighbors, including ±0 and values near 2⁵³ and int64 endpoints. Keep NaN/infinities as explicit reviewed table cases. | Compare finite pairs as exact rationals in the test using Go `math/big`. Assert comparison sign in both directions and equal hashes **only for pairs the reference says are equal**. A float cast can erase a unit of difference. Shrink the pair toward the nearest representability boundary while preserving disagreement. [Existing cases](../../../pkg/runtime/numeric_compare_test.go) |
| Membership under collisions and collection state, runtime/VM data | Generate short insert/lookup traces of distinct fixture labels with a fixed hash, repeated labels and empty collections. Use the supported collector operation and side-effect-free fixture equality. | Maintain an ordinary Go map keyed by label with expected payloads. Compare lookups and size, plus order only for ordered APIs. Hash-only grouping loses a label. Drop operations then simplify labels while retaining the collision. Reuse the fixed-seed object trace for set/remove coverage. [Collision fixture](../../../pkg/vm/internal/data/collector_hash_collision_test.go) · [Object trace](../../../pkg/runtime/object_backing_test.go) |
| Lossless artifact constants, bytecode codecs | Generate small valid load/return programs over supported integer, Boolean, string and duration constants, including distinct typed values with similar encodings. Exercise JSON and MessagePack program formats. | Author a typed descriptor before building the program. Compare the decoded tag/payload and executed value to that descriptor. A serializer that erases Duration would fail even if both executions encode to the same JSON. Shrink to one constant and one load/return pair. [JSON cases](../../../pkg/bytecode/format/json/format_test.go) · [MessagePack cases](../../../pkg/bytecode/format/msgpack/format_test.go) |
| Formatting idempotence and preservation, formatter/integration | Generate bounded pure expressions from reviewed templates with literals, parentheses, constant bindings and optional whitespace. Exclude host effects and cover precedence-sensitive examples separately. | Require identical bytes on the second format. Run both forms against the template's independently supplied typed result. An idempotent precedence change must fail. Remove bindings and redundant operands while preserving the original expected meaning. [Coalesce cases](../../../test/integration/formatter/formatter_coalesce_test.go) |
| Recovery under bounded edits, lexer/compiler | Reuse existing named repairs, UTF-8 compiler input up to 1,024 bytes and the existing per-target lexical domain. Generate malformed edits separately from programs required to be valid. | For named repairs specify kind, byte span, owner and repaired neighbor. For arbitrary edits check range against input bytes, UTF-8 boundaries, absence of internal errors and the documented admission limit where applicable. Compile/Analyze consistency is additional evidence. Minimize using Go fuzzing, preserving the failing edit and source bytes. [Edit checks and seeds](../../../test/integration/compiler/compiler_diagnostic_classification_test.go) |

**Differential and metamorphic cases.** Stage 4 starts with literals around 2⁵³, one capture/shadowing example, one conditional or short-circuit with a recorded host call, a protected/unprotected failure pair and a grouped result with explicit ordering where needed. For each FQL source, construct a compiler, parameters, host recorders and owned values afresh for each of None, Basic and Full. Require a named result for each requested mode. Check the observations promised for each case against its approved typed value or failure, stable source span, ordered calls/arguments and final cleanup count. Then compare the three observations to localize divergence. Allow stack formatting differences documented for tail calls. Exclude unordered object iteration, real clocks/I/O, uncontrolled random sources and host-dependent error prose from exact comparisons. Record each exclusion and its contract. The `COLLECT` probe shows the value of independent expectations even when the modes agree. [Existing mode-specific stack expectations](../../../test/integration/vm/vm_runtime_regressions_integration_test.go) · [Differential work][s4]

Use template generation with a seeded choice of literals and syntax, a lexical symbol table, fresh identifiers and bounded operations. Start with small integers, booleans, `RETURN`, `LET`, one nonrecursive pure UDF and fixed literal-array loops. For the first seeds, choose a single binding, function or loop template and supply its expected result before rendering the source. Cap generated programs at depth 3, 32 nodes and four loop elements in the first calibration. Reject generation outside that domain before compilation. These are input limits, not coverage goals. Each template carries a literal or simple mathematical expectation, for example `LET x = n RETURN x` paired with `RETURN n`. Rename a local only to a fresh name, rewriting exactly its bound uses. Inline a literal only for a pure immutable binding, with no capture, shadowing or evaluation-count change. Do not equate errors across rewritten source offsets without an explicit span mapping. Record source, transformation, seed, bound and environment. Minimize the source pair together and retain validity. Wider grammar, recursion, effectful rewrites and arbitrary host values can wait. [Generator scope][s4]

**Historical regressions.** Add a pointer to the owning fixture, its defect reference, minimal triggering input, bad/fixed revision where known, mode, independent expectation and exact replay selector. A committed native fuzz seed runs in ordinary Go tests. Record a previous failing revision only when reproduced or supported by historical evidence. Preserve a larger input beside a minimized case only when it exercises a different budget or recovery condition. [Regression work][s5]

| Historical example | Permanent evidence to reuse | What it establishes |
| --- | --- | --- |
| Parser recovery panic, [#1071](https://github.com/MontFerret/ferret/pull/1071) | [Minimized native fuzz input](../../../test/integration/compiler/testdata/fuzz/FuzzParserDiagnosticEdits/bb0fcda12680978f), replay `go test ./test/integration/compiler -v -run '^FuzzParserDiagnosticEdits$/^bb0fcda12680978f$' -count=1` | Historical qualification documents the nil token-history access. The seed exercises nonpanic, bounded spans and frontend consistency. |
| WAITFOR operand ownership, [#1114](https://github.com/MontFerret/ferret/pull/1114) | [`TestSyntaxErrorsWaitforOperandOwnership`](../../../test/integration/compiler/compiler_errors_syntax_waitfor_test.go), [qualification](../architecture/parser-diagnostics-review.md) | Concrete missing operand, repaired neighbor and exact source location. The separate incomplete-LET limitation remains open. |
| Repeated failed execution and modulo error classification, [#890](https://github.com/MontFerret/ferret/pull/890) | [`TestResetDrainsLeakedFramesBetweenFailedRuns` and `TestModuloTypeErrorNotMisclassifiedAsModuloByZero`](../../../test/integration/vm/vm_runtime_regressions_integration_test.go) | Repeated VM observations and positive/negative cause text. The introducing test commit is identifiable. This audit did not replay the pre-fix VM. |
| Group binding after `COLLECT`, [language decision][language] | Reuse `TestForCollect` at its current location, with the section 4 source pair | Open discrepancy. Promote the owner's disposition to a named case before counting it as qualified. |

**Mutation pilot.** Run three isolated behavioral edits one at a time. Conflate two labels in one hash bucket, omit or duplicate one effect in the concat lowering path, and omit one owned-value close. Select the corresponding collision lookup, concat trace and cell cleanup tests from section 3. Run each exact selector on the unmodified SHA first, then on a disposable checkout with a minimal patch, finally on the restored baseline. Prefer documented small patches for these three controls. Consider a pinned mutation tool only if it can make the same edits and preserve provenance more cheaply. Keep generated code out of the pilot. Use no repository credentials in a mutant job. Stop after the three mutants or the pilot limits in section 8. [Mutation pilot][s6]

A **kill** requires the intended behavioral assertion to fail and the baseline to pass. A **survivor** ran the intended test and passed despite a demonstrably observable change. **Equivalent** needs a reviewed equivalence argument over the selected domain. **Invalid/noncompiling**, **timeout**, **infrastructure failure**, **empty/skipped**, and **undetermined equivalence** are distinct outcomes. Save the patch, owning contract, selector, expected signal, observed assertion and restoration check. Review survivors for missing assertions or a faulty mutation, then retest any added check under its owning issue. Never treat a failed build or a watchdog firing as a kill.

## 6. Specification framework design

The current architecture can support the pilot with small, test-only extensions. `Spec` separates input, compile and execution outcomes. Builders select a result or error at each phase, `Compose` combines expectations, and custom assertions already accept callbacks. `Runner` builds or accepts a program, fails an unexpected compile/run outcome, and reports panics with debug information. `SequenceRunner` holds one VM across ordered steps with a new environment or an explicit environment factory per step. The formatter runner has its own output/error contract. Reuse the current entry points. [Spec model](../../../test/spec/spec.go) · [Builders](../../../test/spec/expectation_builder.go) · [Composition](../../../test/spec/composer.go) · [Formatter tests](../../../test/spec/format/runner_test.go)

| Diagnosis | Smallest change to specify and qualify under [Stage 2][s2] |
| --- | --- |
| Framework deficiency | Add an opt-in execution assertion that sees the value while `vm.Result` is open. Use the existing `Root` or ownership-aware `Materialize` path. For paired runs, capture detached test-owned scalars or bounded native structure with explicit type tags. Avoid calling host hooks or taking ownership merely to compare. Exercise nested owned values, partial failures, result close and VM close with exact cleanup counts. Existing JSON/text expectations continue to serve encoded-output contracts. [Result lifetime](../../../pkg/vm/result.go) |
| Framework deficiency | Make message/identity expectations enforce the supplied value. Provide distinct checks for `errors.Is` targets, `errors.As` types, stable diagnostic fields and exact ordered diagnostic lists. Keep prefix or presence checks explicit. Record VM/environment setup, execution, observation, result close and VM close at their call boundaries. Only execution can satisfy an FQL fault expectation. Preserve concurrent or subsequent cleanup failures and still check the recorded effects. |
| Usage deficiency | Use the existing factory pattern to allocate fixtures, parameters, host state and trace per mode and original/decoded program. On sequences, preserve VM identity deliberately and reset only the state named by the case. Share immutable case inputs. Replace the unbounded context-keyed helper for any pilot needing parallel or repeated execution with fixture-owned state. A fresh `vm.Environment` around the same pointer is insufficient. |
| Missing behavioral specification | Use the concat trace, strong native cleanup tests and typed comparisons as patterns for selected cross-mode cases. Report case ID, source, requested/effective mode, failing phase, expected/observed typed data or error, trace and closure state. Validate selectors against package, mode and step, including `prebuilt` and intentionally compile-only cases. Reuse `verify-fast` evidence where one exact selection is sufficient. |
| Missing or contested language/runtime contract | Route scope, error precedence, unspecified ordering and host lifetime questions to the relevant owner. Attach a minimized observation and contrasting interpretations. Require a maintainer decision before assigning an expected result or marking the row covered. |

**Tests of the evaluator.** Existing self-tests cover VM option propagation, panic rejection, distinct step environments, exact formatter whitespace and applying round-trip options to both executions. Expand them with paired correct/wrong values, nested type or order mismatches, wrong error identity/count/span, an invalid environment for `RETURN 1`, a close error alongside an expected VM fault, an unexpected second call, missing and double cleanup, a reused mutable fixture, omitted Basic, a fixed prebuilt input, and empty or skipped required children. Observe the actual test-process result and named events using the existing subprocess approach or an external recording assertion. An expectation under test must never be its own oracle. Migrate only cases for which these controls demonstrate added evidence. [Runner self-test](../../../test/spec/runner_test.go) · [Sequence controls](../../../test/spec/sequence_runner_test.go) · [Focused runner controls](../../../scripts/verify-test/main_test.go)

## 7. Independent verification workflow

For a material language, runtime, lifecycle or harness change, use the existing risk-based [agent guidance](../../../AGENTS.md) and [review policy](../../../REVIEW.md). The maintainer owns the intended outcome. Human and AI-assisted implementations follow the same evidence path.

1. The maintainer approves the contract, applicable modes, observable effects and any exclusions. Record unresolved semantics with the owning issue.
2. An author derives acceptance cases from that contract, preferably before seeing the implementation. Record the expected value, error, trace or cleanup sequence and why it follows. A literal, a reviewed table, a small independent reference such as a Go map, or a previous fixed regression with documented provenance can serve as an oracle.
3. The implementer works within that scope. Keep changes to behavior, expected answers and the evaluator individually visible in the diff. Where an existing answer must change, retain the previous example and explain the approved new observation.
4. Execute the finite deterministic cases on the candidate. Confirm all required named cases and configurations actually ran. Preserve failures, blocked prerequisites and replay evidence.
5. A fresh reviewer starts from the complete candidate, contract and evidence, using the base revision's review policy. For a changed golden or expected value, require a contract citation and an independently derived explanation. For a deletion, skip, weakened assertion or new exclusion, identify exactly which violation would now pass and where coverage remains. For runner or policy changes, verify good and wrong controls under the former and candidate evaluator where practicable. Contract changes need explicit owner approval.
6. Fix material findings, repeat affected checks, and have the reviewer account for each finding on the revised candidate. Ordinary low-risk edits use the existing proportional review process. Keep the candidate SHA (or base plus exact uncommitted diff) and base-policy SHA together. A future push needs its own evidence. Candidate code runs without privileged secrets. Published artifacts carry observations, while trusted review and approval remain with the base policy and maintainer. [Trusted verification][trusted]

## 8. Execution and CI strategy

| Tier | Present route and measured basis | Proposed work, budget and failure evidence |
| --- | --- | --- |
| Focused local | `make verify-fast VERIFY_PACKAGE=./pkg/runtime VERIFY_TEST=TestMixedNumericComparisonIsExact` selects fresh named cases. Default focused baseline 14.35 s including startup. | Reuse the selector for one changed contract or control. For mode-specific evidence, require each exact named case, or validate the complete list from one Go JSON run. A partially skipped parent can still pass the fast tier. |
| Standard local | `make verify`, root non-race. Fresh instrumented baseline 68.52 s. | Run deterministic seed, regression and three-mode pilot cases through their owning packages. Start with one seed per listed class/boundary and one pair per transformation. Measure added package and wall time on the same host/cache. Keep extra sampling opt-in until those measurements are reviewed. |
| Full local | `make verify-full` adds race, nested modules, harness self-tests, lint and build. See both local outcomes in section 2. | Use full on cross-layer or evaluator changes. Run failing stages in a clean checkout before attributing failures to Core. Use the existing conditional 386 commands on a compatible Linux runner. |
| Pull request | Existing build jobs, including 386, race and security. Hosted longest job 4m25s on the audited push. | Put finite cases in suites already selected. Make the evaluator's outcomes visible in existing test output. PRs replay saved seeds. Compare pilot-on and pilot-off elapsed time on the same revision, runner and cache policy, and obtain maintainer approval before adding routine cost. |
| Scheduled/manual | Performance monitoring has its own jobs. Sustained semantic fuzzing, generated FQL and mutation have no dedicated workflow in the inspected tree. | Independently select one Go fuzz target at a time. Start at 30s exploration and two workers, plus compilation and minimization. Give each generated-FQL batch the same 30s exploration allowance and an explicit per-case deadline and retain the exact generated source. Run mutation separately weekly/manual, with three mutants, one fresh relevant selector per phase. |
| Release qualification | Reuse the named local/hosted routes against the release candidate. Environment-specific tests include executing Linux/386. | Assemble reviewed contract rows, all applicable mode/seed results, new/open defects, exclusions, mutation dispositions and time/flake observations. Require maintainer disposition for unresolved high-risk gaps. Link external qualification for shared contracts to [Lab][lab] and [Editorium][editorium]. [Continuous verification][s7] |

**Budget calibration.** In the standard run, Go reported 0.00 s at test-event precision for mixed numeric comparison and the direct collision and cell cleanup examples, 0.01 s for the object-model test, 0.03 s for formatter coalesce round trip, 0.06 s for the concat trace and 0.09 s for parser edit fuzz seeds. Compiling packages and starting processes can dominate these bodies.

In the clean checkout on Go 1.27.4, `/usr/bin/time -p go test ./pkg/parser -run '^$' -fuzz '^FuzzLexerRecognitionBoundary$' -parallel=2 -fuzztime=30s` exited 0 in **39.44 s** wall time (32.218 s for the package). Go completed 91 cached/seed baseline inputs, recorded 20,748 executions and found seven additional inputs of interest. None produced a failing assertion.

The proposed generator and mutation driver have no measured runtime. Initially cap each extended fuzz/generated job after building at one standard-tier wall time rounded to 70 s, allowing 30 s for exploration and the remainder for setup, replay or shrink. Run generated programs with a cancellable context and an outer process watchdog. Save the original on timeout and minimize separately. For mutations, allow one 70 s wall-clock slot per baseline, changed and restored selector including a warm build, at most nine slots for the pilot. Record actual times and timeouts before adjusting these opt-in budgets.

**Reproduction and triage.** From the root, run an existing target with `go test ./pkg/parser -run '^$' -fuzz '^FuzzLexerRecognitionBoundary$' -parallel=2 -fuzztime=30s`. Replay a saved native failure with `go test ./test/integration/compiler -v -run '^FuzzParserDiagnosticEdits$/^bb0fcda12680978f$' -count=1`. Require both the named run and pass for `FuzzParserDiagnosticEdits/bb0fcda12680978f` in the output. A missing child can produce exit 0 with only its parent, and `verify-fast` accepts selectors starting with `Test`. For future generated cases retain the exact original and reduced FQL, seed/PRNG version, bounds, transform, environment factory/fixture version, named level and arguments. Export a replayable ordinary case with its independent expectation even if the generator changes. For a mutation include the patch and selector. Keep the first failure and classify it as semantic mismatch, mode divergence, expected exclusion, timeout, empty, skipped, infrastructure failure or not run. Record baseline and candidate SHA, policy SHA, dirty diff if any, tool versions, OS/arch, command, status/exit, elapsed time and expected/actual observation in the artifact. Compile-only results have their own status. A reconfirmation on the same SHA annotates the first outcome. Store reports on existing run artifacts. Manual triage is enough for the pilot. [Local evidence conventions](verification.md) · [Continuous verification][s7]

## 9. Metrics and conformance reporting

Generate one concise report per qualified revision from the accepted contract catalog and observed test events. Give the denominator, exclusions and candidate for each measure. Until pilots exist, report “unmeasured” for their effectiveness. Source counts and line coverage describe suite size and execution reach. They do not measure whether the right result was asserted. [Reporting owner][s7]

| Measure | Numerator and denominator, or unit | Maintainer use |
| --- | --- | --- |
| Behavioral contract coverage | Rows with sufficient independent evidence / approved applicable rows in this report's reviewed scope. Show partial, missing, ambiguous and N/A separately. | Prioritize high-risk public outcomes. A passing package does not promote the entire subsystem. |
| Invariant coverage | Reviewed applicable properties with a passing baseline and a discriminating wrong control / reviewed applicable properties. | Distinguish testing a relationship from proving the correct expected result for selected examples. |
| Historical regressions | Selected fixed defects with a named passing permanent case / selected fixed defects. Separately count unresolved defects, and mark availability of original failure evidence. | Find lost regressions and keep new open defects out of the pass count. |
| Optimization equivalence | Verified case–mode executions with independent outcomes / required case–mode pairs. Also count complete case matrices and divergences. | Expose missing Basic runs, fixed artifacts and identical wrong answers. |
| Mutation effectiveness | Killed / (killed + verified non-equivalent survivors), per contract. Show all other classifications and raw counts. Empty denominator is unmeasured. | Assign survived changes to the owning test or oracle. No global pass threshold. |
| Cost and reliability | Wall time per tier and target, cache policy, workers, toolchain. Count inconsistent outcomes on equivalent repeat attempts / comparable attempts. Preserve first failures and infrastructure incidents separately. | Distinguish jitter, suspected flakes and reproducible defects. One run cannot establish a flake rate. |
| Unresolved risks | Open correctness gaps by contract, severity, owner, issue, first-seen revision and next decision. | Acknowledge deferrals and highlight release decisions awaiting maintainers. |

## 10. Incremental implementation plan

The scoped foundation below is the proposed minimum before 2.0 Beta under [#1115][parent]. Approve the Stage 1 decisions before implementing subsequent stages. Stages 3 and 4 can share generator conventions once their harness dependency is qualified. Existing regressions can be indexed after the audit.

| Stage and owner | Evidence motivating the minimum work | Acceptance before Beta | Defer |
| --- | --- | --- | --- |
| 1 · [Audit][s1], Core maintainers | False passes for value, error and setup expectations and the grouped-binding discrepancy occur on a green baseline. | Review this map, measurements, oracle decisions and dispositions. | Exhaustive audit of every test. |
| 2 · [Harness][s2], `test/spec` | JSON projection, unary error checks, cross-mode fixtures and partial matches hide differences. | Paired controls prove typed result, error, effect, cleanup, fixture isolation, selected modes and empty/skip reporting. Convert the few affected pilot cases. | Whole-suite migration or a second framework. |
| 3 · [Properties/fuzzing][s3], owning packages | Numeric boundary and collision examples, model-based object writes, formatter cases and parser seeds supply starting oracles. | A reviewed finite seed set for the catalog in section 5, plus one independently runnable, bounded extension per property. Preserve minimized failures. | Arbitrary host values and broad codec/grammar combinations. |
| 4 · [Differential/generative][s4], compiler and integration | Mode defaults differ, some traces span runs, and all modes reproduce the same `COLLECT` mismatch. | Qualify the five representative families and bounded templates in section 5 with independent values/effects and a wrong-behavior control. | Large grammar generation, a second interpreter and speculative transformations. |
| 5 · [Historical corpus][s5], relevant subsystem owners | Existing parser seeds, WAITFOR and VM tests already contain reproducible defects. | Index those cases in place and resolve or explicitly track the scope discrepancy. Each new failure has one owning executable reproduction. | Bulk copying issues, corpora or cross-editor cases. |
| 6 · [Mutation pilot][s6], runtime/compiler/VM owners | Colliding labels, host-call order and cell cleanup have specific wrong observations. | Run and classify the three selected mutations independently, preserve logs/patches and triage survivors. | Repository-wide mutation tooling or PR score gates. |
| 7 · [Continuous verification][s7], maintainers/CI | Existing tiers provide timing and selection evidence. They lack a shared revision-bound semantic report. | Demonstrate finite PR evidence, independent manual/scheduled deep checks, failure replay, stale-candidate rejection, a reviewed scoped report and a maintainer release decision. Coordinate policy with [#1100][trusted]. | Broader automation, new repository settings and cross-ecosystem gates. |

## 11. Risks, limitations and open decisions

| Decision or limitation | Proposed disposition and owner |
| --- | --- |
| Published post-`COLLECT` scope conflicts with execution in all modes. | **High, open.** The language/compiler owner should decide whether to correct execution or revise the published contract with compatibility review. Specify the treatment of loop locals and destructured leaves separately. Keep the discrepancy visible through [#1078][language] and [#1118][s5]. |
| Some diagnostics carry stable categories/spans, others carry mode-specific stack details or prose. | The language and VM owners should approve the fields that must match for each error family and decide the recovery promise for the WAITFOR/LET pair. Where a span changes under a transformation, record the source mapping. [#1078][language] · [#1117][s2] |
| A type-faithful assertion could retain a live resource, traverse an arbitrary host collection or change cleanup. | Approve detached observations for supported native types and explicit recorder-based observations for opaque hosts. Keep ownership and cancellation tests with their existing owners. Qualify observation errors and exactly-once close before enabling broader use. [Embedding][embedding] · [Runtime resources][resources] |
| Some checks depend on elapsed time, platform width, real sockets or tools. | Record skips, tool/fixture failures and environment separately. `GOOS=linux GOARCH=386` compile-only cannot substitute for execution. The measured hosted run supplies both jobs. Retain the existing published boundaries for cooperative cancellation and allowed host behavior. [Verification tiers](verification.md) · [Runtime resources][resources] |
| The audit samples important contracts and one hosted run. | Counts describe this revision, and mutation/generator effectiveness and flake rates await measurement. Release-level acceptance of the proposed exclusions, caps and deferred domains remains a maintainer decision. No benchmark delta is applicable to the documentation change. [Initiative][parent] |

**Independent review.** A reviewer with fresh context used the working-tree specification and index entry against base policy and sources at `49c1ad8cd9e5016d6e353d752283054ede2d4196`. The review corrected the fuzz command and timing, required named evidence for saved seeds, strengthened the scope replay's success and rejection checks, and identified setup errors satisfying an FQL fault expectation. An independent verbose seed replay passed the exact saved child. An absent-child control also exited 0, with only the parent. Rerunning the documented scope example confirmed the correct keys and the unknown-name category, message and primary span at every level. The original loop name still compiled at all three. The setup control passed twice before VM execution.

Review replay used Go 1.27.4 and test-only overlays in the clean clone. With the embedded Go example overlaid at `test/spec/exec/audit_test.go`, `/usr/bin/time -p go test -overlay="$audit_dir/replay-overlay.json" -count=1 -v -run '^TestAudit(Controls|Collect)$' ./test/spec/exec` exited 1 in 2.49 s with the intended mismatches. With the one-line `RunSpecs` setup control in `TestAuditPhase`, `/usr/bin/time -p go test -overlay="$audit_dir/phase-overlay.json" -count=1 -v -run '^TestAuditPhase$' ./test/spec/exec` exited 0 in 1.64 s. The overlays only supplied temporary test files. The archive replay in section 4 gives the same inputs without an overlay.

## 12. Task 2.1 harness qualification

This follow-up covers the three false positives reproduced in section 4. The original audit and replay above describe `49c1ad8c`. The implementation and control baseline was `8248f70a2ffa3fcc0140e8ccec55863f74ea4cba`. [Assertion contracts](testing.md#fql-specification-assertions) · [Harness work][s2]

### Paired controls

The first change added `TestExecutionAssertionControls` without modifying the runner. Its parent starts an isolated test binary and checks the exit status, named None and Full results, failure text and host call count. On the baseline the four valid controls passed. Five broken specifications also passed at both levels, so the outer regression test correctly exited 1.

| Control | Original observation | Corrected observation at None and Full |
| --- | --- | --- |
| Expect 9007199254740993 | Both this value and 9007199254740992 passed. The wrong integer also passed nested under an object key and array. | Equal integer passes. Both adjacent-integer substitutions fail with the expected digits. |
| Expect division by zero | Both division by zero and modulo by zero passed. | Division passes. Modulo fails with its actual message. |
| Expect a wrapped host error | A distinct error allocated with the same message passed. | Only the supplied identity passes. Each program enters the host function. |
| Expect an FQL execution error | Invalid parameter registration passed with zero host entries. A genuine host fault also passed. | Invalid registration fails before host entry. The valid fault runs once per mode. |

To replay just the original nine cases from the repository root, copy the permanent control file into an archive of the baseline. The command exits 1 on that revision.

```sh
base_dir=$(mktemp -d)
git archive 8248f70a | tar -xf - -C "$base_dir"
cp test/spec/exec/controls_test.go "$base_dir/test/spec/exec/"
original='^(equal_integer|adjacent_integer|wrong_nested_integer|exact_message|wrong_message|wrapped_identity|unrelated_identity|execution_error|invalid_environment)$'
(cd "$base_dir" && go test -count=1 -v -run "^TestExecutionAssertionControls$/$original" ./test/spec/exec)
```

The additional controls exercise source and VM construction, result encoding/decoding and close. The numeric tables cover signed and unsigned bounds, negative neighbors, exact and inexact mixed values, nested values, numeric strings and decimal exponents. Native type evidence reads the open VM result directly. Independent close checks pair a real division fault with success or an injected error at the runner-owned VM close. A real host value also returns an error from result cleanup. [Runner controls](../../../test/spec/exec/controls_test.go) · [Numeric boundaries](../../../test/spec/assert/numbers_test.go) · [VM close control](../../../test/spec/exec_assertion_test.go)

### Downstream impact

The first fresh integration run exposed ten failing leaves. The compiler and formatter packages passed. Each failure below is counted once per affected mode.

| Cases | Classification and disposition |
| --- | --- |
| `TestConstantPropagationFull`, integer division by zero (1) | Incorrect expected identity. The VM publishes the division-specific sentinel. The case now requires that identity and still requires the division instruction. The neighboring string-divisor case retains invalid-operation identity. The [VM arithmetic contract](../../../test/integration/vm/vm_runtime_error_format_test.go) supplies the independent expectation. |
| `TestRejectsUnsupportedBytecodeVersion` (1) | Incorrect fixture construction. Assert the constructor's nil instance, invalid-operation identity and full version message directly. Unknown-opcode execution retains its existing VM diagnostic check. |
| `TestReturnDistinct`, scalar parameter (2) | Incorrect expectation for the diagnostic field. Require the exact message `invalid type` and the exact note `expected List, but got Int`. |
| `TestWaitforEvent`, first match, second match and chained filters (6) | Harness compatibility regression. The mock helper enumerated Go number types. It now checks the exact result and retains the original expected read counts of one, two and two. |
| Dictionary-read benchmark precheck | Harness compatibility regression found by inspection and replay. With the original benchmark file overlaid, the hit branch failed at read zero comparing a JSON number to a Go float. The miss branch passed. The corrected fixture checks every hit against its expected integer token and every miss against nil. |

A raw VM drains resources internally on a failed run and can suppress a closer's error there. The harness reports failures returned by its own close calls. The [VM owner test](../../../pkg/vm/tail_call_test.go) specifies the internal teardown behavior. Changes to that contract belong with the [resource lifecycle owner][resources]. The `COLLECT` scope discrepancy remains with the language owner under [language semantics][language]. This qualification changes no FQL behavior.

### Candidate verification and review

The reviewed code was captured in clean local Git snapshot `c7a214de4048e307bc55d8ab7d106c00ef48fc1f` with `test/` tree `9f9246443efca5bf225f4c68bd9cda93fb971c82`. The base for the implementation and review policy is `8248f70a`. Verification ran on Darwin 25.6.0 arm64 with Go 1.27.4, no active Go workspace, and warm module/build caches. Full verification used Go 1.26.9 and the Makefile-pinned tools, including staticcheck 0.7.0 and revive 1.15.0. The timings below are wall times with some independent commands running concurrently.

The focused and repeated runs used these selectors.

```sh
focused='^(TestNumericComparison|TestJSONNumberComparison|TestEqualHandlesRecursiveGoCollections|TestErrorMatchers|TestNativeNumericResultTypes|TestExpectedExecutionErrorAndVMClose|TestExecutionAssertionControls)$'
repeated='^(TestExpectedExecutionErrorAndVMClose|TestEqualHandlesRecursiveGoCollections|TestExecutionAssertionControls)$'
```

| Command | Outcome |
| --- | --- |
| `go test -count=1 -v -run '^TestExecutionAssertionControls$' ./test/spec/exec` on the baseline with the original nine controls | Exit 1 as intended. Five invalid cases passed inside their child processes at both levels. Four valid cases passed. |
| `go test -count=1 -json -run "$focused" ./test/spec ./test/spec/assert ./test/spec/exec` | Exit 0, 2.13 s. Seven parent tests, including 29 named execution controls. There were 66 named pass events counting parents. Zero skips. |
| `go test -count=1 -json ./test/spec/...` | Exit 0, 2.47 s. Four packages passed and five have no test files. Zero skipped tests. The three failure events inside the existing unexpected-sequence-panic control are intentional. |
| `go test -count=1 -json ./test/integration/...` | First unrestricted run exited 1 with the ten failures above. The reviewed run exited 0 in 19.02 s. Compiler, formatter, optimization and VM passed, with 7,502 named pass events including parents and 30 existing skips. |
| `go test -count=2 -cpu=1,2 -run "$repeated" ./test/spec ./test/spec/assert ./test/spec/exec` | Exit 0, 5.74 s. Both CPU settings and both repetitions passed. |
| `go test -count=1 -run '^$' -bench '^BenchmarkObjectDictionaryReads_None$' -benchtime=1x ./test/benchmarks` | Exit 0, 2.13 s. Both hit and miss prechecks passed. One iteration qualifies the benchmark fixture. There is no throughput comparison. |
| `env PATH="$qual_tools:$PATH" GOTOOLCHAIN=go1.26.9 make fmt` | Exit 0. Used the pinned formatters in a disposable checkout and inspected their changes. |
| `env PATH="$qual_tools:$PATH" GOTOOLCHAIN=go1.26.9 make verify-full` | Exit 0, 137.18 s on the reviewed clean snapshot. Race-enabled unit and integration suites, nested modules, security, harness checks, staticcheck, revive and the CLI build all passed. Normal Go cache policy applied. |

`qual_tools` designates the directory with the tools pinned by the Makefile. The six compiler skips were five `TestLiteralsSyntaxErrors` cases and one `TestSyntaxErrors` case. The 24 VM skips were in `TestForCollect` (4), `TestForWhileCollect` (4), `TestForWhileDistinct` (8), `TestForWhileNested` (4) and `TestArrayComparisonOperator` (4). The initial sandboxed integration command stopped at a build-cache permission error before running cases. The recorded integration runs used normal cache access.

For the 32-bit numeric check, `GOOS=linux GOARCH=386 CGO_ENABLED=0 go test -c -o assert-386.test ./test/spec/assert` produced a static test binary. It executed under Linux container emulation with `-test.v -test.run '^Test(NumericComparison|JSONNumberComparison|EqualHandlesRecursiveGoCollections)$'`. All 17 numeric boundary rows, the JSON comparisons and the recursive Go collection control passed.

Independent review reproduced two harness regressions in the first candidate. Repeating the VM-close control reused a closed VM. Comparing recursive Go maps exhausted the stack. The revised code isolates each cleanup control in a child process and applies the numeric comparer inside go-cmp's cycle-aware traversal. The reviewer replayed both cases, checked 14,000 numeric comparisons against an independent reference, and checked the child exit status and named diagnostics directly. A fresh review of the complete revised code found no remaining material issues.

## 13. Task 2.2 grouping scope qualification

On base `01e18f735020b2776b267d226b2c705b632c3681` (Go 1.27.4,
darwin/arm64), the section 4 `TestAuditCollect` overlay reproduced all three
failures in 1.98 s. Each `RETURN i` compiled and returned `[[1],[2]]`. The
group-key and undefined-name controls passed at None, Basic and Full.
Enabling the four skipped acceptance sources with explicit undefined-name
expectations produced 12 failures on that base, each with successful
compilation. The new outer-shadowing case expected `42` and instead read
the old iterator register containing a group of values.

The [grouping scope contract](../architecture/overview.md#grouping-scope)
specifies the transition at clause end and the output-name restriction.
The [compiler diagnostics](../../../test/integration/compiler/compiler_collect_scope_test.go)
exercise Compile and Analyze, including folded expressions and unused functions.
For the audit source, both report one `NameError`, `Variable 'i' is not defined`,
at byte range `[45,46)`. The [FOR IN](../../../test/integration/vm/vm_for_in_collect_test.go)
and [FOR WHILE](../../../test/integration/vm/vm_for_while_collect_test.go)
suites now execute all four restored sources at None, Basic and Full.
[Additional execution cases](../../../test/integration/vm/vm_collect_scope_test.go)
cover enclosing values, mutable captures, repeated grouping, projection,
sort restoration and native resource identity through materialization.
They use explicit sorting when a comparison requires group order.

The published [FOR guide][for] already specifies loop-variable and destructured
binding expiry. A public clarification should cover row-local declarations,
the output-name restriction and subsequent name reuse. Queries that depended
on the expired row now need `INTO`, a projection, or an aggregate. Two
independent base defects were reproduced during qualification. In one case a
projection overwrites the input register holding the grouping key.
In the other, three owned resources in a discarded projection receive zero
close calls after returning only a scalar group key. Escaping projected
resources can be adopted and closed by the result consumer.
[Grouping key overwrite](https://github.com/MontFerret/ferret/issues/1123) ·
[Discarded projection ownership](https://github.com/MontFerret/ferret/issues/1124)

### Verification on the reviewed code

The code and permanent tests were qualified at
`fd699191b00626650c7c5ee90ffac3937ef22c17`. Base `01e18f73` supplied
the review policy. Runs used Darwin 25.6.0 arm64 on an Apple M2 Max with
warm caches, no active Go workspace and Go 1.27.4 unless specified.
Wall times include concurrent independent checks.

```sh
focused='^(TestCollectScope.*|TestFor(While)?Collect|TestCollectNameErrors|TestDebugCollectScope|TestAnalyzeVisibilityShadowingAndBindingKinds)$'
bench='^(BenchmarkCompilerCollectScope|BenchmarkCollectProjection_Keep_Full|BenchmarkGroupedCollectAggregateLarge_Full)$'
```

| Command | Observed outcome |
| --- | --- |
| `go test -overlay="$audit" -count=1 -v -run '^TestAuditCollect$' ./test/spec/exec` | Base failed the three expired-name cases. Candidate passed all nine controls in 3.30 s. |
| `go test -overlay="$baseTests" -count=1 -v -run "$focused" ./pkg/compiler ./test/integration/compiler ./test/integration/vm` | Base exited 1 in 6.69 s with 125 named failures counting parents. |
| `go test -count=1 -v -run "$focused" ./pkg/compiler ./test/integration/compiler ./test/integration/vm` | Candidate passed all 278 named tests counting parents in 5.85 s, with zero skips. |
| `go test -count=1 ./pkg/compiler/... ./pkg/vm/...` | All ten packages passed in 4.90 s. |
| `go test -count=1 -json ./test/integration/compiler ./test/integration/vm ./test/spec/...` | Passed in 21.66 s. The 22 existing named-test skips cover unrelated syntax, DISTINCT, nested WHILE and array comparisons. The three failure events inside the harness's unexpected-panic control are intentional. |
| `go test -overlay="$positive" -count=1 -v -run '^TestCollectScopeValidAnalysis$' ./test/integration/compiler` | All 22 positive VM sources also compiled and analyzed without diagnostics, twice in each of four configurations, in 1.84 s. |
| `env PATH="$qual_tools:$PATH" GOTOOLCHAIN=go1.26.9 make verify-full` | Clean candidate passed in 185.97 s, including race-enabled unit and integration tests, nested modules, security tests, the harness, staticcheck, revive and the CLI build. |

The audit overlay maps the section 4 Go fixture into `test/spec/exec` in
each checkout. The base test overlay maps the candidate's changed
`*_test.go` files onto their corresponding paths in the unchanged base.
The positive replay passes the source strings from `TestCollectScope`
through the existing `diagnosticsForEdit` helper with
`semanticCompilerConfigs()`.

Full verification used the Makefile-pinned staticcheck 0.7.0 and revive
1.15.0 in `qual_tools`. An earlier run with Go 1.27.4 stopped at an
unsupported staticcheck export format. Revive in the working checkout also
scanned an ignored website snapshot under `bin/`. The successful run used
a clean Git worktree of the reviewed revision and the complete Make target.

For Linux/386, the following commands built and executed both static test
binaries under Docker Desktop emulation. All 57 named compiler cases and 71
VM cases passed, including the native projected-resource assertions. The
compiler and VM test executions took 2.50 s and 3.79 s respectively.

```sh
for suite in compiler vm
do
  GOOS=linux GOARCH=386 CGO_ENABLED=0 go test -c -o "$D/$suite-386.test" "./test/integration/$suite"
  docker run --rm --network none --platform linux/amd64 \
    -v "$D/$suite-386.test:/scope.test:ro" --entrypoint /scope.test \
    forge-windows-reference:latest -test.v -test.run '^TestCollectScope'
done
```

### Benchmark comparison

The pre-implementation baseline was retained. To compare the final code on
the same machine, the base and final candidate were measured again in
consecutive runs using the same benchmark functions, a single Go CPU and six
250 ms samples per workload. The base used the candidate test overlay.
The base run took 11.29 s and the candidate run took 14.55 s including build time.
The table gives medians with bytes rounded to the nearest whole byte.

```sh
go test -overlay="$baseTests" ./test/benchmarks -run '^$' -bench "$bench" -benchmem -benchtime=250ms -count=6 -cpu=1
go test ./test/benchmarks -run '^$' -bench "$bench" -benchmem -benchtime=250ms -count=6 -cpu=1
benchstat final-base-bench.txt final-candidate-bench.txt
```

| Full optimization workload | Base time/op | Candidate time/op | B/op, base → candidate | Allocs/op, base → candidate |
| --- | ---: | ---: | ---: | ---: |
| Compile ordinary loop | 108.8 µs | 102.5 µs | 71,291 → 71,292 | 1,109 → 1,109 |
| Compile grouped aggregate | 3.460 ms | 3.400 ms | 3,089,261 → 3,090,804 | 41,234 → 41,244 |
| Compile nested grouping | 167.1 µs | 167.8 µs | 97,747 → 100,204 | 1,537 → 1,556 |
| Execute large grouped aggregate | 3.401 ms | 3.389 ms | 259,530 → 259,529 | 21,419 → 21,419 |
| Execute KEEP projection | 60.35 µs | 62.06 µs | 34,520 → 34,520 | 654 → 654 |

Benchstat found no significant timing differences across these five workloads.
Execution allocations were identical. Nested compilation used 2.51% more bytes
and 19 additional allocations per compile. A second comparison of 100 nested
compiles with `-memprofilerate=1` reproduced the allocation counts. The
differential allocation profiles identify optimizer live intervals, register
renumbering and grouped name-collision scopes among the increases. These
costs occur during compilation.

### Review and remaining scope

Independent review of the full change found four defects during implementation.

| Reproduction | Resolution |
| --- | --- |
| A grouped `SORT` snapshot rejected a later `LET` and included an enclosing variable in a second default `INTO`. | Keep the snapshot available by declaration ID and preserve the enclosing declaration's lexical scope. |
| Grouping over an enclosing array overwrote the iterable when the grouped iterator started. | Preserve the collector in its own source register before reinitializing the result destination. |
| A UDF whose only use of a re-exposed enclosing object was `DELETE i.a` reported an undefined name. | Capture the path root as a read, then visit any computed path expressions. |
| A nested `SORT` after a new `LET i` resolved an older mutable `i`. | Walk declarations from inner to outer, mark visible names even for immutable enclosing values and copy each required declaration ID once. |

The reviewer rechecked the complete code at `fd699191`. The rebuilt CLI passed
21 independently specified output oracles across None, Basic and Full (63/63).
The reviewer's focused compiler, analyzer, debug and VM checks and
`git diff --check 01e18f73 fd699191` passed. No material findings remained.
The two base issues above track the outstanding projection and ownership defects.

### Follow-up review of SORT and COLLECT

Review of PR head `5f5f6c62` reproduced two wrong results at None, Basic and
Full. Nested `SORT` dropped a shadowed mutable capture and returned `[[1,1]]`
instead of `[[1,2]]`. `COLLECT` after a sorted write returned `[[1,0]]`
instead of `[[1,5]]`. The focused replay on that head failed 24 of 30 new VM
cases and both new symbol-table cases. The corrected replay covers empty
sorted input, filtered rows, repeated clauses and closure identity. Compiler
tests check source visibility and the retained register in debugger metadata.

Independent review of the working diff against `5f5f6c62` used the policy from
`01e18f73`. It reproduced a cleanup regression when a newly retained hidden
resource passed through the ownership-transferring array append. Boxed values
in the sorter keep those resources owned by the VM frame. The reviewer ran
18 execution checks across the three optimization levels and reran both resource
probes at each level.
The resource probes passed, including the case where the input overwrites the
resource before sorting. A further review checked the VM frame change against
normal return, tail calls, unwind and capacity growth and found no material
issues. Permanent tests also assert exactly-once closure for register-backed
and cell-backed resources and for caller and callee cells during unwind.

| Verification command | Outcome |
| --- | --- |
| `make verify` | Passed with TCP and UDP loopback access. |
| `CGO_ENABLED=1 go test -race -count=1 ./pkg/vm ./test/integration/vm` | Both race-enabled suites passed. |
| `GOTOOLCHAIN=go1.26.9 make fmt` | Ran in a clean source copy with the candidate applied. A local test struct needed field ordering. The repeated run matched all changed Go files. |
| `git diff --check` | Passed. |

The same benchmark sources ran on `5f5f6c62` and the corrected working diff
with Go 1.27.4 on darwin/arm64 (Apple M2 Max). The new workload sorts a mutable
capture shadowed by an enclosing `LET` and reads it in the grouped phase.

```sh
CGO_ENABLED=0 go test ./test/benchmarks -run '^$' \
  -bench '^(BenchmarkForSort_Full|BenchmarkCompilerCollectScope|BenchmarkSortCollectMutableCapture_Full)$' \
  -benchmem -benchtime=250ms -count=6 -cpu=1
benchstat base.txt candidate.txt
```

| Workload | Median time/op, base → candidate | B/op, base → candidate | Allocs/op, base → candidate |
| --- | --- | --- | --- |
| Compile ordinary loop | 104.18 → 94.84 µs | 69.62 → 69.62 KiB | 1,109 → 1,109 |
| Compile grouped aggregate | 3.616 → 3.113 ms | 2.948 → 2.948 MiB | 41,244 → 41,244 |
| Compile nested grouping | 170.9 → 150.1 µs | 97.86 → 97.86 KiB | 1,556 → 1,556 |
| Execute ordinary sort | 2.414 → 2.260 µs | 1.086 → 1.086 KiB | 34 → 34 |
| Execute sort and grouping with a shadowed capture | 76.84 → 101.29 µs | 18.76 → 20.77 KiB | 607 → 607 |

The new workload costs 31.81% more time and 10.73% more bytes than the head
that skipped the hidden capture. An intermediate boxed implementation that
copied caller cell handles at each UDF call took 332.73 µs and used 659.40 KiB
per operation. The VM now gives the callee the unused capacity beyond the
caller's saved handles, so the fix retains resources without those copies.

## 14. Task 2.3 native observation qualification

Native specifications compare independently authored Go literals with detached,
typed data captured from the open result. The encoded path still materializes
JSON, closes the result and then applies the assertion. The explicit result
callback serves cases whose contract involves a host type or resource identity.
Both runners close each result on success, assertion failure and panic, and
report returned cleanup errors alongside the original outcome.
[Assertion usage](testing.md#fql-specification-assertions)

Capture admits concrete native scalars and collections. This includes the VM's
internal object and buffered List representations, identified by concrete Go
type and package before calling any traversal method. A host object with the
same name or collection interfaces stays opaque. Array and List have distinct
types and preserve item order. Object key presence is part of the observation.
Float bits, signed 64-bit integers,
binary bytes and DateTime zone metadata survive capture. DateTime omits Go's
monotonic clock and location transition tables. Observations retain detached
data only, with limits of 32 levels below the root, 4,096 value visits and
1 MiB of scalar and property bytes. The native object's backing must also
permit bounded traversal, including after deletions. Lazy ranges, regexps, host objects,
resources and cycles require an explicit specialized assertion if relevant.

### Pilots and controls

| Pilot | Additional evidence |
| --- | --- |
| Integer and mixed addition | Requires native Int and Float results. JSON number equality does not carry either kind. |
| Integer literals around native-width and precision boundaries | Reads the exact Int directly instead of inferring its value and kind through `TO_STRING`, `TYPENAME` or FQL comparison. Other conversion cases still exercise those operators. |
| Coalescing to None and assignments of nested, mixed collections | Requires the actual None sentinel and typed leaves at their nested positions. Encoded `null` or numeric tokens alone do not establish either contract. |
| Fractional Duration conversion and DateTime addition | Rejects strings with the same encoded text. Retained cases cover the encoded temporal output. |
| Escaping `COLLECT` projections, with and without a preceding sort | A sequence step adopts the fixture-owned resources and checks their identity and order while open. Each close count must be one when the step finishes and still one after the VM closes. |

The subprocess pairs verify actual pass or fail outcomes at the named leaves,
including same-JSON Int and Float, adjacent large Ints, wrong nested type,
array order, property presence and opaque host values. Lifecycle controls
check zero host observations on borrowed resources and exactly-once close on
success, unsupported values, mismatches and assertion panics. A second sequence
step observes that the first result closed before VM reuse. Independent Go
checks cover copied data, Float bits, cycles and each capture limit. Diagnostic
controls exercise stable runtime kind and message, source kind and primary
span, and the count and order of collected diagnostics. The existing identity
and entire-message controls remain in use.

Specialized callbacks can inspect resources while the result is open and
explicitly adopt fixture-owned values. Capture takes no ownership. The known
limitations for internally drained
closers and discarded `COLLECT` projections remain with
[#1081](https://github.com/MontFerret/ferret/issues/1081) and
[#1124](https://github.com/MontFerret/ferret/issues/1124).
Task 2.4 owns wider optimization-mode selection and fixture isolation.

### Verification and review

The original qualification used code revision `6fb6525d1e07b167a121c3bdf99a755bfe05ed0d`,
with `test/` tree `3fee797b7f4b201c467e375d7b23ddf59760ecfb`. The harness and
cross-compilation checks ran on `0ba61fa09866316e2db36f6544833df936013758`.
The change between those revisions routes an invalid resource fixture ID
through the VM error path. The implementation and review base is
`2c82223229468a867695bd84370334b20bac0eb4`. Host checks ran
on Darwin 25.6.0 arm64 with Go 1.27.4, no active Go workspace and the normal
warm Go caches. Formatting, full verification and the compile-only cross-check
used Go 1.26.9. The formatter and full tier used a clean clone and the tools
pinned by the Makefile, including staticcheck 0.7.0 and revive 1.15.0.
Wall times include concurrent checks. The initial sandboxed Go invocation hit a
build-cache permission error and ran no new harness controls. The subsequent
commands used normal cache access.

| Command | Outcome |
| --- | --- |
| `go test -count=1 -json ./test/spec/...` | Exit 0 in 9.93 s. Five packages passed and five contain no tests. All 77 named execution controls passed, including 42 native-related leaves. All seven diagnostic controls passed. Three internal failure events in the existing unexpected sequence panic control are intentional. |
| `go test -count=1 -json ./test/integration/...` | Exit 0 in 18.41 s at the final code revision. All four packages passed with 7,754 named pass events, including parents. All 48 selected pilot leaves passed, 16 per optimization level. |
| `env CGO_ENABLED=1 go test -race -count=1 -json ./test/spec/...` | Exit 0 in 57.43 s. All five harness packages with tests passed. |
| `env CGO_ENABLED=1 go test -race -count=1 -json -run '^TestCollectScope(Sorted)?ProjectedResources$' ./test/integration/vm` | Exit 0 in 5.27 s. All six final projected-resource leaves passed. |
| `go test -count=10 -cpu=1,2 -json -run "$lifecycle" ./test/spec/exec` | Exit 0 in 21.54 s. All 200 parent subtests passed. The child processes used their default CPU setting. |
| `env PATH="$qual_tools:$PATH" GOTOOLCHAIN=go1.26.9 make fmt` and `git diff --exit-code` | Exit 0. Formatting took 4.61 s at the final revision and the clean clone had no diff. |
| `env PATH="$qual_tools:$PATH" GOTOOLCHAIN=go1.26.9 make verify-full` | Exit 0. The first clean run took 210.94 s. The final revision passed in 84.79 s with warm caches, including the race-enabled integration suites, security tests, harness, static analysis and CLI build. |
| `env GOTOOLCHAIN=go1.26.9 make compile-32bit` | Exit 0 in 11.08 s. Repository-wide Linux/386 build and test compilation. |
| `git diff 2c822232 --check` | Exit 0. No whitespace errors in the complete change. |

The lifecycle selector was:

```sh
lifecycle='^TestExecutionAssertionControls$/^native_(open_result|success_cleanup|unsupported_cleanup|mismatch_cleanup|panic_cleanup|sequence_open_result|sequence_mismatch_cleanup|sequence_panic_cleanup|host_is_opaque|object_lookalike_is_opaque)$'
```

The integration pilots ran under `TestNormalizedNonTemporalArithmetic`,
`TestIntegerLiteralBoundaries`, `TestCoalesceOperator`, `TestVariables`,
`TestNativeDurationValues`, `TestDateTimeOperators`,
`TestCollectScopeProjectedResources`, `TestCollectScopeSortedProjectedResources`,
and `TestCollectScopeDiagnosticExpectation`. The 22 unchanged skips were in
`TestLiteralsSyntaxErrors` (5), `TestSyntaxErrors` (1), `TestForWhileDistinct` (8),
`TestForWhileNested` (4) and `TestArrayComparisonOperator` (4).

Linux/386 ran with Go 1.27.4 binaries in a network-disabled Alpine 3.22
container under Docker emulation. The container reported `i686`.
`TestNativeObservation`, `TestNativeObservationFloatBits`, all 12 bounds
cases, 42 native-related execution controls and 52 integer integration leaves
passed. The integer tests include all six native-boundary cases at each
optimization level. The three builds took 1.85 s, 3.52 s and 4.50 s, and
execution took 34.89 s. The replay used these commands.

```sh
GOOS=linux GOARCH=386 CGO_ENABLED=0 go test -c -o "$qual386/native.test" ./test/spec/native
GOOS=linux GOARCH=386 CGO_ENABLED=0 go test -c -o "$qual386/exec.test" ./test/spec/exec
GOOS=linux GOARCH=386 CGO_ENABLED=0 go test -c -o "$qual386/vm.test" ./test/integration/vm
docker run --rm --network none --platform linux/386 -v "$qual386:/checks:ro" \
  alpine@sha256:49340b346798875b5592e5d420241f2f9cfba5f47e62ebb1446a1b34734e898f sh -ec '
    uname -m
    /checks/native.test -test.v
    /checks/exec.test -test.v -test.run "^TestExecutionAssertionControls$/^(native_.*|encoded_builder_replaces_native)$"
    /checks/vm.test -test.v -test.run "^TestIntegerLiteralBoundaries$"
  '
```

After the fixture correction, recompiling `vm.test` took 2.86 s. The repeat
used the same container mount and image with
`/checks/vm.test -test.v -test.run '^(TestIntegerLiteralBoundaries|TestCollectScope(Sorted)?ProjectedResources)$'`.
All 52 integer leaves and the six projected-resource leaves passed in 3.45 s.

The initial candidate failed object controls because it omitted the VM's
built-in object representation. Its first composition and sequence retry
fixtures also misused input merging or injected a close error into the step that
was required to pass. The harness now admits both concrete object
representations, and the corrected fixtures exercise the intended behavior.
No new production defect or unresolved semantic contract surfaced in these
checks. This test-only change did not need a throughput benchmark.

Fresh independent review found two material harness defects. The native
assertion initially retained a captured expected value across a value-only
merge, so it now reads `Expectation.Value`. The traversal limit initially
counted only live keys, which hid unbounded work scanning a sparse backing.
Capture now checks the existing native backing bound before traversal. An
independent probe induced the intended mismatch at None and Full after a
value-only merge and confirmed rejection of a VM object with 4,097 removed
keys and one live property. The reviewer replayed the native and execution
controls and `TestDataSetBufferedLengthSkipsUnknownBacking` after the List
change.

### PR #1126 review fixes

The revised working tree is based on `b7b93453` and has Git `test/` tree
`fc23f6e085fc04373788734a33749424d08ed1c1`. Verification ran on Darwin
arm64 with Go 1.27.4. Formatting and full verification used Go 1.26.9 and the
Makefile's pinned tools.

| Review finding | Regression evidence |
| --- | --- |
| A value-only None override inherited the previous Int. | Before the fix, `RETURN 1` passed an explicit None expectation at None and Full. The new controls require the mismatch at both levels. They also check a matching None, an omitted override, and an explicit nil carried through a second merge. |
| Projected resource counts were checked only after VM cleanup. | Both original PR fixtures passed when a temporary Go overlay deferred result-owned closers until VM teardown. All six revised cases caught that delay at step cleanup. A second overlay closed the same resources again during VM teardown. All six caught the duplicate at the post-VM check. |
| The child processes used the host CPU setting. | Before forwarding `-test.cpu`, the child reported `GOMAXPROCS=12` for parent settings 1 and 2. Each child now reports its active setting before the fixture runs, and the parent checks it for passing and intentionally failing fixtures. |

Using the ten-case `lifecycle` selector above,
`go test -count=10 -cpu=1,2 -json -run "$lifecycle" ./test/spec/exec` passed
all 200 controls. Each case reported the requested child setting ten times at
1 and ten times at 2. The package elapsed time was 11.12 s.

`go test -count=1 -json ./test/spec/... ./test/integration/...` passed all
nine packages with tests, including 81 execution controls.
`go test -race -count=1 -json ./test/spec/...` passed, as did all six resource
leaves under `go test -race -count=1 -json -run '^TestCollectScope(Sorted)?ProjectedResources$' ./test/integration/vm`.

`make fmt` passed. The first `make verify-full` reached lint, where revive
reported 216 findings in an ignored website snapshot under `bin/`.
`make verify-full` passed in 215.91 s in a clean checkout with the same test
tree, including lint and the CLI build. `git diff 2c822232 --check` passed.

## 15. Task 2.4 execution isolation qualification

### Baseline and ownership

The baseline was `01b3ee1a3b745af09f8eed56cc022603acf23d15` on Darwin arm64.
The legacy execution, sequence and JSON round-trip wrappers selected None
and Full. The compile wrapper selected None by default and accepted a list.
Compiler instances were constructed by the wrappers or supplied by the caller.
The production compiler defaults to Full. Source debug compilation emits debug
points and selects effective None, regardless of compiler option order.

The runners built a new environment for each execution. Parameter tables
copied bindings and function registries copied registrations, leaving the
referenced objects and host closures shared. Both artifact paths passed the
same options to the original and decoded VMs. `ForWhileHelpers` retained an
entry for each run context in a process-global map. The sequence runner
already retained one VM, and its result path closed before the next step.
Native assertions could observe open results and detach supported values, but
had no independent fixture observation after teardown.

| Baseline control | Observed outcome |
| --- | --- |
| `go test -json -count=1 ./test/spec/exec -run '^TestRunRoundTrips(AppliesEnvironmentOptionsToBothExecutions\|SupportsProgramInput\|SupportsSourceInput)$'` | Source leaves passed at None and Full. The fixed program also passed under both labels. One counter observed four calls across both modes and variants. |
| `make verify-fast VERIFY_PACKAGE=./test/spec/exec 'VERIFY_TEST=TestRunRoundTripsSupportsSourceInput/VM/basic/RETURN_1_+_2'` | The parent passed, and the selector reported empty and exited 2 via Make. The equivalent `none` selector passed with one selected leaf. |
| `go test -count=1 -v ./test/spec -run '^TestSequenceRunnerRunsMultipleStepsWithDistinctEnvironments$/^Sequence$/^none$/^RETURN_F\(\)$/^second_env$'` | The second step passed without executing the first. |

The extension stays in `test/spec`. A selected level constructs one immutable
compiler and checks effective metadata on the program before execution or
program assertions. A compile error has no program metadata and is checked
only by the compile-only path, which receives an explicitly configured compiler.
Fixed inputs use `VM/Program` in the default execution helpers. The mixed
legacy runner prefixes compile-only leaves with `CompileOnly/`. Custom
builders retain the caller-configured path, and their errors belong to fixture
setup.
Fixture factories attach to the existing case and sequence types. The artifact
helper uses the same execution assertions for both codecs, and `verify-fast`
continues to interpret named Go test outcomes. See the
[runner contracts and example](testing.md#optimization-and-fixture-isolation).

### Pilots and controls

| Pilot | Additional evidence |
| --- | --- |
| Native integer and mixed addition | Effective None, Basic and Full for the same typed expectations. |
| Concat evaluation order | Exact typed arguments and left-to-right order with one recorder per execution. |
| Host fallback failure | The original `boom-2` diagnostic and exactly two host calls, observed after teardown despite the expected fault. |
| Warmup rebind and projected `COLLECT` resources | Shared trace across two environments in one VM. Both resource projections independently check three original, open resources and one close each after the result and again after VM closure. |
| FOR WHILE counters | Per-environment closures pass the original nested and termination cases, including Basic. The existing registrars for the other loop cases use the same fixture boundary. |
| Configured query with JSON and MessagePack | Each variant checks a native Array, the same query and options, one host entry and one query entry, and a newly allocated filter that changes from 1 to 2. Existing encoded, opcode and metadata cases keep their former source levels. |

The subprocess controls compare named outcomes against independently specified
leaves. A successful process with only None and Full leaves cannot supply the
required Basic result. A Full compiler presented as Basic and a debug compiler
presented as ordinary None fail before fixture construction. The integration
control pairs the metadata check with retained unused UDFs at None, elimination
at Basic and Full, and register coalescing at Full. Other controls exercise
explicit subsets, single levels, invalid selections, an intentional exclusion,
fixed inputs produced on either legacy factory invocation, and compile-only
input with a host that is absent at runtime. The debug probe requires an
explicit return to emit source points, and a comment-only debug case verifies
successful execution with zero points.

The isolation controls check case-local host entries and mutable array
parameters in reversed mode order. Deliberate sharing fails across levels and
between original and decoded programs. Constructor errors fail before effect
checks. A sequence exercises the reusable VM result, observes cleanup before
reuse, and detects incorrect effects alongside an expected VM fault. Separate
controls require a returned close error and reject a directly selected later
step with no predecessor execution.

The existing internally drained closer and discarded projection limitations
remain tracked in [#1081][resources] and
[#1124](https://github.com/MontFerret/ferret/issues/1124). Stage 7 owns broader
coverage reporting. The selected pilots use synchronous fixtures.

### Execution cost and verification

Candidate `5b73346292802f56ae95763eddfd134540c2d2a3` has `test/` tree
`5b1ce64928f268b51f384043f7f95ce86c6169cb`. Focused verification and timing used
Go 1.27.4 on Darwin 25.6.0 arm64 with Apple clang 21.0.0, warm Go build and
module caches, a writable `GOCACHE`, and `GOMAXPROCS=2`. Race checks used
`CGO_ENABLED=1` and `GORACE=atexit_sleep_ms=0`. Timing used `CGO_ENABLED=0`.

```sh
pilot='^Test(NormalizedNonTemporalArithmetic|ConcatChainPreservesLeftToRightEvaluationOrder|HostFunctionRecoveryFallbackFailurePropagates|WarmupRebindsWhenEnvironmentFunctionNamesMatch|CollectScope(Sorted)?ProjectedResources|Program(JSON|Artifact)RoundTrip|ForWhile)$'
controls='^Test(OptimizationMatrixControls|FixtureIsolationControls|MislabeledCompilerControls)$'
go test -c -o "$binary" ./test/integration/vm
cd test/integration/vm
GOMAXPROCS=2 /usr/bin/time -p "$binary" -test.cpu=2 -test.run "$pilot"
```

Build the binary from each revision. Warm it with the selector and collect
named outcomes using `-test.v`. Run the timing command five times per revision,
alternating baseline and candidate. The measurements exclude Go package build
time and exercise the same top-level test selection.

| Pilot workload | Wall samples (s) | Median (s) | Passing leaves | VM executions |
| --- | --- | --- | --- | --- |
| Baseline | 0.36, 0.36, 0.37, 0.37, 0.37 | 0.37 | 102 | 130 |
| Candidate | 0.39, 0.40, 0.40, 0.40, 0.40 | 0.40 | 149 | 149 |

Median wall time grew by 30 ms (8.1%) for 19 additional VM runs. The baseline
counts two executions per artifact leaf. The candidate names each variant and
passed 15 explicit source leaves per level, including both variants of both
codecs and the sequence steps. The timed selection had zero skips. The figures
describe this pilot workload and support keeping the matrix opt-in.

| Fresh command from the repository root | Outcome |
| --- | --- |
| `go test -count=1 ./test/spec/...` | Exit 0 in 3.85 s. All spec harness packages with tests passed. |
| `go test -count=1 ./test/spec/... ./test/integration/compiler ./test/integration/optimization ./test/integration/vm` | Exit 0 in 22.10 s. Includes the independent optimization-pipeline assertions and both artifact suites. |
| `go test -count=10 -cpu=1,2 -run "$controls" ./test/spec ./test/spec/exec` | Exit 0 in 12.51 s. All 28 controls passed in the parent runs. The two mislabeled-compiler children inherited `GOMAXPROCS=2` during both settings. |
| `go test -count=10 -cpu=1,2 -shuffle=73 -run "$pilot" ./test/integration/vm` | Exit 0 in 4.53 s. All pilot repetitions passed. |
| `go test -race -count=1 ./test/spec/...` | Exit 0 in 16.86 s. All spec harness packages with tests passed. |
| `go test -race -count=3 -cpu=1,2 -shuffle=73 -run "$pilot" ./test/integration/vm` | Exit 0 in 9.85 s. All pilot repetitions passed under the race detector. |

Clean-checkout verification used Go 1.26.9, `GOMAXPROCS=4`, loopback access,
and the Makefile's pinned staticcheck 0.7.0, revive 1.15.0, and `x/tools`
0.50.0 binaries. `make fmt` exited 0 in 10.82 s and `git diff --exit-code`
found no formatter changes. `make verify-full` exited 0 in 212.89 s. It ran
the race-enabled unit, integration, compatibility, and tooling-module tests,
the security and spec suites, pinned lint, and the CLI harness build.
The clean checkout remained clean. `git diff 01b3ee1a --check` passed.

For each row below run
`make verify-fast VERIFY_PACKAGE="$package" VERIFY_TEST="$name"`.
`$package` is `./test/integration/vm` for VM tests and `./test/spec/exec` for
`TestOptimizationMatrixControls`.

| Exact `$name` | Environment override | Outcome |
| --- | --- | --- |
| `TestConcatChainPreservesLeftToRightEvaluationOrder/VM/source/basic/concat_call_order` | Default | Exit 0, one execution. |
| `TestWarmupRebindsWhenEnvironmentFunctionNamesMatch/VM/source/basic/rebind_same_function_name` | Default | Exit 0, two sequence steps. |
| `TestProgramJSONRoundTrip/VM/source/basic/json/configured_query_with_mutable_parameter/original` | Default | Exit 0, one original JSON execution. |
| `TestProgramArtifactRoundTrip/VM/source/basic/msgpack/configured_query_with_mutable_parameter/decoded` | Default | Exit 0, one decoded MessagePack execution. |
| `TestVariables/CompileOnly/VM/none/RETURN_foo` | Default | Exit 0, one compilation expectation. |
| `TestVariables/VM/none/RETURN_foo` | Default | Exit 2 via Make, empty former selector. |
| `TestOptimizationMatrixControls/VM/source/basic/matrix` | `FERRET_TEST_MATRIX_CONTROL=missing` | Exit 2 via Make, empty. |
| `TestOptimizationMatrixControls/VM/source/basic/matrix` | `FERRET_TEST_MATRIX_CONTROL=excluded` | Exit 2 via Make, one skipped and zero passed. |

### Independent review

A fresh reviewer used the full candidate diff against verification policy
from `01b3ee1a`. Review restored the original JSON UDF and literal-query
coverage in both codecs where applicable, added a distinct prefix for
compile-only cases on mixed legacy paths, and preserved fixed programs
returned on the second legacy factory invocation. The debug probe now checks
point emission on a source that has an executable statement. A valid implicit
return with no points also passes. The historical state helper link now leads
to the audited revision.

The reviewer replayed the harness, both artifact suites, variable
classification, exact selection, delayed factory inputs and debug controls.
Affected suites and race checks were rerun on the revised candidate. The
review at that revision closed the findings above.

### PR review fixes

Review of `dd29dcc3` against `01b3ee1a` identified three harness defects.
With the regression cases in place, the original compile runner accepted an
empty case list at Basic and `verify-fast` counted its parent as one pass.
Both mislabeled-compiler children reported two CPUs when the parent used one.
On Linux/386, the first call to `UNTIL(2147483648)` returned false.

The test changes at `854f424d7af42affed9f66ff823f3094f6209958` require
a nonempty compile case list, check the CPU setting inside both children,
and retain the signed 64-bit limit in the loop fixture. The boundary test
makes one host call. Qualification used Go 1.27.4 on Darwin arm64 and the
offline Alpine 3.22 Linux/386 container documented in section 14.

| Command | Observed result |
| --- | --- |
| `FERRET_TEST_MATRIX_CONTROL=empty_compile_cases make verify-fast VERIFY_PACKAGE=./test/spec/exec VERIFY_TEST=TestOptimizationMatrixControls` | Expected failure. The child exited 1 with `compile-only matrix requires at least one case`. Make exited 2. |
| `GOMAXPROCS=2 go test -json -count=10 -cpu=1,2 -run "$controls" ./test/spec ./test/spec/exec` | Exit 0. All 29 named controls passed 20 times each (580 passes). Both mislabeled-compiler children reported 1 ten times and 2 ten times. |
| `go test -count=1 ./test/spec/... ./test/integration/compiler ./test/integration/optimization ./test/integration/vm` | Exit 0. All affected packages with tests passed. |
| `GOOS=linux GOARCH=386 CGO_ENABLED=0 go test -c -o "$qual386/vm.test" ./test/integration/vm`, then `/checks/vm.test -test.v -test.run '^TestForWhileUntilAccepts64BitLimit$'` in the section 14 container | Exit 0. The Basic execution returned Boolean true. The same test on the original fixture returned Boolean false and exited 1. |

## 16. Task 2.5 — Final specification harness qualification

**Candidate** `3e72488273b9f7f513fb696987e3ad8b111a8ae6` (`test/` tree
`f72ec52d1741a2a364ec7fb2a34e307ba64d743f`). The review policy came from
`ec2bae08646dd39dbf7f86acbd374cdfc19fa273`, the verified main revision
containing #1127. The coverage comparison starts at audit revision
`49c1ad8cd9e5016d6e353d752283054ede2d4196` and includes #1122, #1125,
the SORT follow-up `2c822232`, #1126 and #1127. Sections 12–15 retain the
historical experiments, review dispositions and performance measurements.

### Requirements and independent evidence

Each row has disposition **qualified** for the stated observation. Test names
refer to the candidate. The process controls inspect the child exit code,
named outcomes and diagnostic text. Lower-level matcher tests compare against
authored literals, expected errors or concrete Go values. [Assertion controls](../../../test/spec/exec/controls_test.go) · [Matrix and fixture controls](../../../test/spec/exec/matrix_controls_test.go) · [Native observation controls](../../../test/spec/native/observation_test.go)

| Stage 2 requirement | Implementation and executable evidence | Discriminating observation |
| --- | --- | --- |
| Numerical precision | `assert.Equal`, `EqualJSON` and `TestNumericComparison`, `TestJSONNumberComparison`, `TestExecutionAssertionControls/adjacent_integer` | Adjacent integers at 2⁵³ differ, including inside collections. Exact decimal spellings and numeric-looking strings have their specified comparisons. |
| Native type fidelity | `native.Capture`, `Match` and `TestNativeNumericResultTypes`, `TestNativeObservationFloatBits` | Both numbers serialize to `1`. Reading the open result distinguishes Int from Float. Independent bit patterns exercise signed zero and NaN. |
| Nested observations | `native.Observation` and `TestExecutionAssertionControls` children `native_nested_type`, `native_array_order`, `native_missing_property`, `native_extra_none_property` | Checks the mismatching path, item order, and absent versus present None. `TestNativeObservation` inspects the detached structure directly and detects later source mutation. |
| Error matching | `assert.ErrorIs`, `ErrorMessage`, diagnostic matchers and `TestErrorMatchers`, `TestDiagnosticExpectationControls`, `TestCollectScopeDiagnosticExpectation`, `wrong_runtime_kind` | Same wording with a different cause, wrong category, changed primary byte span, missing or reordered diagnostics each fail. |
| Failure phases | `Input.Resolve`, `Runner` and `assertExecution` with `fixture_as_compile_error`, `compile_as_execution_error`, `constructor_as_execution_error`, `invalid_environment`, `materialization`, `decoding` | Only the faulting VM run satisfies a runtime-error expectation. Host-entry counts separate failed setup from an executed host fault. |
| Observation bounds | `native.Capture` and `TestNativeObservationBounds`, `native_host_is_opaque` | Within-budget shared data succeeds. Cycles, oversized backing, depth/node/byte limits and unsupported values produce an invalid observation or a named failure. Borrowed host hooks stay untouched. |
| Resource lifetime | Open-result callback and encoded-result path in `assertExecution` with `native_open_result`, `result_closed_before_assertion`, `TestCollectScopeSortedProjectedResources` | Check identity while open, detached data after closure, and exactly one close for each of three adopted resources. |
| Cleanup | Deferred result and VM close in ordinary and sequence runners with `native_mismatch_cleanup`, `native_panic_cleanup`, their sequence counterparts and `TestExpectedExecutionErrorAndVMClose` | Mismatch or panic still closes the result. A matched division fault plus a failing VM close fails independently. Omitted/double-close challenges below test the count itself. |
| Optimization selection | `SourceCompiler.Resolve`, `TestMislabeledCompilerControls`, `TestSourceMatrixUsesDistinctOptimizationPipelines` and `TestRegisterExpectationControls` | A falsely labeled compiler fails. Independently expected UDF counts distinguish None from Basic, and register counts distinguish Basic from Full, alongside a typed result. |
| Fixture isolation | `FixtureFactory` and `TestFixtureIsolationControls/fresh`, `shared`, `fixture_error`, `environment_error` and `TestSiblingSpecOptions` | Reversed level order gets a fresh array and one host call per run. Shared state fails the second and third leaves. Extending a sibling preserves the first case’s environment and VM options. |
| Stateful sequences | `Sequence.Fixture`, `SequenceRunner`, `TestFixtureIsolationControls/sequence`, `TestWarmupRebindsWhenEnvironmentFunctionNamesMatch` | Two environments dispatch different implementations of the same host name. Reuse of the same VM result and closure before the next step are observed separately. Repetitions start with fresh fixtures. |
| Artifact isolation | `RunRoundTripsLevels` with `TestFixtureIsolationControls/shared_artifact`, `TestArtifactObservationControls`, and the configured query in both codec suites | Deliberate sharing fails on the decoded variant. Independent original and decoded fixtures each check a typed result, arguments, effects and mutation. |
| Side effects | Fixture and step `After` with `TestArtifactObservationControls/wrong_order`, `TestFixtureIsolationControls/sequence_effect`, `TestHostFunctionRecoveryFallbackFailurePropagates` | Swapping two host arguments preserves the nested return value and still fails the trace. The fault pilot checks two calls and the second call's diagnostic. |
| Selection integrity | `scripts/verify-test`, `TestVerifyTestReportsGoResults`, `TestOptimizationMatrixControls/missing`, `excluded`, `TestFixtureIsolationControls/sequence_selection` | Exact missing and skipped leaves give different nonzero results. A directly selected later sequence step fails before execution. A required matrix is checked against an independently enumerated set of leaves. |
| Compatibility | Legacy and explicit runners, `TestOptimizationMatrixControls/legacy_artifact`, `composed_program`, `legacy_compile_only`, `TestBytecodeExpectationControls`, `TestRegisterCoalescing` | Retains encoded and native assertions, compile-only diagnostics, register/bytecode checks and the fixed-program route. Only direct source executions supply compiler-mode evidence. |

### Integrated challenge and corrections

- **Composed input.** On `ec2bae08` with the four new controls overlaid,
  `go test -json -count=1 -run '^TestOptimizationMatrixControls$/^composed_' ./test/spec/exec`
  exited 1 in 2.05 s. A valid `RETURN 7` with a source-free compile-error
  expectation passed the child process as `Compiler/basic/Anonymous_program`.
  The native, replacement and prebuilt cases failed to compile empty source.
  `Input.Merge` now inherits input until an extender supplies an expression
  or builder. The four controls require the original Int, replacement Int,
  rejection of the false compilation fault and a single fixed-program leaf.
- **Compiler assertions.** At `c2a1c352` with the new matcher controls,
  `go test -json -count=1 -run '^Test(BytecodeExpectationControls|DiagnosticExpectationControls)$/^(trailing|truncated_prefix)$' ./test/spec/compile ./test/spec/assert`
  exited 1 in 0.96 s. Both matchers returned nil for a wrong answer. Instruction
  equality now checks length, opcode and operands. A diagnostic prefix must
  contain every promised entry, and an explicit count still requires exact
  cardinality. The good prefix permits additional diagnostics. The original
  `TestString` bytecode specification passes unchanged. One intermediate check
  stopped at build time while indexing a diagnostic iterator. Using the
  owning `Get` accessor restored compilation. The focused matcher, string
  and DISTINCT tests then passed in 3.52 s.
- **Types across codecs and effects.** Each independent `MARK` fixture
  records its arguments and returns Float(1) for either call. The positive
  control requires two native Floats nested in an object. Reversing arguments
  fails only the trace. Substituting an expected Int fails only the native
  assertion at `$["items"][0]`. The outer process requires 12 named leaves for
  each control (three modes, two codecs, two variants) and checks the reason
  at each leaf. [Artifact controls](../../../test/spec/exec/roundtrip_test.go)
- **Lifecycle challenge.** On the candidate, replace the one deferred
  `reportClose(t, "VM", instance.Close)` in `assertProgram` with zero or two
  copies using temporary Go overlays. Run
  `FERRET_TEST_VM_CLOSE_CONTROL=clean go test -json -count=1 -overlay="$overlay" -run '^TestExpectedExecutionErrorAndVMClose$' ./test/spec`.
  Both processes exited 1. The genuine division fault matched, and the close
  counter reported 0 (2.28 s) or 2 (2.41 s) instead of 1. The unmodified
  clean/failed pair separately challenges the error returned from close.

### Coverage integrity, ownership and review

The independent comparison found three lost observations. Task 2.5 restored
the encoded `"1.5ms"` duration alongside its native 1500 µs value, and
`TYPENAME` for five boundary integers alongside direct Int observations.
For legacy round trips, a temporary change omitting Full made the old
four-call control fail with two calls, while the Task 2.4 control passed.
The revised control requires all four None/Full × original/decoded leaves,
one `PING` per leaf and fixture-over-case-over-runner parameter precedence.
The unchanged legacy JSON UDF, literal query, MessagePack opcodes, host
bindings, metadata and encoded output comparisons still run.

Other material dispositions are traceable to sections 12–15. Unsupported
bytecode is checked at the VM constructor. Divide-by-zero retains its opcode
and specific error identity. Scalar DISTINCT checks the message and note.
WAITFOR retains read counts of one, two and two, and the dictionary benchmark
retains its hit/miss prechecks. Source-level COLLECT acceptance, symbol
visibility, SORT snapshots and captured-cell cleanup keep their independent
expectations. Replacing a shared host trace with a per-execution trace retained
the concat result and strengthened the argument and order checks. Four
formerly skipped COLLECT source cases now supply all three configured outcomes
(applied to compilation or execution as authored).

The remaining normally skipped cases have these dispositions. The independent
review enabled the original assertions in temporary archives of both
`49c1ad8c` and `ec2bae08`. Both revisions produced identical outcomes.
The six compiler cases and both deferred operators had already been excluded
at the audit. A passing original grouped DISTINCT case was restored. The two
gender groups both yield min 39 and max 45, so DISTINCT returns one object.

| Owner and named family | Candidate skips on Darwin arm64 | Reason and disposition |
| --- | ---: | --- |
| Parser/compiler diagnostics, `TestLiteralsSyntaxErrors` and `TestSyntaxErrors` | 5 + 1 | Incomplete string, member and object literals and dangling return comma. No original skip reason recorded. Reactivation finds different messages (one expected text is a placeholder). Parser diagnostic owners retain these exclusions. |
| VM integration loop fixtures, `TestForWhileDistinct` and `TestForWhileNested` | 6 + 4 | Five nested cases at None and Full use one stateful UNTIL counter for multiple loops. Replaying with each loop's own index passes the original results. Fixture repair belongs with these loop suites. |
| FQL array comparison, `TestArrayComparisonOperator` | 4 | The two `AT LEAST` forms are deferred to v2.1 in the source and fail compilation at None and Full. |
| SDK, stdlib objects, VM data | 4 | `TestToSliceOversizedHint`, `TestDecodeIteratorFailuresAndCancellation/collection_length_overflow`, `TestCopyListOversizedHint` and `TestObjectSnapshotOversizedHint` require a 32-bit Go int. |

To replay the skip review, remove only the 14 original `.Skip(...)` calls in
the two compiler syntax suites and three VM suites above in archives of each
historical SHA. Run `go test -count=1 -json -run '^Test(LiteralsSyntaxErrors|SyntaxErrors)$' ./test/integration/compiler`
and `go test -count=1 -json -run '^Test(ForWhileDistinct|ForWhileNested|ArrayComparisonOperator)$' ./test/integration/vm`
with the changed files supplied by `-overlay`. All four commands exited 1.
Compiler package times were 0.456/0.515 s (audit/main), with 6 of 61 leaves
failing. VM times were 1.467/1.544 s with 14 of 244 failing. Replacing only
nested UNTIL predicates with the corresponding index bound at `ec2bae08`
passed both complete loop suites in 1.248 s.

Fresh candidate review identified two further false passes on `54da028b`.

1. Building a second spec from the same base overwrote a slot in the first
   spec's environment options when the base slice had spare capacity. In the
   reviewer's `TestComposeEnvIndependent`, the first spec bound `x=1` but
   expected Int(2). It failed alone and passed after constructing an unused
   sibling binding `x=2`. Both composition and value builders now allocate a
   new option list on extension. `go test -json -count=1 -run '^TestSiblingSpecOptions$' ./test/spec/exec`
   failed in 1.16 s on the former implementation with four named controls.
   Building an unused sibling can now change neither the original parameter
   nor its VM constructor options. Mutable objects inside an option still
   belong to their fixture. The reviewer replayed the deliberately wrong
   spec with and without the sibling on `3e724882`. Both runs exited 1 at
   `expected Int(2), got Int(1)`.
2. The legacy register matcher accepted maximum R0 for a valid program
   containing `RAND R7`, `LOADZERO R0`, `RET R0`. Its private use/def
   switch silently ignored instructions outside its list. The test helper
   now counts only register-bearing operand positions, including the end
   of a CONCAT source window, and rejects unknown opcodes. Expected indices
   retain their width on 386. Direct compilation of the existing coalescing
   pilot declared four slots and returned R3 at Basic, versus two slots and
   R1 at Full. The independent reviewer compared operand roles for all 143
   opcodes against bytecode validation and replayed the R7 case. The two
   review findings were resolved on `3e724882`.

The shared execution assertion owns observation and result closure for
ordinary cases and sequence steps. The sequence runner additionally owns
cross-step VM lifetime. Both artifact variants reuse the ordinary program
runner. The changes stay in test support, integration fixtures and the
existing maintainer guides. No production API, FQL semantics, CI gate or
throughput-sensitive path changed in Task 2.5. The usage guide covers
native/encoded choice, factory ownership, sequence state, effect and close
timing, and exact selections. The base policy governed this review. The
candidate's review checklist adds explicit scrutiny of independent answers,
goldens, deletions and skips. [Usage](testing.md#fql-specification-assertions) · [Verification](verification.md) · [Review checklist](../../../REVIEW.md)

### Verification on the candidate

Fresh focused runs used Go 1.27.4 on Darwin 25.6.0 arm64, Apple clang
21.0.0, GNU Make 3.81, Git 2.56.1, warm module/build caches, no Go workspace
and `GOMAXPROCS=2`. Race runs set `CGO_ENABLED=1 GORACE=atexit_sleep_ms=0`.
The formatter and full tier ran in a clean local clone, with loopback access,
`GOTOOLCHAIN=go1.26.9 GOMAXPROCS=4` and the Makefile-pinned tools on PATH
(staticcheck 0.7.0, revive 1.15.0 and x/tools 0.50.0). Full uses normal Go
test caching. Some commands overlapped. Elapsed times describe this run.

The following selectors are shell variables used in the command table.

```sh
controls='^Test(SiblingSpecOptions|OptimizationMatrixControls|FixtureIsolationControls|MislabeledCompilerControls|ExpectedExecutionErrorAndVMClose|ArtifactObservationControls|WarmupRebindsWhenEnvironmentFunctionNamesMatch|CollectScope(Sorted)?ProjectedResources)$'
pilots='^Test(CollectScope(Sorted)?ProjectedResources|WarmupRebindsWhenEnvironmentFunctionNamesMatch|HostFunctionRecoveryFallbackFailurePropagates|ConcatChainPreservesLeftToRightEvaluationOrder)$'
width='^Test(ToSliceOversizedHint|DecodeIteratorFailuresAndCancellation|CopyListOversizedHint|ObjectSnapshotOversizedHint)$'
```

| Candidate command | Exit and wall time | Observed outcome |
| --- | --- | --- |
| `go test -json -count=1 ./test/spec/... ./scripts/verify-test ./test/integration/compiler ./test/integration/optimization ./test/integration/vm` | 0, 65.27 s | 10 tested packages passed, four had no tests. 20 named integration skips. Three nested failure events belong to the deliberately panicking inner run in `TestSequenceRunnerFailsUnexpectedPanics`. Its outer test and package passed. |
| `go test -json -count=10 -cpu=1,2 -shuffle=73 -run "$controls" ./test/spec ./test/spec/exec ./test/integration/vm` | 0, 36.13 s | Each of 79 named outcomes, including parents, passed 20 times. No skips. |
| `go test -race -json -count=1 ./test/spec/...` | 0, 39.72 s | All six tested harness packages passed under race. |
| `go test -race -json -count=3 -cpu=1,2 -shuffle=73 -run "$pilots" ./test/integration/vm` | 0, 27.28 s | Each of 32 named outcomes, including parents, passed six times. No skips. |
| `go test -json -count=1 -run "$width" ./pkg/sdk ./pkg/stdlib/objects ./pkg/vm/internal/data` | 0, 4.25 s | Four width-dependent cases skipped on arm64, as listed above. |
| `make fmt` followed by `git diff --exit-code` | 0, 28.97 s for Make | A preliminary format run reordered fields in a positional test table. The final keyed table formats cleanly. |
| `make verify-full` | 0, 172.94 s | Race-enabled package, integration and tooling suites, security, harness, pinned lint and CLI build. |
| `git diff --check ec2bae08 HEAD` | 0, under 0.1 s | Complete Task 2.5 diff. All 162 local links/anchors in the three changed documents resolved. Sections 1–15 and their reference definitions match the baseline byte for byte. |

**Named pilot accounting.** The fresh JSON log contained exactly one run and
one pass for each of 86 independently enumerated execution leaves and three
compile-only diagnostic leaves. At each level the 15 Task 2.4 leaves are two
arithmetic results, concat order, fallback fault, two warmup steps, two
resource steps, four configured artifact variants and three WHILE cases.
Add two temporal results, six integer boundaries, coalesced None, two nested
variable assignments and the sorted group-key regression per level. Five pipeline executions check UDF elimination
at all three and register coalescing at Basic/Full. The three compilation
rejections check the undefined final `i` and its primary span. Prebuilt and
debug controls were checked separately.

Each row below ran `make verify-fast VERIFY_PACKAGE="$pkg" VERIFY_TEST="$name"`.
Use `./test/integration/vm` for the first five rows, `./test/spec/exec` for
the last three. The control column sets `FERRET_TEST_MATRIX_CONTROL` only
where shown.

| Exact name | Control | Exit / seconds | Named evidence |
| --- | --- | --- | --- |
| `TestConcatChainPreservesLeftToRightEvaluationOrder/VM/source/basic/concat_call_order` | — | 0 / 3.06 | One execution |
| `TestWarmupRebindsWhenEnvironmentFunctionNamesMatch/VM/source/basic/rebind_same_function_name` | — | 0 / 2.05 | Both ordered steps |
| `TestProgramJSONRoundTrip/VM/source/basic/json/configured_query_with_mutable_parameter/original` | — | 0 / 1.66 | Original JSON execution |
| `TestProgramArtifactRoundTrip/VM/source/basic/msgpack/configured_query_with_mutable_parameter/decoded` | — | 0 / 1.71 | Decoded MessagePack execution |
| `TestVariables/CompileOnly/VM/none/RETURN_foo` | — | 0 / 1.84 | One compilation rejection |
| `TestOptimizationMatrixControls/VM/source/basic/matrix` | missing | 2 / 1.24 | Empty selection |
| `TestOptimizationMatrixControls/VM/source/basic/matrix` | excluded | 2 / 1.93 | One intentional skip, zero passes |
| `TestFixtureIsolationControls/VM/source/basic/sequence/fault` | sequence_selection | 2 / 1.29 | Named failure requiring the predecessor |

**Linux/386.** The native observation package tree matches the Task 2.3/2.4
evidence. Section 14 records the prior independent bit-pattern, bound and
integer tests. For Task 2.5, build the affected binaries with
`GOOS=linux GOARCH=386 CGO_ENABLED=0 go test -c -o "$out/exec.test" ./test/spec/exec`
and `GOOS=linux GOARCH=386 CGO_ENABLED=0 go test -c -o "$out/vm.test" ./test/integration/vm`.
Build the matcher controls with `GOOS=linux GOARCH=386 CGO_ENABLED=0 go test -c -o "$out/compile.test" ./test/spec/compile`.
Run the following using the digest in section 14.

```sh
docker run --rm --network none --platform linux/386 -v "$out:/checks:ro" \
  alpine@sha256:49340b346798875b5592e5d420241f2f9cfba5f47e62ebb1446a1b34734e898f sh -ec '
    uname -m
    /checks/compile.test -test.v -test.run "^Test(BytecodeExpectationControls|RegisterExpectationControls)$"
    /checks/exec.test -test.v -test.run "^Test(ArtifactObservationControls|OptimizationMatrixControls|SiblingSpecOptions)$"
    /checks/vm.test -test.v -test.run "^Test(IntegerLiteralBoundaries|ForWhileUntilAccepts64BitLimit|NativeDurationValues|ForWhileDistinct)$"'
```

The compile, exec and VM binaries built in 2.22, 4.00 and 6.88 s respectively
(all exit 0). The container reported i686 and exited 0 in 38.31 s.
318 leaves passed, including the wide-index rejection, register and sibling
controls, five boundary TYPENAME cases at both legacy levels, and the 64-bit
UNTIL limit. The six remaining WHILE DISTINCT leaves skipped as expected.

### Production exclusions and downstream readiness

On 2026-12-04, [#1123](https://github.com/MontFerret/ferret/issues/1123)
(grouping key overwritten during projection),
[#1124](https://github.com/MontFerret/ferret/issues/1124) (discarded projected
resources) and [#1081][resources] (runtime resource management, including
internally suppressed close errors) were open. A valid scope regression can
check visible bindings independently of the known key defect. The resource
pilots check escaping/adopted resources and runner-visible close results.
Returning the wrong key or leaking a discarded value remains a production
defect. All three require pre-Beta disposition. None prevents the harness
from observing its promised boundaries.

[Stage 3][s3] can use bounded deterministic inputs and fresh fixtures with
independent literal/reference expectations and detached native values. Replay
uses fixed inputs, CPU settings and shuffle seed. [Stage 4][s4] can run
equivalent sources at all three effective levels, compare detached captures,
match applicable errors and trace effects. Each requested execution needs a
named outcome. Both stages still own their generators, domain contracts and
reproduction/minimization policies. The current runner seeds randomness on a
background context. Future generated runs own per-case cancellation and the
outer timeout. Opaque host values require an explicit
fixture observation. Nondeterministic ordering and runtime-internal cleanup
need owner-specified oracles. [Trusted CI enforcement][trusted] remains
separate.

**Decision — Qualified with explicit limitations.** The 15 scoped harness
requirements have executable evidence on the candidate. The controls reject
wrong results, effects, cleanup counts and incomplete selections for their
intended reasons. The coverage and fresh candidate reviews have dispositions
for each material finding. The open production issues, remaining named skips
and bounds on native capture limit which behaviors subsequent stages can
claim. They do not block the scoped harness prerequisites for #1098 or #1099.

### PR #1128 review fixes

The follow-up candidate is the working-tree diff on PR head
`d5dbf1829a0405448e4d35adb87bac55aa54b35d` under review policy
`ec2bae08646dd39dbf7f86acbd374cdfc19fa273`.

- `TestRoundTripExecutesDecodedProgram` serializes a prebuilt program that
  returns Int(1) with each codec. After decoding, the original execution's
  fixture changes its constant to Float(1). Each child must pass the original
  leaf and fail the decoded leaf with the native type mismatch.
- The legacy round-trip control expects `[7, 5, 6]` at None and Full for both
  variants. The three values verify the fixture wins over the case, the case
  wins over the runner, and the runner supplies an otherwise unset parameter.
  Each leaf still requires one `PING` call.
- The register control validates a program with `CONCAT R0, R7, 0` followed by
  `RETURN R0`. The source window is empty, so the highest used register is R0.
  The matcher accepts R0 and rejects R7.

Each replay used `go test -count=1 -overlay "$overlay" -run "$selector" "$pkg"`
with a separate temporary replacement. All three commands exited 1 for the
expected named failures.

| Replacement | Package and selector | Wall time and outcome |
| --- | --- | --- |
| Execute the original program again for the decoded leaf | `./test/spec/exec`, `^TestRoundTripExecutesDecodedProgram$` | 1.21 s. Both decoded leaves passed unexpectedly, and both outer codec controls rejected those passes. |
| Reverse runner and case environment options | `./test/spec/exec`, `^TestRunRoundTripsAppliesEnvironmentOptionsToBothExecutions$` | 1.50 s. All four leaves returned 4 where the case must supply 5. |
| Restore the former CONCAT register calculation | `./test/spec/compile`, `^TestRegisterExpectationControls$/^empty_concat_source_window$` | 0.92 s. The matcher reported R7 for the empty window. |

The focused, affected, and race runs used Go 1.27.4 on Darwin 25.6.0 arm64
with `GOMAXPROCS=4` and a writable temporary build cache. The race run set
`GORACE=atexit_sleep_ms=0`. Pinned tools and Go 1.26.9 supplied the formatting
and full-tier checks. Initial Go invocations hit sandbox permissions on the
default build cache and were retried with the temporary cache.

| Follow-up command | Exit and wall time | Observed outcome |
| --- | --- | --- |
| `go test -count=1 -v -run '^Test(RoundTripExecutesDecodedProgram\|RunRoundTripsAppliesEnvironmentOptionsToBothExecutions\|RegisterExpectationControls)$' ./test/spec/compile ./test/spec/exec` | 0, 0.93 s | The codec controls, four legacy executions and empty CONCAT control passed. |
| `go test -count=1 ./test/spec/... ./scripts/verify-test ./test/integration/compiler ./test/integration/optimization ./test/integration/vm` | 0, 32.25 s | All ten tested packages passed. |
| `go test -race -count=1 ./test/spec/...` | 0, 15.27 s | All six tested harness packages passed. |
| `make fmt` in a temporary copy of the candidate | 0, 13.98 s | All three changed Go files match the formatter output. |
| `make verify-full` in the working tree | 2, 225.38 s | Tests and staticcheck passed. Revive reported 216 diagnostics in an ignored generated parser copy under `bin/website-output-docs`. |
| `make compile` in the working tree | 0, 0.64 s | CLI build passed. |
| `make verify-full` in a clean copy of tracked source with the follow-up Go diff | 0, 202.75 s | Race-enabled suites, security and harness suites, both linters, and the CLI build passed. |
| `git diff --check d5dbf182` | 0, under 0.1 s | Complete follow-up diff. All 147 local links and anchors in this report resolve. |

The `GOOS=linux GOARCH=386 CGO_ENABLED=0 go test -c -o "$out/compile.test" ./test/spec/compile`
command exited 0 in 14.39 s. Running the `compile.test` selection from the
Linux/386 procedure above with `--pull=never` reported i686 and exited 0 in
1.49 s. Both matcher suites passed, including the empty CONCAT control and
wide-index rejection.

## 17. Task 2.6 — Preserve COLLECT grouping keys during projection

**Baseline and review policy** `4eafd4ffe6463f73caaa95809f2b2920921a5667`.
**Code and test candidate** `c7191dcb728721b6e6d0d5c8e1ccf13698f8540a`.
The baseline includes the qualified Stage 2 harness. This correction addresses
[#1123](https://github.com/MontFerret/ferret/issues/1123) under the scope
contract from [#1121](https://github.com/MontFerret/ferret/issues/1121) and
[#1125](https://github.com/MontFerret/ferret/pull/1125).

### Reproduction and root cause

```fql
RETURN FOR i IN [1,1,2] {
    COLLECT g = i INTO rows = i + 100
    SORT g
    RETURN [g, rows]
}
```

The default projection reproduction is
`RETURN FOR h IN [1] { COLLECT a = h INTO rows RETURN [a, rows] }`.
Insert `KEEP h` after `rows` for the explicit projection reproduction.
Replace `i + 100` with `0` in the custom query to test group membership
when distinct keys have the same projection.

| Case | Baseline result at None, Basic and Full | Independently specified result, passed at all three levels |
| --- | --- | --- |
| Custom | `[[101,[101,101]],[102,[102]]]` | `[[1,[101,101]],[2,[102]]]` |
| Default | `[[{"h":1},[{"h":1}]]]` | `[[1,[{"h":1}]]]` |
| KEEP | `[[{"h":1},[{"h":1}]]]` | `[[1,[{"h":1}]]]` |
| Identical custom values | `[[0,[0,0,0]]]` | `[[1,[0,0]],[2,[0]]]` |

The VM spec reads native values. It identified the wrong integer in the
custom query, an object where an integer key was expected in the default
and KEEP queries, and one group where two were expected in the constant
projection. A separate replay of each query with `spec.Compile(query, level)`
and `spec.Run(program)` recorded all 12 full results for each revision in 1.43 s on the baseline
and 0.83 s on the candidate.
The CLI's `-ol` flag applies to its dry-run compiler. The execution evidence
uses the specification runner's explicit level selection.

The single grouping-expression compiler can return an existing binding's
register. The previous lowerer also chose the input row register as the
projection destination. A custom projection moved its result there. Default
and KEEP built the object in a temporary register when they needed to read
the old register, then moved the completed object over the key. A direct
loop-value read, a `LET` alias of that value, and a previous COLLECT's value
binding all exposed the collision. A separately computed key and an explicit
FOR IN index had distinct operands in the probes. The fused aggregate path
could update the right group before inserting the projection under a different
key. The generic path could request an aggregate list for the wrong group.

An evaluated key must remain available through its last collector consumer.
Custom INTO now supplies the expression operand directly. Default and KEEP
build the object in a fresh register and record its object type there.
Aggregate selectors still read the grouping operand before projection
evaluation. The unprojected collector paths still select their original input
operand. The row scope ends after projection and insertion.
[Grouping scope and lowering](../architecture/overview.md#grouping-scope)

### Bytecode, regression and ownership evidence

The table records the first `PUSHKV` key and value, followed by the complete
program's register and instruction counts. Inspect each query with
`printf '%s\n' "$query" | "$cli" -dry-run -ol "$level"` against the
baseline and candidate builds from `test/cli.go`.

| Reproduction and level | Baseline key/value → candidate | Registers | Instructions |
| --- | --- | ---: | ---: |
| Custom, None | R6/R6 → R6/R9 | 20 → 20 | 47 → 46 |
| Custom, Basic | R6/R6 → R6/R9 | 20 → 20 | 46 → 45 |
| Custom, Full | R3/R3 → R3/R4 | 7 → 7 | 46 → 45 |
| Default and KEEP, None and Basic | R4/R4 → R4/R6 | 10 → 10 | 26 → 25 |
| Default and KEEP, Full | R3/R3 → R3/R4 | 6 → 6 | 26 → 25 |

The direct identity query `INTO rows = i` can still use the same operand
twice at insertion. Liveness reads both operands for a collector write and
both inputs to the fused aggregate update. Full register coalescing retains
the distinct operands when the projection produces a different value. The
compiler checks require the iterator definition to reach the key and the
scalar, object or dynamic expression to reach the projection directly. They
replace four assertions that required an intermediate move. The ordinary
counter and global and grouped aggregate fast-path tests still run.
[Compiler probes](../../../test/integration/compiler/compiler_for_in_collect_perf_test.go)

The explicit VM matrix checks an iterator index, computed key, row-local
alias, composite key, generic and fused aggregation, FOR WHILE, empty input,
nested groups and successive COLLECTs. A fresh host recorder at each level
expects one grouping, aggregate-argument and projection call per row, in
clause order. The original implementation already passes the trace control.
[Typed VM specs](../../../test/integration/vm/vm_collect_projection_key_test.go)

Collector insertion uses the existing ownership transfer for the key and
projection operands. The direct-key resource case verifies each escaping
projection value's identity and open state, adopts the values through the
existing fixture, and checks exactly-once closure after result and VM
cleanup. The existing unsorted, sorted and hidden-resource probes also pass.
Grouping and projecting the same runtime value retains its identity.
Discarded projected resources remain tracked by
[#1124](https://github.com/MontFerret/ferret/issues/1124).

### Verification

Focused, integration, benchmark and 386 builds used Go 1.27.4 on
Darwin 25.6.0 arm64 on an Apple M2 Max. Formatting and full verification
used Go 1.26.9 with the Makefile-pinned tools, Apple clang 21.0.0, GNU Make
3.81 and Git 2.56.1. Host tests used `GOMAXPROCS=4`. Wall times include
overlap between independent checks.

```sh
red='^TestCollectProjection(PreservesGroupingKey|GroupingShapes|EvaluationOrder|PreservesOwnedResource)$'
focused='^(TestCollectProjection.*|TestCollectAggregate.*|TestCollectScope.*|TestFor(While)?Collect.*)$'
compiler386='^Test(CollectProjection.*|CollectAggregate.*|CollectScope.*)$'
vm386='^Test(CollectProjection.*|CollectAggregate.*|CollectScope.*|For(While)?Collect.*)$'
```

| Command | Exit and wall time | Recorded result |
| --- | --- | --- |
| Baseline code plus candidate test cases, `go test -json -count=1 -run "$red" ./test/integration/vm` | 1, 1.72 s | All 12 original and identical-value cases failed as expected. Among the 30 grouping-shape cases, 15 passed and 15 exposed the collision. All three effect traces passed, and all three direct-key ownership executions hit the baseline defect. |
| Baseline code plus candidate test cases, `go test -json -count=1 -run '^TestCollectProjectionCollectorOperands$' ./test/integration/compiler` | 1, 1.92 s | All 12 compiler cases detected the same register in both operand positions. |
| `go test -json -count=1 -run "$focused" ./test/integration/compiler ./test/integration/vm` | 0, 3.82 s | All 542 named outcomes passed, including 12 compiler operand cases, 42 native grouping results, three call traces and three direct-key ownership executions. Zero skips. |
| `go test -json -count=1 ./pkg/compiler/... ./pkg/vm/... ./test/integration/compiler ./test/integration/optimization ./test/integration/vm ./test/spec/...` | 0, 21.33 s | All 19 packages with tests passed. Four packages had no tests. The 21 pre-existing skips cover parser diagnostics, WHILE and comparison fixtures, and a 32-bit-only VM data check. |
| `make fmt` and `git diff --exit-code` against the staged candidate | 0, 10.23 s | The formatter produced no diff. |
| `make verify-full` from a clean candidate checkout | 0, 207.74 s | Race-enabled package and integration suites, security and harness tests, lint and CLI build. |
| Linux/386 compiler and VM builds and replay below | 0, 10.95 s and 1.98 s to build, 23.09 s to run | The offline container reported i686. All 542 named outcomes passed, with zero skips. |

```sh
for suite in compiler vm
do
    GOOS=linux GOARCH=386 CGO_ENABLED=0 go test -c -o "$out/$suite.test" "./test/integration/$suite"
done
docker run --rm --pull never --network none --platform linux/386 \
    -v "$out:/checks:ro" \
    alpine@sha256:49340b346798875b5592e5d420241f2f9cfba5f47e62ebb1446a1b34734e898f \
    sh -ec 'uname -m
        /checks/compiler.test -test.v -test.count=1 -test.run "$1"
        /checks/vm.test -test.v -test.count=1 -test.run "$2"' \
    sh "$compiler386" "$vm386"
```

### Performance

Built identical benchmark sources on the baseline and candidate with
`go test -c -o "$bench_binary" ./test/benchmarks`. Warm-cache runs used
the same Go 1.27.4 host, with `GOMAXPROCS=2` and six samples of 250 ms
per workload. Baseline and candidate took 43.45 s and 41.83 s respectively.

```sh
filter='^Benchmark(CompilerCollectScope|CollectProjection_(AllVars|Keep|Custom|SingleGroup)_(None|Basic|Full)|CollectProjection_DirectIdentity|GroupedCollectAggregateLarge_Full|GenericGroupedCollectAggregate_Full)$'
"$bench_binary" -test.run '^$' -test.cpu=2 -test.bench "$filter" \
    -test.benchmem -test.benchtime=250ms -test.count=6
benchstat "$baseline_log" "$candidate_log"
```

| Workload | ns/op, baseline → candidate | B/op, baseline → candidate | Allocations/op, baseline → candidate |
| --- | ---: | ---: | ---: |
| Compile grouped | 2,573,179 → 2,431,448 | 3,090,949 → 3,090,940 | 41,244.5 → 41,244 |
| Compile grouped INTO | 1,855,151 → 1,795,229 | 2,347,765 → 2,347,128 | 31,310 → 31,281 |
| Custom projection, Full | 53,098 → 45,442 | 34,520 → 34,520 | 654 → 654 |
| Default projection, Full | 51,421 → 51,044 | 44,120 → 44,120 | 854 → 854 |
| KEEP projection, Full | 47,885 → 45,186 | 34,520 → 34,520 | 654 → 654 |
| Single group, Full | 1,541,624 → 1,401,050 | 1,622,525 → 1,622,524 | 39,517 → 39,517 |
| Direct identity projection, None | 106,708 → 67,869 | 81,192 → 81,192 | 1,234 → 1,234 |
| Direct identity projection, Full | 87,211 → 58,727 | 81,192 → 81,192 | 1,234 → 1,234 |
| Fused grouped aggregation, Full | 3,106,749 → 3,060,014 | 259,530 → 259,529 | 21,419 → 21,419 |
| Generic grouped aggregation, Full | 3,904,322 → 3,899,496 | 2,071,106 → 2,071,105 | 63,640 → 63,640 |

Allocation counts stayed equal across all execution workloads. Grouped INTO
compilation used 29 fewer allocations per operation and about 637 fewer
bytes. The unchanged loop compile control measured 13% faster in the second
run, and several workloads had wide timing ranges. The sampled runs showed
zero timing regressions. Host variability limits attribution of the
timing differences.

### Independent review and remaining limitations

The fresh-context review used separate clones of the baseline and
`c7191dcb`, Go 1.27.4 and `CGO_ENABLED=0`. It traced the grouped aggregate
updates, projection definitions, liveness uses and VM ownership transfer.
Its independent disassembly reproduced the register counts above. An ignored
input binding also lost a redundant cached iterator-value read, saving one
register at None and Basic.

- `go test -json -count=1 ./test/integration/compiler ./test/integration/vm -run 'Test(Collect|ForCollect|ForWhileCollect|DiscardedAndReturnlessFor)'`
  passed 105 compiler and 539 VM leaves, including all 60 new execution and
  bytecode leaves. Replaying the new tests on the baseline produced 42
  expected failures and 18 passes.
- `go test -count=1 ./pkg/compiler/... ./test/spec/... ./test/integration/optimization/...`
  passed. Review-only VM probes passed 42 of 42 leaves on the candidate.
  The baseline had 15 expected failures and 27 passes. A mutable object
  used as both key and projection retained its identity and reflected
  projection-time mutation in both results.
- The documented [#1124](https://github.com/MontFerret/ferret/issues/1124)
  repro returned `[7]` with zero closes for each discarded projected
  resource on both revisions at all three levels. The defect remains
  open under its existing ownership follow-up.

The reviewer found zero material issues. `git diff --check 4eafd4ff`
passed, and the existing audit and qualification records and references
match the baseline.


## 18. Task 2.7a — Resource ownership investigation

The [resource ownership review](../architecture/resource-ownership-review.md)
replays the discarded COLLECT projection from #1124 at None, Basic and Full.
It compares raw open-result, post-result and post-VM resource observations
with the materialized, public embedding and debugger lifecycles. The existing
escaping-projection fixtures continue to qualify explicit adoption. The audit
uses independent acquisition and close recorders for automatic cleanup and
records outstanding Beta decisions and their owning issues.

[parent]: https://github.com/MontFerret/ferret/issues/1115
[s1]: https://github.com/MontFerret/ferret/issues/1116
[s2]: https://github.com/MontFerret/ferret/issues/1117
[s3]: https://github.com/MontFerret/ferret/issues/1098
[s4]: https://github.com/MontFerret/ferret/issues/1099
[s5]: https://github.com/MontFerret/ferret/issues/1118
[s6]: https://github.com/MontFerret/ferret/issues/1119
[s7]: https://github.com/MontFerret/ferret/issues/1120
[local]: https://github.com/MontFerret/ferret/issues/1097
[trusted]: https://github.com/MontFerret/ferret/issues/1100
[language]: https://github.com/MontFerret/ferret/issues/1078
[embedding]: https://github.com/MontFerret/ferret/issues/1079
[resources]: https://github.com/MontFerret/ferret/issues/1081
[for]: https://github.com/MontFerret/montferret.github.io/blob/4dfc3246336647339a3313ce682c5f76ab269c52/content/docs/language/control-flow/for.md#collect
[udf]: https://github.com/MontFerret/montferret.github.io/blob/4dfc3246336647339a3313ce682c5f76ab269c52/content/docs/language/functions/user-defined.md
[lab]: https://github.com/MontFerret/lab/issues/66
[editorium]: https://github.com/MontFerret/editorium/issues/32
