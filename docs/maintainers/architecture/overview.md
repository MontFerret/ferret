# Ferret v2 Architecture

Ferret v2 is a compiled, embeddable query language and runtime. This guide
describes the stable subsystem boundaries used by contributors. Current code and
tests remain authoritative for implementation details that evolve within those
boundaries.

## Execution pipeline

```text
source.Source
    -> ANTLR lexer and parser
    -> compiler frontend and diagnostics
    -> compiler lowering and optimization
    -> bytecode.Program
    -> VM execution
    -> runtime.Value
    -> encoding.Content
    -> consumable encoding.Output
```

`pkg/source` owns indexed source text and identity. Portable positions, spans,
locations, and ranges are aliases of `github.com/MontFerret/api/source` types. Source-aware behavior begins
there so parser, compiler, diagnostics, formatter, and debugger integrations use
the same coordinates instead of translating them independently.

`pkg/parser` creates the FQL token stream and parse tree. Grammar sources live in
`pkg/parser/antlr`; generated Go, token, and interpreter artifacts live primarily
in `pkg/parser/fql`. Parser-specific diagnostic collection lives in
`pkg/parser/diagnostics`, while `pkg/diagnostics` provides shared diagnostic and
rendering concepts.

`pkg/compiler` owns semantic analysis, lowering, optimization, and program
construction. It consumes parsed FQL and produces `bytecode.Program`; runtime-only
behavior does not belong in the compiler unless it is an explicit compile-time
semantic or validation rule. Compiler output must preserve the program semantics
expected by the VM. Integer literal parsing and constant analysis use the
runtime's signed 64-bit integer range, independently of the host's native `int`
width. This also applies to recovery retry counts; follow the shared
[integer-width rule](runtime.md#integer-width) at compiler/runtime boundaries.

`pkg/bytecode` owns instructions, operands, functions, executable metadata, and
the program model consumed by the VM. Its `artifact` and `format` subpackages own
serialized program loading and formats. Bytecode shape changes normally affect
compiler emission, VM execution, validation, debugger metadata, and possibly
`pkg/asm`.

`pkg/vm` owns register-based execution, frame and register state, dispatch,
cancellation safepoints, cleanup, result ownership, VM pooling, and retained
debug execution. `pkg/runtime` owns the values and semantic contracts used by the
VM; `runtime.Value` is their shared value abstraction. Runtime value behavior
belongs here, not in VM, stdlib, encoding, or debugger-specific type switches.
See [Runtime and lifecycle](runtime.md) for those boundaries.

`pkg/encoding` turns runtime values into external representations. Encoding is a
consumer of runtime semantics and VM result ownership; it does not redefine
value behavior.

## Embedding layer

The root `ferret` package is the preferred public embedding façade. It contains
curated aliases, constants, and forwarding functions over `pkg/engine` and the
owning source, runtime, encoding, module, logging, diagnostics, artifact, and
debugger packages, without substantial engine implementation. Shared vocabulary
targets those owners directly, preserving type identity without an engine relay.
`pkg/engine` owns the native engine API and composes the compiler, bytecode
loader, runtime host, VM pool, modules,
filesystem, network, encoders, hooks, and logging:

```text
Engine -> Plan -> Session -> Output
              \-> DebugSession
```

An `Engine` owns host-scoped services and compilers. Compilation or artifact
loading creates a reusable `Plan`, which owns a VM pool for one program. A
`Session` borrows a VM and supplies per-execution environment and output
settings. A `DebugSession` uses retained VM state and debugger metadata. These
objects have explicit cleanup responsibilities described in
[Runtime and lifecycle](runtime.md) and [Debugger architecture](debugger.md).

The native engine owns composition and lifecycle policy, not the underlying
semantics of runtime values, modules, codecs, filesystems, networks, or debugger
inspection.

Root-level `uapi` is the official public integration with
`github.com/MontFerret/api`, alongside the primary Native `ferret` entry point.
Its constructors are not re-exported through the root façade.
It imports `pkg/engine` and the portable API and
translates options, source representations, output handles, and diagnostics.
Native engine types and options remain independent
of the portable runtime interfaces. `New` creates and owns a Native engine;
`Wrap` borrows one. Runtime close delegates to Native for owned engines and is a
no-op for borrowed engines. Plan and session close calls delegate to Native.
The adapter projects terminal output errors through delegation and owns no execution
admission, cancellation, buffering, or descendant tracking.
Its local `Plan.Params(ctx)` and `Runtime.Version(ctx)` metadata methods check
caller contexts directly because there is no context-aware Native operation to
delegate to. Native `Plan.Params()` remains context-free; `Runtime.Version`
returns the Ferret Core implementation version supplied to `New` or `Wrap`.
See [Universal adapter](universal-api.md).

The façade fans out to `pkg/engine` for native engine semantics and directly to
lower-level packages for shared vocabulary and convenience helpers. Engine
implementation dependencies flow through `pkg/engine -> pkg/engine/internal/* ->
lower-level pkg/*`, with direct lower-level imports where needed.
`pkg/engine` exposes engine configuration, behavior, and semantic vocabulary; it
does not republish lower-level APIs for the façade. Engine internals are used
only within the engine subtree and must not import the native engine or root
façade. Lower-level production
packages must not import root `ferret`; compiler, runtime, VM, bytecode, and
stdlib remain independent of both embedding packages. Integrations such as
compatibility adapters and the SDK test harness may use `pkg/engine` because
they construct and own native executions. Native adapters and implementation
tooling depend on `pkg/engine` only when they require engine semantics, never for
convenience types or helpers. Public API tests and downstream-style examples use
root `ferret`.

`pkg/engine/internal/bootstrap` constructs compilers, orchestrates module
registration and host finalization, snapshots hooks, runs initialization, and
creates the session limiter. It owns rollback until a successful build transfers
its dependencies to the native Engine. `pkg/engine/internal/host` builds module
bootstrap services and snapshots host registries and lifecycle hooks.
`pkg/engine/internal/session` owns session preparation and rollback. Its
`Execution` component owns an ordinary session's VM, environment, host-resource
manager, permit, context services, materialization, and once-only cleanup.
`engine.Session` remains the native domain type, retaining run admission, run
hooks, and output/error decisions. Debug construction shares preparation but
hands retained VM ownership to `pkg/debugger.Session`; `DebugServices` owns only
host resources and its permit. The native engine retains public configuration,
option application, stdlib registration, optimization-level translation, final
Engine assembly, and Engine/Plan/Session orchestration.

`pkg/engine/internal/resource` owns lifecycle metadata for host services within
one owner.
The configuration creates one manager and hands it to bootstrap; successful
construction transfers that manager to the completed Engine. Session construction
creates a separate manager for each ordinary or debug session. Typed filesystem
and network references stay with their consumers.
Owned registrations carry cleanup callbacks, while borrowed registrations record
ownership outside the scope. The manager provides no service lookup or dependency
resolution.

See the [engine boundary audit](engine-boundaries.md) for the retained export
inventory, internal API rationale, consumer classifications, and deferred API
questions.

## Package ownership

### Language frontend and tooling

* `pkg/source`: indexed source identity and text, with API-owned coordinates.
* `pkg/parser`: grammar integration, token transformation, parse trees, and
  parser diagnostics.
* `pkg/diagnostics`: shared diagnostics, labels, notes, hints, and rendering.
* `pkg/compiler`: semantic analysis, lowering, optimization, debug metadata
  emission, and program construction.
* `pkg/formatter`: FQL pretty-printing and canonical source layout.
* `pkg/asm`: assembly and disassembly support for bytecode tooling.

### Execution and external boundaries

* `pkg/bytecode`: executable program and artifact contracts.
* `pkg/vm`: execution machinery, VM state, results, and pooling.
* `pkg/runtime`: value types, comparison, function registries, iteration,
  streaming, and host-facing runtime contracts.
* `pkg/encoding`: codecs, output encoding, and materialization integration.
* `pkg/fs`: controlled filesystem construction and access policy.
* `pkg/net`: controlled network services and HTTP policy.
* `pkg/logging`: observational logging support; language semantics and control
  flow must not depend on log output.

### Extensions and developer tools

* `pkg/module`: reusable engine module and lifecycle-hook contracts.
* `pkg/sdk`: supported helpers for module and host-value authors.
* `pkg/stdlib`: built-in functions, namespaces, and capability groups.
* `pkg/debugger`: source-level debugger policy over retained VM execution.
* `pkg/internal`: implementation details that are not extension contracts.

See [Modules, SDK, and standard library](modules.md) and
[Debugger architecture](debugger.md) for the extension-specific boundaries.

## Change routing

| Change | Begin with | Coordinate with |
| --- | --- | --- |
| FQL syntax | `pkg/parser/antlr` | parser diagnostics, compiler, formatter, integration tests |
| Semantic analysis | `pkg/compiler` | source spans, diagnostics, compiler tests |
| Optimization | `pkg/compiler/internal/optimization` | bytecode behavior, VM/integration tests, benchmarks |
| Opcode or program shape | `pkg/bytecode` | compiler emission, VM, artifact validation, debugger, asm |
| Runtime value semantics | `pkg/runtime` | VM, encoding, stdlib, debugger consumers |
| Execution or cleanup | `pkg/vm` | runtime ownership, embedding lifecycle, benchmarks |
| Encoded representation | `pkg/encoding` | runtime values and borrowed synchronous reader/writer I/O |
| Output materialization and consumption | `pkg/engine` | encoder contracts, VM results, debugger completion, and UAPI |
| Source formatting | `pkg/formatter` | parser grammar and formatter fixtures |
| File or network policy | `pkg/fs` or `pkg/net` | native engine host/session context and stdlib adapters |
| Embedding API | root façade and `pkg/engine` | modules, VM, runtime, and public API tests |
| Native to Universal adaptation | `uapi` | portable contracts, Native options and lifecycle, adapter tests |

Use this routing with the shared
[ownership and boundary principles](../engineering/principles.md#ownership-and-boundaries).

## Generated and source artifacts

The `.g4` files under `pkg/parser/antlr` are parser sources. The generated
`pkg/parser/antlr/FqlLexer.tokens` file and artifacts under `pkg/parser/fql` are
derived by the `go:generate` directives in `pkg/parser/parser.go`.

The [parser generation workflow](../engineering/workflow.md#parser-generation)
owns the rules for changing grammar sources, regenerating artifacts, and
coordinating language changes across subsystems.

## Diagnostics and formatting

Runtime execution errors and internal invariant violations are different
failure classes and must not be collapsed.

User-facing diagnostics should retain the most accurate source span available.
Parser and compiler failures distinguish syntax errors, semantic errors, runtime
type errors, and internal invariants instead of replacing them with a generic
message. Labels, notes, and hints should make common misuse actionable. Tests for
diagnostic changes should assert both the category or message contract and span
accuracy.

Published diagnostic spans are zero-based, half-open byte offsets and must obey
`0 <= Start <= End <= len(Source.Content())` for every annotation. Missing syntax
uses a zero-width insertion point at the relevant token boundary, including
`[N,N)` at EOF. Existing offending syntax uses its actual source range. Native
positions retain one-based lines and byte columns. Parser producers use ANTLR
rune offsets, including when inspecting a suffix of the original input. A
producer that locates text with a byte-indexed search converts the selected
match to rune boundaries before storing the annotation. The compiler (including
analysis) and formatter convert their owned annotations to bytes once, at
publication. The shared internal `sourceoffset` package maps rune boundaries,
including EOF, with an allocation-free ASCII identity map. During recovery,
line lookup extends its map only through the furthest annotation seen.
Conversion does not change parser tokens or invent annotations for errors
without locations.
Producers own coordinate correctness; source lookup and Universal API projection
must not repair invalid spans. Caret visibility and snippet layout belong to
diagnostic rendering, not span construction.

`SpanRenderer` renders valid zero-width insertion points with a single caret,
including insertions at EOF of a nonempty source. It continues to reject invalid
spans without repairing their coordinates. Snippet carets convert byte columns to
display columns: each rune occupies one cell and a tab advances to the next
multiple of four. The diagnostic formatter tracks primary
annotation presence independently of its coordinates, so `[0,0)` is rendered at
the start of a nonempty source. Secondary annotations render before the primary;
diagnostics without a primary annotation do not gain a synthetic source marker.
Formatter tests cover source locations, snippets, markers, labels, and nested
diagnostics. Compiler-to-formatter tests preserve this human-visible contract
alongside structural coordinate assertions for representative malformed FQL.

Incomplete-literal diagnostics establish the construct from parser context and
lexer tokens before applying generic token heuristics. An array is ready to close
when its entries are complete; empty arrays and a trailing comma do not require
another item. Error-path validation reuses the generated entry grammar on the
original buffered tokens, with a separate bounded cursor and cached results.
Recovery-action `RETURN` tokens remain part of their entry rather than marking a
following statement. Recovery productions intentionally accept partial tails
for diagnostics, so error-path entry validation also checks that their required
parts are present; grammar acceptance alone does not prove completeness.
Earlier missing separators, missing operands, unfinished inner constructs, and
non-literal brackets must not become an outer-array closing diagnosis. Missing
closers use zero-width spans after the last syntactic token, before trailing
whitespace or comments, while preserving the compiler's coordinate conversion.

Every FQL parser uses the error strategy from `pkg/parser/diagnostics`. It keeps
ANTLR's recognition and recovery, but a failed prediction quotes a bounded
excerpt read from the source instead of ANTLR's concatenation of every token in
the attempted alternative. Classification reads fixed ANTLR report prefixes
for inline insertion and deletion and for the source-only diagnostic API.
Exception types identify failed predictions,
mismatches, and failed predicates. Matchers use rule identity, expected tokens
at the offender, and actual source tokens or validated rule boundaries to
choose a repair. In a failed prediction, the expected set describes the
rewound decision. Its excerpt is for display.

A report that no matcher classifies is published by what the parser found.
`Unexpected token '…'` and `Unexpected end of input` use the offender's range.
Fallback hints name expected tokens only when the set is the end of input or
one or two literal tokens. Published messages quote at most a bounded prefix of
a token's text. These limits are in `report_bounds.go`.

Lexical and parser recognition failures share one operation-owned listener and
error limit. `Parser.AddErrorListener` and `RemoveErrorListeners` apply to both
recognizers. `New` runs token-stream transformers synchronously in order.
After transformation, listener methods target the lexer exposed by the final
stream. If the token source hides its lexer, the methods still target the
original lexer, and a transformer hiding a replacement owns its listeners.
Callers using lazy wrappers can take ownership before the first read. Eager
transformers configure the lexer they read before buffering tokens. The
[compatibility note and example](parser-diagnostics-review.md#low-level-parser-compatibility)
show how to register for both phases.

Default mode has a catch-all token. The only current lexical failure is a
terminal backslash in template mode. The listener records the escape before
admission, including when lookahead reports it during parser classification. A
closing-backtick insertion at the escape or a generic EOF report at its end can
repeat the same repair. The listener reconciles these using the repair kind and
insertion span. A specific repair at the same location can still be independent.

The handler retains up to ten actionable diagnostics by default. When lexer or
parser candidates compete for a slot, an earlier primary span takes precedence
after recovery suppression and deduplication. Ties favor a lexical failure,
then encounter order. Unlocated candidates follow located ones for recognition
admission. Publication preserves encounter order among retained repairs on each
side of a lexical failure. An omitted lexical diagnostic still records a failed
parse. Lowering retains diagnostics in encounter order up to the same cap.
Recovered internal failures bypass the cap and precede any limit notice. The
collection keeps its identity.

For a publication limit of `N`, the parser listener classifies at most
`N + max(N, 8)` recognition callbacks. Lexical callbacks have their own path,
so eager buffering does not consume this allowance. One callback can contribute
several repairs through the existing bounded literal analysis. The handler
appends `Too many errors` only after it omits an eligible diagnostic. If a
callback is skipped because the classification allowance ran out, it appends
`Diagnostic processing limit reached`. The notice follows the actionable
diagnoses, carries the operation's source, and has no annotations. Recognition
notices have syntax kind and lowering overflow retains semantic kind. The
compiler and Universal API publish the same sequence and source identity.

Inspection lexers are silent and fold lookahead like the production lexer,
preserving original spelling and rune offsets. Parser-backed matchers share
the original token buffer and build a default-channel view on demand. Token
patterns in a valid prefix remain evidence after a later failure. WAITFOR, QUERY
and other speculative rule checks validate original tokens on a separate
cursor. QUERY missing-`IN` repairs require an owning payload boundary.
Quoted strings and template chunks supply literal content, and unmatched quote
repairs are anchored to actual lexer tokens. WAITFOR validates an expression
boundary before using it as an insertion point and skips completed parentheses,
arrays, objects, and template
interpolations when locating the event. A failure at a closing token still
belongs to the inner expression; an unmatched enclosing opener or active inner
wait prevents selecting an outer event.
An enclosing closer ends a WAITFOR operand scan. If it immediately follows
`IN`, the missing-source diagnostic points to that `IN`. The event-clause scan
looks for `EVERY` at the enclosing event wait's nesting level, so a polling
clause inside an operand keeps its own scope. When prediction rewinds, the
listener considers both the reported token and the last inspected token.
A missing-IN repair at a rewound offender takes precedence over the inspected
inner expression only after the event operand parses without recovery. Syntax
analysis records verified operand intervals to suppress later recovery
complaints inside them. Independent reports outside them remain visible.
QUERY template inspection extends an invalid-dialect span from its opener only
through a real closing token reached without parser recovery or skipped input
in the literal.

`pkg/formatter` consumes current parser semantics and owns canonical FQL layout.
Formatter changes must preserve executable meaning and should be covered by
focused fixtures or integration tests. A syntax change should update formatter
handling in the same change when the new construct can be emitted or reformatted.
Formatted programs must parse with the same meaning and format identically on
a second pass. Keep ordinary ranges compact (`lo..hi`), but put spaces on both
sides of `..` when an adjacent operand would join it to a dot (`. .. 10`,
`1 .. .name`). In `return (DISTINCT.values)`, keep a pair of parentheses so
the parser reads `DISTINCT` as the start of the value.
In `f() on error return (1)..3`, the closing parenthesis keeps the range
outside the recovery action. The same rule applies to direct retry delays such
as `f() on error retry 1 delay (2)..3`, including unary `+(2)` delays, and inside
a nested `waitfor` when the closing parenthesis ends both the recovery value
and the left range operand. This boundary requirement composes with precedence
requirements: either can require retaining parentheses. For example, in
`f() on error return waitfor value 1 on error retry 1 delay (2)..3`, the delay's
closing parenthesis keeps the range outside the enclosing recovery action even
though `2` needs no precedence grouping. The closing token must remain the end
of every rule along the ancestor walk to the left range operand. A later token,
including a `timeout` or `backoff` clause, supplies its own boundary, so otherwise
redundant grouping in the `waitfor` value or retry delay can still simplify.
Scalar expressions without an outer range and right range operands keep their
ordinary simplification. Boundary preservation applies whether or not the
recovery action executes; formatting never compiles or executes the program.

When a retained parenthesized comment requires a line break, reject enclosing
single-line layouts so the next token stays outside a line comment and
multiline block comments keep their lines.

Quote style is a preference subject to preserving exact compiled string bytes.
Preserve ordinary literal bodies verbatim: the compiler decodes `\n` and `\t`,
but retains other backslash pairs and doubled delimiters. Change only the outer
delimiters when the body contains no preferred quote and has no unpaired trailing
backslash; otherwise retain the original token. Handle Unicode delimiter widths
without splitting UTF-8. In particular, retain the accepted acute-delimited
trailing-backslash spelling because the compiler includes its closing acute
accent in the value. This is an existing language behavior, not an escaping rule
for the formatter to repair.

Emit multiline literal contents through the raw-text printer so embedded
newlines survive without added indentation, and hard newlines reject enclosing
single-line layouts. Single-line literals use the ordinary writer, which also
preserves their control characters. Keep template chunks distinct from ordinary
literals: their escape decoding differs, and their spelling stays unchanged.
Ordinary literals inside template interpolation expressions follow the
ordinary-literal rules.

Formatter source slicing converts half-open rune boundaries to bytes through one
mapping per call; inclusive token stops become exclusive ends before conversion.
Formatting does not resolve host functions or execute programs. Recovered panics
return structured `diagnostics.UnexpectedError` diagnostics, while ordinary
writer errors retain their identity. Either failure may leave partial writer
output, which callers must discard as a formatted program. The formatter remains
reusable after failures. Service-specific error redaction and editor UTF-16
conversion belong to adapters, outside the native formatter.

Low-level textual program representations belong in `pkg/asm`. They follow the
bytecode model and debugger metadata rather than defining independent opcode or
source semantics.

## Compiler lowering and optimization

### Shared source validation

`Compile` and `Analyze` use the same lexer, parser, diagnostics handler, and
frontend. After a successful parse, the frontend resolves declarations, bindings,
and captures and validates expressions through the same lowering code. A source
error produces the same ordered diagnostics with the same source ranges in
both operations. Standalone expressions, unused functions, and unselected
branches are subject to the same binding and validation rules. Runtime faults
such as division by zero remain execution errors.

The UDF catalog retains every source declaration. Its lexical call graph
determines both the captures a call needs and the executable function set at
`Basic` and `Full`. A nested declaration alone creates no capture requirement
for its parent. Captured binding storage is determined across the whole source
before executable reachability is applied. Omitted bodies use the normal
frontend with isolated temporary tables and instruction positions. Their code
and environment requirements stay out of the resulting program.

Constant `MATCH` folding retains the selected arm's executable behavior.
Skipped expressions that can contain diagnostics use the same arm lowerer with
independent copies of the enclosing binding and type state. Direct host calls
and parameter loads in skipped arms stay out of VM warmup. Result merging uses
validated scalar literals, so each binding and member expression is checked at
its source occurrence.

When deciding whether `+` concatenates strings, lowering caches operator
types on the current `FunctionContext`. An entry is valid only at the
symbol-table revision that produced it. Declarations, scope changes, row
replacement and projection restoration advance that revision. Retype an
existing binding through `SymbolTable.SetBindingType` so assignments also
invalidate earlier results. A fork starts with an empty cache and leaves
the parent's entries intact. Cached facts hold only a type and a revision,
so they cannot keep copied symbol tables alive.

Semantic recording observes frontend decisions and supplies Analyze's tokens,
symbols, scopes, references, and expression facts. Analyze returns that partial
snapshot alongside source errors. Compile alone constructs an executable
program and runs the optimizer. Compile can also return cancellation or
backend failures, including control-flow graph and optimization pass errors.

### Instruction positions

Some clauses insert setup at a loop's start after its body has been lowered.
Examples are `SORT` and `COLLECT` in a nested loop that writes into its
parent's result, and projected or unfused grouped aggregation in any loop. An
instruction position recorded during lowering therefore stays valid only if
the emitter tracks it. The emitter records every jump and match-fail reference
to a label, including a backward reference to a label already marked.

At the insertion position, the label passed to the emitter follows the
original instruction so later insertions and patches still find it. Use a
separate label for branches entering the loop. Other labels at that position
stay on the first setup instruction so every entry runs the setup, including
a repeated `WAITFOR` poll. Labels strictly after the insertion move with their
instructions, and the emitter retargets their references.

Catch regions record emitter anchors. An anchor moves when an instruction
is inserted before its boundary. An insertion exactly at the boundary stays
after it, inside a region that starts there. Catch entries resolve when the
program is built, in the order the regions were recorded. Debug points take
the pc of the source point that carries their ID.

### Grouping scope

A `COLLECT` clause reads the current row for grouping keys, aggregate arguments,
and group projections (including `KEEP`). The end of the complete clause
closes that row scope. The next statement sees the grouping keys, aggregates,
projection or counter, and enclosing lexical bindings. Each additional
`COLLECT` repeats this transition. Output names must be distinct and cannot
reuse a declaration from the incoming row scope. A later `LET` can reuse an
expired name. A shadowed enclosing name becomes visible again, including when
it is an enclosing function capture.

The original compiler finalized the input iterator and reused its registers
for the grouped iterator while keeping the input names in the loop's symbol
table. A reference to the old iterator could therefore read a group of values.
The correction is to finish row expressions first, replace the current
lexical scope with a sibling, and bind the group results there. The same
boundary applies to capture discovery, forward diagnostics, name collisions,
source visibility, and debugger stops. The grouped iterator preserves the
input iterable's register for any enclosing binding.

An evaluated grouping key stays live until the last collector operation that
consumes it. A custom `INTO` supplies its expression operand directly. Default
and `KEEP` projections build an object in a separate register so construction
preserves both the key and the input-row bindings. The collector write reads
both operands, so optimizer liveness keeps distinct values in separate
registers through insertion. Key and projection can still refer to the same
runtime value.

`SORT` restores enclosing mutable bindings from each sorted row. A nearer
declaration can shadow a snapshot by name while function calls still resolve
it by declaration ID. The sorter stores hidden mutable values in private cells
so the executing frame retains ownership of native resources. Each sort
initializes its own bindings before it reads the first sorted row and reuses
their storage during restoration. `COLLECT` carries those bindings
into the grouped scope. Reads there see the last restored row's value and any
writes made to it, even if a later `FILTER` skipped that row. If there were no
sorted rows, reads use the value at the end of the sort's input phase. Writes
to those snapshots stay within the `FOR`, and default `INTO` projections only
include declarations from the incoming row scope.

### Optimization policy

Lowering produces correct executable behavior without optional tail-call
elimination: UDF calls evaluate their arguments, call the function, and return
its result through the ordinary expression path. The optimization pipeline owns
tail-call eligibility and rewriting. Debug compilation centrally selects the
effective `None` policy, independently of compiler option ordering.

`None` skips optimizer passes. `Basic` runs tail-call elimination, constant
propagation, liveness analysis, and peephole optimization. `Full` is the default
and adds register coalescing between liveness analysis and peephole optimization.
Tail-call elimination runs first so it can inspect ordinary call operands before
register rewrites; the pipeline rebuilds the CFG after modification, and later
analyses see the transformed terminators.

The pass recognizes adjacent UDF call-and-return instructions returning the
call's result unchanged within one function and basic block. A local binding
returned immediately is also eligible when it lowers to this same pair. Protected
calls, catch-covered instructions, shared return targets, result transformations, and
intervening work are excluded. Arguments that may alias cells created by the
caller are also excluded: frame replacement deletes those cells. Borrowed cells
owned by an outer frame may be forwarded. Cell provenance is conservatively
propagated through moves using bytecode, without parser contexts or lowering
eligibility flags.

Rewriting changes only `OpCall` to `OpTailCall`, retaining the return instruction
and every instruction position. Existing operands and metadata stay intact; no
instruction compaction or argument/capture lowering is duplicated in the pass.
Broader tail-position analysis, including `MATCH` branches and result-copy
chains, is outside this pass's contract.

Tail-call elimination is an optional optimization, not an FQL guarantee of
constant-space recursion. Unoptimized and debug calls retain caller frames;
recursive execution in those modes uses stack space proportional to call depth.

### Constant propagation

Each pass invocation sizes a sparse 16-way radix tree from the largest
register defined in the CFG. Sizing and updates use the same instruction
definitions, including writes outside operand zero. A maximum register
of 16 needs two digits and admits indices 0 through 255. Negative and
out-of-capacity indices read as unknown. Writes and deletions there
leave the tree untouched.

Only the working table can edit nodes in place. Call `clone` before
copying a writable table by value. Cloning and intersection revoke the
input owners, so later writes copy only the affected path. Block inputs
and outputs are snapshots. Removing a fact clears its value or detaches
the empty subtree.

A join keeps the first predecessor's value when every predecessor knows
the register and agrees under `constEqual`. A known `None` differs from
an absent entry. Even a single predecessor must compare with itself.
Shared subtrees can bypass comparisons only when all their values equal
themselves. See the [COMP.4 checks](../engineering/comp-4/README.md).

## Stability and compatibility

The pipeline, parser-generation workflow, and root embedding lifecycle are
stable architectural boundaries. Optimizer internals, diagnostics plumbing, VM
state, cleanup, encoding/materialization, and debugger integration are
implementation-sensitive and should be verified in current code before being
changed.

The [public API and compatibility policy](../engineering/principles.md#public-api-and-compatibility)
identifies API-sensitive surfaces and the rules for changing them. `pkg/bytecode`
artifacts also carry explicit versions and validation. Optimization work follows
the shared [correctness principles](../engineering/principles.md#correctness-before-optimization).

## Related guides

* [Runtime and lifecycle](runtime.md)
* [Codec I/O](codecs.md)
* [Debugger architecture](debugger.md)
* [Modules, SDK, and standard library](modules.md)
* [Development workflow](../engineering/workflow.md)
* [Release automation](../release/process.md)
