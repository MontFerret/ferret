# Parser diagnostics review for the Ferret v2 beta

## Release assessment

**Hold the interactive-diagnostics beta gate.** Core rejects both reported programs and compiles both after adding the closing brace. The defect is in how Core explains the rejection. The small object points at a property colon and asks for a ternary operand. The larger object prints the expression from its opening brace through its final value. Both outcomes reach the native compiler, analysis API, formatter error path, and Universal API.

**The missing-brace behavior predates alpha.62.** The small example already gave the ternary advice on alpha.1. The full example gave the raw message on alpha.45, where its exact repaired spelling compiles. Across 63 shared fixtures, alpha.57, alpha.62 and the reviewed checkout produced identical published compiler diagnostics. Four array cases improved between alpha.56 and alpha.57. These are sample comparisons, with detailed historical controls below.

Of 115 named cases, 100 produced diagnostics and 31 exposed a raw fallback. The corpus deliberately emphasizes incomplete input, so these counts describe the audit rather than the frequency in user programs.

**Three conditions should gate beta for this subsystem.**

1. An ordinary missing object closer should yield a correct insertion point. A later token or another statement should never supply a confident, unrelated repair for the first error.
2. Common editing prefixes should get concise Core diagnostics. Excerpt construction and output must have bounded cost for long prediction failures. A 9,168-byte open object produced a 9,208-byte message and allocated 39.4 MB per compilation. ANTLR built most of that allocation before Ferret received the callback.
3. Malformed input in a library call should return through the diagnostic channel. A dangling escape in a template wrote three unsolicited lexer errors to stderr during **one** native compile in addition to the returned diagnostic.

The existing parser, shared frontend, annotated diagnostics and byte-coordinate contract can support these changes. A general recovery rewrite, editor-specific parser, public fix-it API, and exhaustively polished wording for every rare construct can wait. The [implementation priorities](#implementation-priorities) distinguish the minimum beta work from longer-term improvements.

**Reading the report.** [Error lifecycle](#architecture-and-ownership) · [Release comparison](#release-evidence) · [Findings](#findings-and-implementation-priorities) · [Behavioral audit](#behavioral-audit-by-input) · [Benchmarks](#performance-and-robustness) · [Follow-up tasks](#implementation-priorities)

## Architecture and ownership

| Stage | What actually happens |
| --- | --- |
| Lex and buffer | `parser.New` wraps the input in a case-changing character stream. Lookahead folds case and token text retains its spelling. The generated lexer handles template modes and brace depth. Hidden trivia stays in the common stream, while the parser consumes the default channel. The default-mode catch-all turns many unknown characters into parser-visible tokens. Ferret's listener management methods operate on the parser alone. A lexer-mode failure can still use ANTLR's console listener. [Parser construction](../../../pkg/parser/parser.go) · [Lexer grammar](../../../pkg/parser/antlr/FqlLexer.g4) |
| Recognize and recover | The generated parser builds a program tree and uses ANTLR Go v4.13.1's default error strategy. Failed prediction, input mismatch and failed semantic predicate have distinct exception types. Inline deletion/insertion can notify the listener with a nil exception. Failed-prediction text is assembled from a token interval, including hidden whitespace, and escaped before notification. Full-context and context-sensitivity callbacks are ignored. Ambiguity handling suppresses named rule contexts and some coalesce conflicts. Remaining ambiguities can become syntax notifications through the embedded ANTLR diagnostic listener. [Grammar](../../../pkg/parser/antlr/FqlParser.g4) · [Listener](../../../pkg/parser/diagnostics/error_listener.go) · [Pinned runtime](../../../go.mod) |
| Capture evidence | Compile and Analyze use the same frontend. It installs a tracking token stream with capacity 64, removes default **parser** listeners, adds the Ferret listener, then calls the cached `Program()`. Tracking observes `Consume`, including prediction, and does not rewind history on `Seek`. The callback clones this chain and adds the actual offending token as a successor when different. The node handed to most matchers is the last observed token. That token, the callback offender and the parser's current token can occupy three different positions. [Frontend](../../../pkg/compiler/frontend_driver.go) · [Tracking stream](../../../pkg/parser/diagnostics/tracking_token_stream.go) · [History](../../../pkg/parser/diagnostics/token_history.go) |
| Classify and construct | `SyntaxError` receives line, column, message and exception. It uses the line for suppression and the token for the span. It seeds a native `SyntaxError` with the raw ANTLR message and a generic hint. Nineteen ordered matchers may rewrite that diagnostic. The first success ends classification. Most classify English text and test token neighbors. Query handling can inspect the stream. The literal hook first consults an array analyzer using the rule context and original buffered tokens. There is no shared extraction of typed expected tokens in the production matcher chain. The exported `AnalyzeSyntaxError` helper used by unit tests lacks the production stream and array hook. [Listener, lines 92–162](../../../pkg/parser/diagnostics/error_listener.go) · [Matcher order](../../../pkg/parser/diagnostics/error_analyzer.go) · [Message helpers](../../../pkg/parser/diagnostics/helpers.go) |
| Aggregate | The handler supplies source identity, tracks annotated lines and accumulates issues in encounter order. The listener filters a callback on its reported line, while the handler records the line of its final annotation. A few diagnoses stop all later syntax callbacks. That choice partly depends on message strings. At ten stored errors the handler immediately appends a source-less `SemanticError` summary, even if there is no eleventh callback. One issue unwraps directly, several produce a diagnostic set. [Handler](../../../pkg/parser/diagnostics/handler.go) · [Cascade policy](../../../pkg/parser/diagnostics/cascade_diagnostic.go) · [Collection](../../../pkg/diagnostics/diagnostics.go) |
| Publish | A parser diagnostic prevents semantic visiting and bytecode generation. On a syntactically accepted tree the compiler can still issue syntax diagnostics for deliberately partial grammar productions. Compile converts handler-owned rune offsets to half-open UTF-8 byte spans on exit. Analyze clones and converts diagnostics for its partial snapshot and retains lexical tokens. The formatter uses its own parse and conversion, followed by its formatting visitor. Engine compilation exposes the compiler error, the root façade offers human rendering, and UAPI traverses native errors into portable annotations. [Compiler](../../../pkg/compiler/compiler.go) · [Analysis construction](../../../pkg/compiler/analysis_build.go) · [Formatter](../../../pkg/formatter/formatter.go) · [Universal projection](../../../uapi/diagnostic.go) |

### Strengths worth retaining

- The grammar owns language acceptance. The compiler and editor analysis share tokenization, parsing and classification. Diagnostics remain attached to the original source through aggregation and rendering. An independent consumer can preserve a zero-width edit point.
- The array analyzer already handles a prediction failure before a literal rule is entered. It checks for an array opener in a suitable context, caches by opening token index, and uses a bounded, independent cursor over the original tokens to run the generated entry rule. It also verifies deliberately incomplete recovery tails. It provides both a design precedent for objects and negative controls for indexes, bindings and unfinished inner expressions. [Array analysis](../../../pkg/parser/diagnostics/syntax_analysis.go) · [Entry validation](../../../pkg/parser/diagnostics/rule_validation.go)
- Several handlers give precise advice in ordinary use. Examples include the array separator, an invalid query dialect, a missing MATCH separator and a missing assignment value. Native and portable ranges carry these results intact. A targeted change can be tested through the same public entry points that an editor uses.
- Recovery and lowering have a meaningful boundary. For `return FAIL() on error return`, the grammar accepts a partial recovery action. The compiler issues a specific syntax diagnostic, while the formatter accepts the syntax. This accounts for zero ANTLR callbacks on some invalid programs. [Recovery grammar](../../../pkg/parser/antlr/FqlParser.g4) · [Compiler validation](../../../pkg/compiler/internal/recovery_compiler_plan.go)

## The missing-brace reproduction

These are the exact sources used, with no final newline. The repaired controls append one `}` immediately after the final digit. The single declaration in B resolves the collection. Native compilation required no host-function stubs, and the investigation did not execute the programs.

**A. Populated object**

```fql
return {
    name: "Ferret",
    version: 2
```

**B. Object returned by a loop**

```fql
let products = []
return for product in products
    return {
        brand: product[~? css`.product-brand`].textContent,
        title: product[~? css`.product-title`].textContent,
        price: to_float(replace(product[~? css`.product-price`].textContent, '$', '')) on error return 0
```

| Observation | A | B |
| --- | --- | --- |
| Raw events | One `*antlr.NoViableAltException` | One `*antlr.NoViableAltException` |
| Callback / parser cursor | EOF token 16, ANTLR line 3, column 14 (zero-based column). Cursor at token 2, `{`. | EOF token 93, line 6, column 104. Cursor at token 22, `{`. |
| Innermost invocation stack | `expressionAtom → predicate → expression → returnValue → returnExpression → bodyExpression → body → program` | Same inner path through `returnExpression`, then `forExpressionReturn → forExpression → returnValue → returnExpression → bodyExpression → body → program` |
| End of consumed history, oldest to newest in this excerpt | `version : 2` | `) ) on error return 0` |
| Winning matcher | `matchCommonErrors`. The token before `2` is `:`. Its ternary branch never establishes a ternary expression. | All 19 declined. The previous token is `return`. The short object-opening pattern cannot see the opener in this position. |
| Published result | `Expected expression after ':' in ternary operator`. Hint asks for a ternary operand. The caret is immediately after the property colon, at byte `[41,41)`, line 3, column 13. The missing brace belongs at `[43,43)`. | `Syntax error: no viable alternative at input` followed by the quoted object and escaped newlines. The complete message is 276 bytes. The hint is `Check your syntax. Did you forget to write something?`. The primary span is correctly at EOF, `[286,286)`, line 6, column 105, with an empty label. |

In both traces the runtime's expected set at the callback is a broad expression-start set, including identifiers, literals, `{`, and language keywords. It does not single out `}`. Prediction failed in `expressionAtom` before creating an `objectLiteral` context. The source, expression opener, buffered tokens and EOF offender are still available. They establish a candidate object. Establishing a missing closer additionally requires checking that the last entry is complete and that there is no earlier separator, operand or inner-delimiter error. The two repaired controls and the negative rows in the audit demonstrate that distinction.

A side-by-side listener captured ANTLR's original event without changing recovery. A separate Go overlay logged the winning matcher index. Its captured diagnostic and trace records agreed with the uninstrumented probe on all 115 named cases. For A and B, `Compile`, `Analyze`, native human rendering and portable projection all expose the same underlying diagnosis. The grammar's ambiguity between expression alternatives explains where ANTLR reports the error. Core's classification and default wording explain the user-visible defect. [Object matcher](../../../pkg/parser/diagnostics/match_error_literals.go) · [Ternary branch around line 132](../../../pkg/parser/diagnostics/match_error_common.go)

### Release evidence

| Release / revision | A | B and its repaired control |
| --- | --- | --- |
| alpha.1, `337d0757` | Ternary advice, repaired input compiles | Both fail at the loop. Removing the outer `return` also fails on the selector in this release. |
| alpha.44, `8300ff77` | Same | Both fail at the loop. Using the earlier top-level `for` spelling gives the raw object fallback, and its repaired control compiles. |
| alpha.45, `34d35d90`, and alpha.46, `63ba629f` | Same | The supplied spelling now compiles when closed. Both releases give the raw fallback when open. |
| alpha.56, `6cea8d88`, and alpha.57, `77e403e6` | Same | Raw fallback. Both controls pass on both tags. |
| Reported alpha.62, `3dcc1849`, and checkout `a4a2bf09` | Same | Raw fallback. Both controls pass. |

Each comparison used a scratch archive of the local revision and its declared module versions. Earlier releases used their contemporary compiler constructor and source type. The object/colon neighbor checks are visible in pre-alpha history (`56acc48b`, `b811f17f`). The grammar change at `70a7f0e3` helps explain the spelling boundary at alpha.45. The array work at `3d0497b7` sits between alpha.56 and alpha.57. In the 63-case historical comparison it improved four diagnostics for `[1, 2`, `[1 2]`, `[1)` and `[...`. The object defect is a longstanding coverage and classification gap. The investigation found no earlier supported release producing a correct diagnosis for either reported input.

## Findings and implementation priorities

Severity reflects the effect on users of this subsystem. “Block” is a proposed beta decision, independent of historical regression status. Scope and risk estimates apply to follow-up engineering work. Source changes described here are recommendations.

| Finding | Evidence, cause and impact | Disposition and likely scope |
| --- | --- | --- |
| High · correctness and developer experience · incorrect construct | A, B, a bare `return {`, adjacent object entries and a closed selector template missing its outer `]` receive contradictory repairs. The object matcher looks for an adjacent opener, the common matcher treats a preceding colon as ternary, and the quote matcher inspects the last whitespace-delimited fragment of an ANTLR excerpt. A balanced group can also be called unclosed. Users can add a second error by following these hints. [Literal rules](../../../pkg/parser/diagnostics/match_error_literals.go) · [Common rules](../../../pkg/parser/diagnostics/match_error_common.go) | **Block** on the reported objects, false construct claims in the representative delimiter cases, and their negative controls. Medium scope and risk where grammar alternatives overlap. |
| High · presentation and performance · unbounded prediction text | The complex trace and the allocation profile below identify the same operation. ANTLR concatenates consumed token text through the offender, then Ferret embeds that string in a default diagnostic. Other fallbacks expose generated token names or even a Go predicate. Truncating a rendered snippet would leave both the structured message and the main allocation intact. [Fallback construction](../../../pkg/parser/diagnostics/error_listener.go) · [Loop predicates](../../../pkg/parser/antlr/FqlParser.g4) | **Block** on bounded source extraction for prediction errors and a concise, useful fallback through Core. Medium scope, elevated compatibility risk for matchers that currently mine that text. |
| High · correctness and recovery · later error claims the first callback | `LET a =\nRETURN 1 ??` publishes only the later operator. The first callback concerns `RETURN 1` while recovering the assignment. The first matcher searches the entire file for a trailing coalesce, pins this error to line 2 and suppresses the real line-2 callback. Completing either side independently exposes the other error. [Coalesce matcher](../../../pkg/parser/diagnostics/match_error_coalesce.go) · [Line suppression](../../../pkg/parser/diagnostics/error_listener.go) | **Block** on eliminating this demonstrated cross-statement misattribution. Local matcher and regression cases, small-to-medium risk. Broader recovery policy can follow. |
| High · embedding and robustness · lexer writes directly to stderr | A template ending in an unpaired backslash produces three `line 1:11 token recognition error` lines in one compile. Formatting and UAPI compilation each repeat the three writes in isolation. The returned item says “Unclosed string literal” with an insertion just before the stray byte. The primary lexer and both WAITFOR helper lexers have default console listeners. The helper lexers rescan even this non-WAITFOR source. [Main lexer construction](../../../pkg/parser/parser.go) · [WAITFOR scans](../../../pkg/parser/diagnostics/match_error_waitfor.go) | **Block** for embedding. Route the primary lexical failure into the same source-aware collector, silence diagnostic-only probes, and reconcile duplicate lexical/parser reports. Small-to-medium scope and risk. |
| Medium · recovery and categorization · independent errors disappear or spurious ones survive | Three same-line callbacks reduce to one item. A function-header error can globally silence callbacks on subsequent statements. Conversely, deleting a single `[` in a declaration can also blame the following valid `RETURN FOR`. At precisely ten real diagnostics the summary is already present and classified as semantic, affecting downstream phase and source. Exact controls are in the matrix. [Stop rules](../../../pkg/parser/diagnostics/cascade_diagnostic.go) · [Error cap](../../../pkg/parser/diagnostics/handler.go) | Defer general recovery tuning. Use demonstrated pairs to distinguish local cascades from independent statements. Medium risk to existing single-diagnostic contracts. |
| Medium · rendering correctness · a correct byte anchor can display under the next character | For `return ['é'   // 😀\r\n`, Core returns byte `[12,12)`, exactly after the quote, and the native header correctly says 1:13. The caret follows **12** displayed characters, while the prefix has **11** single-cell characters. The bytes-to-column calculation in the snippet builder is passed as a rune count. The existing Unicode-at-EOF render test reaches the end of the line, masking the difference. [Caret construction](../../../pkg/source/snippet.go) · [Visual offset](../../../pkg/source/helpers.go) · [Render tests](../../../pkg/diagnostics/render_test.go) | Fix in the human renderer. The editor adapter can use the correct span today, so this can follow the Core beta gate. Small scope, low risk with Unicode, tab and EOF tests. |
| Medium · maintenance and coverage · grammar drift changes which rules win | The ordered classifier mixes English substrings, regexes, generated rule names, text windows, full-source re-lexing and context-sensitive entry validation. Some helpers re-lex original text without the main case-folding stream, others ASCII-uppercase the source. The ambiguity suppression list is keyed by generated rule names. Grammar acceptance tests can all pass while a prefix reaches a different matcher. Twenty-six lower/upper-case pairs showed no change in normalized messages, hints or ranges. Different lexer configurations remain a concrete maintenance risk. [Dispatcher](../../../pkg/parser/diagnostics/error_analyzer.go) · [Re-lexer](../../../pkg/parser/diagnostics/match_error_match.go) · [Ambiguity filtering](../../../pkg/parser/diagnostics/error_listener.go) | Protect the paths touched by beta fixes with public fixtures. Defer wholesale matcher migration. Incremental scope and moderate risk around precedence. |
| Low · technical debt · token history exposes a broken traversal | `TokenHistory.Iterate` previously started at the oldest retained node and followed `prev`, so a populated history yielded at most one token. It now walks retained tokens oldest-first through `next`, stopping when the callback returns false. Repository search found no production caller. [History implementation](../../../pkg/parser/diagnostics/token_history.go) · [Contract tests](../../../pkg/parser/diagnostics/token_history_test.go) | Resolved. |

### Diagnostic contract and interactive behavior

| Consumer or property | Available contract and observed behavior |
| --- | --- |
| Native API | `Diagnostic` exposes kind, message, hint, note, cause, source and labeled primary/secondary spans. A single error's `Error()` is its message. A set's `Error()` is a count. Consumers can traverse the typed set or error tree to recover ordered entries. The source identifies the input and kind identifies the broad category. An individual syntax condition has no stable public identifier. [Native type](../../../pkg/diagnostics/diagnostic.go) · [Native collection](../../../pkg/diagnostics/diagnostics.go) |
| Coordinates and human presentation | Internal ANTLR character offsets use inclusive token stops. Ferret makes them exclusive, converts to UTF-8 bytes once at publication and preserves zero width. Native locations use one-based line and byte column. `Source.PositionAt` intentionally associates a zero-width span exactly at the start of a later line with the preceding line end. For three spaces plus LF, the native range is `[4,4)` and location 1:4. An adapter mapping that byte offset directly sees line 2, column 1 in one-based terms. The shared formatter can render an EOF caret, secondary labels, hints and notes. The interior-line Unicode defect above is downstream of classification. [Coordinate policy](overview.md#diagnostics-and-formatting) · [Source locations](../../../pkg/source/source.go) · [Rendering](../../../pkg/diagnostics/render.go) |
| Analysis during edits | All 115 named cases and 727 generated edits yielded matching Compile/Analyze diagnostic content and order across two calls to each API. A syntax error returns a partial analysis snapshot with syntax tokens. In `LET x =\nLET y = 2\nRETURN y`, it contained nine tokens and zero symbols, including no symbol for the valid declaration. The frontend deliberately avoids semantic visits after a parser error. Batch compilation benefits from avoiding invalid lowering. An editor can still color tokens, but semantic assistance can disappear for an otherwise intact part of the file. [Analysis tests](../../../pkg/compiler/analysis_test.go) · [Shared frontend](../../../pkg/compiler/frontend_driver.go) |
| Universal API and serialization | UAPI walks linear and joined error trees, preserves order and each diagnostic's own source, deduplicates repeated native pointers, and makes the portable set discoverable through `errors.As`. The original cause remains reachable in Go. Portable diagnostics carry kind, source, message, hint, note and annotations with primary flag, label, byte span and location. In the actual JSON for A, native `spans[0].Span` is `{"start":41,"end":41}` and portable `annotations[0].range` carries line 3, column 13 and the same span. Native source JSON uses `text`, portable uses `content`. Serialization consumers should select a representation explicitly. [Projection](../../../uapi/diagnostic.go) · [Wrapped error](../../../uapi/diagnostic_error.go) · [Projection tests](../../../uapi/diagnostic_test.go) |
| CLI | The inspected CLI renders typed native or portable diagnostics, including joined errors. It can display notes, hints and related annotations without parsing English. Its presentation deduplication uses a composite key. A public per-condition code is unnecessary for this use. Local checkout `9bf903c`, `internal/diagnostics/{diagnostics,portable_format}.go`. |
| Playground | The local runtime host branches on native kind, maps syntax to phase `parse`, propagates message and hint and picks one primary span. HTTP sets severity to error and converts bytes to zero-based UTF-16. It has an optional code field which this mapping leaves empty. Secondary locations and notes do not reach this payload. The bad object wording already exists upstream. Local checkout `36c3c49`, `internal/runtimehost/diagnostics.go` and `internal/httpapi/diagnostics.go`. |
| ferretd and IDEs | ferretd uses the analysis snapshot, maps byte spans to zero-based UTF-16, sets severity to error and code to the broad kind, joins hint/note into text and maps secondary annotations into related information. VS Code and JetBrains integrate with the language server. Ordinary publication needs no message parsing. Implementing an automatic “insert closing brace” action from the present diagnostic alone would require matching English or separately analyzing the source. That is a concrete reason to consider stable identities **if** an editor undertakes such a feature. Local ferretd `7b11ce9`, `internal/{language/diagnostics,diagnostic/ferret_conversion,source/position}.go`. Editorium `43b7d54`, VS Code language client and JetBrains LSP integration provider. |

During a call edit, `return SUM(` calls the opener extraneous, `return SUM(1` calls it mismatched, and `return SUM(1)` compiles. The same missing closer before another statement can receive the correct function-call diagnosis. During an object edit, `return {` invents a colon, `return {a` correctly offers a closing brace for a shorthand property, and `return {a:` correctly asks for its value. After a complete numeric property, the same classifier can switch to ternary advice. Repeated outputs are deterministic for each snapshot. The weak point is how accurately the explanation tracks the user's edit.

All sampled parser issues are errors. Current consumers can supply that severity at their boundary. There is sufficient representation for classification, human advice, insertion anchors and related locations in one source. The review found no display consumer needing a severity field, a cross-file related range, or a new public subtype for this repair. Cascade management already has an internal need for stable identity because it compares presentation strings. Batch and editing callers can continue to share one Core pipeline. Editor quality depends on truthful answers for incomplete source, stable localization and a bounded amount of work per request.

### Test coverage

| Layer | What the current suite detects | What escapes it |
| --- | --- | --- |
| Lexer / parser | Lexer token expectations for coalesce, query operators and ternary forms. Parse-tree and clause classification for expressions, bindings, queries, UDFs, loops and WAITFOR. | Negative fixtures such as `TestInvalidDestructuringBindingsFailParse` and rejection cases in query/returnless-loop tests only check that parsing recorded errors. They cannot detect a wrong message, wrong span or console write. [Parser tests](../../../pkg/parser/destructuring_test.go) · [Lexer assertions](../../../pkg/parser/coalesce_test.go) |
| Listener / matchers / aggregation | Ten package test files cover selected matcher decisions, extraction helpers, recovery insertion spans, array entry validation, line bookkeeping, Unicode and the threshold marker. | Synthetic message/history fixtures can bypass the live cursor and matcher order. `AnalyzeSyntaxError` helper tests do not exercise all listener inputs. An at-threshold unit test explicitly expects the extra summary. [Analyzer tests](../../../pkg/parser/diagnostics/error_analyzer_test.go) · [Handler tests](../../../pkg/parser/diagnostics/handler_test.go) |
| Compiler integration | Syntax suites span loops, literals, arrays, WAITFOR, query, DISPATCH and MATCH. Several assert messages/hints and exact renderings. Incomplete-array tests also check exact insertion spans, guard against competing errors and assert a single native result. | The named unclosed-object fixture is an empty opener before another statement. The adjacent fixture covers a missing property value. Neither covers a populated object at EOF. Six explicitly skipped specs in the syntax suites include incomplete member accesses and quote cases. Single-error specs may accept the first member of a larger set and only check populated expectation fields. [Literal fixtures](../../../test/integration/compiler/compiler_errors_syntax_literals_test.go) · [Spec matching](../../../test/spec/compile/checks.go) · [Field assertions](../../../test/spec/assert/checks.go) |
| Native rendering and projections | Tests protect insertion points, invalid spans, byte bounds, Unicode conversion, partial analysis, wrapping, diagnostic order and portable annotations. Array-specific and rendering integration tests assert against unwanted raw/cascade text in particular cases. | A structurally valid span and successful round trip faithfully transmit a wrong diagnosis. A Unicode-at-EOF caret and an ASCII interior caret both pass while the interior Unicode caret is displaced. Typed end-to-end assertions for both reported edits, stderr isolation, cross-statement attribution and bounded fallback output would fail today. [Compilation spans](../../../pkg/compiler/diagnostic_spans_test.go) · [Rendering integration](../../../test/integration/compiler/compiler_diagnostic_rendering_test.go) · [Formatter coordinates](../../../pkg/formatter/diagnostic_coordinates_test.go) |

### Performance and robustness

Measurements are native end-to-end compiler calls on Darwin/arm64, Apple M2 Max, Go 1.27.4, default optimization, warm process, source and compiler constructed before timing. Times, allocated bytes and allocation counts below are medians of three samples. Allocated bytes are cumulative allocations per operation, independent of peak resident memory. Open objects end in a complete recovery action to consistently exercise the raw-fallback path. Closed controls run lowering and optimization too.

| Number of simple properties before `tail` | Open / closed source bytes | Open / closed time | Open / closed B/op | Open / closed allocs/op | Open message bytes |
| ---: | ---: | ---: | ---: | ---: | ---: |
| 8 | 94 / 95 | 0.211 / 0.253 ms | 167,112 / 251,880 | 2,551 / 3,596 | 134 |
| 64 | 540 / 541 | 0.775 / 0.774 ms | 746,944 / 728,407 | 7,977 / 8,715 | 580 |
| 256 | 2,232 / 2,233 | 2.909 / 2.515 ms | 4,379,035 / 2,312,694 | 25,681 / 25,879 | 2,272 |
| 1,024 | 9,168 / 9,169 | 15.372 / 9.169 ms | 39,365,804 / 8,767,544 | 96,384 / 94,388 | 9,208 |

Every open object emitted one diagnostic. Every closed control compiled successfully. At the largest size the malformed case allocated 4.49× the closed case. A separate one-second allocation profile attributed **76.20% flat** to ANTLR's `CommonTokenStream.GetTextFromInterval`, which builds a string by appending each token to the growing prefix. `DefaultErrorStrategy.ReportNoViableAlternative` calls it before notifying the listener. `lexDefaultTokens` accounted for 10.75% cumulatively in the same profile. The first cost grows with both input size and token count. Bounding only the published message leaves that work in place.

The existing incomplete-array benchmark measured 0.132 ms, 107,845 B and 1,781 allocations at 16 entries, and 29.045 ms, 99,563,914 B and 206,239 allocations at 4,096 entries. Its specialized message is already short. For the existing ASCII query diagnostic, a trailing 32 KiB comment increased 0.038 ms / 19,273 B to 1.851 ms / 338,669 B. The corresponding WAITFOR EVERY pair increased 0.270 ms / 298,918 B to 3.353 ms / 1,461,050 B. Unicode versions also ran. Those figures include lexing, prediction and publication; the object profile alone provides component-level attribution.

The listener clones at most 64 history nodes per analyzed callback. In contrast, eight call sites use the full-source default-token helper, and the WAITFOR checks can decode the entire source twice per candidate. Several regex helpers compile their pattern on each invocation. A failed callback can therefore allocate for constructs absent from the query. The handler cap limits stored results, but ANTLR may keep recovering and the listener can still classify later callbacks before `Add` rejects them. Array validation reuses a parser and separate cursor, and drops the parser after failed validation. Analyze also fills the token buffer to publish editor tokens. There is no measurement here isolating regex cost, expected-set recomputation or repeated parse-tree walking as a dominant cause. Compile checks cancellation between phases; Analyze has no caller context. End-to-end keystroke latency, concurrent editing sessions and memory peaks were outside these measurements.

The bounded edit sweep generated every character prefix and every single non-whitespace character deletion from six valid ASCII seeds (the repaired versions of A and B, combined loop clauses, a function call, a template and a nested object), deduplicated to 727 inputs. Of those, 147 still compiled, 194 produced a raw syntax fallback, and other failures included intended name-resolution errors. No process panic, recovered `UnexpectedError`, out-of-bounds published span, or repeat mismatch was observed. These samples do not establish worst-case behavior. Both compiler and formatter contain panic boundaries. The compiler's recovered error uses ordinary handler admission, so code inspection identifies a risk of losing an internal error after saturation; the formatter explicitly bypasses the ordinary cap for recovered errors. This interaction was not reproduced.

### Implementation priorities

Keep ANTLR recovery and the existing native diagnostic type. Let the parser listener pass the exception family (including nil for inline recovery), original stream, offending and current tokens, active rule and source to the matchers that need them. Use generated rules to establish entry completeness where context alone is ambiguous. Keep the public byte boundary in the compiler/formatter. The table gives task dependencies and release criteria.

| Order | Dependency | Deliverable and acceptance criteria |
| --- | --- | --- |
| 1 · beta, evidence | None | Add real Compile/Analyze fixtures for A/B, their repaired controls, raw fallback shapes, lexer stderr, and independent/cascade pairs below. Check exact byte spans, ordered count, correct construct and an actionable hint. Add the object-size benchmark and one public projection per coordinate edge. Capture the current failures and baselines before changing behavior. |
| 2 · beta, object and matcher ownership | 1 | Recognize an object anchored at the actual expression/grammar opener, including when prediction stops before entering the literal. For A/B return one missing-`}` diagnostic at bytes 43/286 and accept the repaired sources. Validate completed properties, shorthand, spreads and recovery tails against the existing grammar. Preserve more specific errors for missing values, separators, unfinished inner calls/arrays and actual ternaries. A bare opener must never invent a colon. A closed selector template and closed group must never request a duplicate delimiter. Restrict coalesce matching to the failing expression; the two-line assignment/coalesce case must return both issues in order. |
| 3 · beta, fallback and extraction cost | 1, coordinate with 2 on message-dependent rules | Give inline extraneous/missing-token, mismatch, failed-predicate and failed-prediction events a bounded user-facing default. For common `FILTER`/`SORT`/`LIMIT`, call and operand prefixes, name the expected clause argument or expression where context supports it. Verify primary ranges and omit raw predicates, vocabulary dumps and full-source echoes. Use the existing token-stream boundary or an equivalent reporting hook to avoid constructing the unbounded interval before the callback. Preserve recovery and golden specialized diagnostics. Benchmark 8–1,024 properties and arrays. Require bounded message length independent of size and removal of the growing-prefix allocation hotspot in the profile. |
| 4 · beta, lexical channel | 1, can proceed independently | Give the main lexer an owned listener. Suppress console output from auxiliary lexers and avoid reporting the same lexical failure again through parsing. Prove that compile, analyze, format and UAPI write zero stderr on the dangling escape, return a local structured error and continue accepting completed strings and templates. |
| 5 · after beta gate, recovery and rendering | 1, build on 2–4 where the same callbacks are involved | Preserve independent same-line and later-statement errors without resurrecting derivative failures. Test both a one-edit cascade and two separately repairable errors. Review the ten-item marker and source/kind mapping at exactly ten and at overflow. Fix the byte-to-visual-caret conversion with an interior single-cell Unicode example, tab and EOF controls. The caret fix can ship independently. |
| 6 · deferred maintenance | Use measurements from 3 | Replace repeated helper lexing on demonstrated hot paths with shared buffered tokens, preserving case and hidden trivia. Migrate fragile text/ordering dependencies as affected constructs change and test case-folded pairs. Track the unused iterator separately. Consider condition codes or richer partial semantics only with a consumer and a tested use case. |

A one-line brace heuristic would help one token arrangement and leave both the false ternary and expensive default path available. A dedicated replacement parser would duplicate the grammar and disrupt working diagnostics, aggregation and projections. The evidence supports targeted producer fixes and a small shared change to how existing matchers receive recognition facts. It does not establish a need for a grammar change, an IDE-only pathway, or a public API migration.

## Behavioral audit by input

Each row records an actual native compiler result. Ranges use one-based native line and byte column followed by the zero-based half-open byte span and its label. All annotations here are primary. A pair of identical offsets is a valid insertion point. In source cells, `\n` and `\r` represent LF and CR, and `\\` represents one literal backslash. Sources have no implicit trailing newline. The default hint on every raw `Syntax error:` row was `Check your syntax. Did you forget to write something?`. All other hints and notes appear with the message. Repeated ANTLR expected-token sets are transcribed once after the tables.

**Good** means the result identifies a reasonable next edit at the right place. **Partial** marks useful information with a concrete omission or localization issue. **Poor** marks an incorrect repair, misleading location, or raw implementation wording that obscures the next edit. These judgments concern editor use. The final parenthetical gives the handling path. “Literal hook” covers the buffered array analyzer followed by the general literal matcher. “Common” refers to `matchCommonErrors`.

### Delimiters, literals and incremental edits

| Source | Actual diagnostic and primary location | Assessment and expected behavior |
| --- | --- | --- |
| Example A | `Expected expression after ':' in ternary operator`<br>`3:13 [41,41) missing expression`<br>Hint `Provide an expression after the colon to complete the ternary operation.` | **Poor.** Close the completed object at EOF. (common) |
| Example B | ``Syntax error: no viable alternative at input '{\n        brand: product[~? css`.product-brand`].textContent,\n        title: product[~? css`.product-title`].textContent,\n        price: to_float(replace(product[~? css`.product-price`].textContent, '$', '')) on error return 0'``<br>`6:105 [286,286)` (empty label) | **Poor.** Identify the missing outer brace and retain the EOF anchor. (raw fallback) |
| `return {` | `Expected property name before ':'`<br>`1:9 [8,8) missing property name`<br>Hint `Object properties must have a name before the colon, e.g. { property: 123 }.` | **Poor.** An empty object can close immediately. No colon has been typed. (literal hook) |
| `return {a` | `Unclosed object literal`<br>`1:10 [9,9) missing '}'`<br>Hint `Add a closing '}' to complete the object.` | **Good.** The property may be shorthand and a closer is a valid next token. (literal hook) |
| `return {a:` | `Expected value after object property name`<br>`1:11 [10,10) missing value`<br>Hint `Provide a value for the property, e.g. { a: 123 }.` | **Good.** A property with a colon needs a value. (literal hook) |
| `return {a: {b: 2` | `Expected expression after ':' in ternary operator`<br>`1:15 [14,14) missing expression`<br>Hint `Provide an expression after the colon to complete the ternary operation.` | **Poor.** Identify the innermost completed object and its missing closer. (common) |
| `return {a: {b:` | `Expected value after object property name`<br>`1:15 [14,14) missing value`<br>Hint `Provide a value for the property, e.g. { b: 123 }.` | **Good.** Finish the inner property before the outer one. (literal hook) |
| `return {a: [1, 2` | `Expected expression after ','`<br>`1:15 [14,14) missing value`<br>Hint `Did you forget to provide a value?` | **Poor.** The second array entry already exists. Identify the open inner array. (common) |
| `return {a: [1 +` | `Syntax error: no viable alternative at input '{a: [1 +'`<br>`1:16 [15,15)` | **Poor.** Identify the unfinished operand inside the nested array. (raw fallback) |
| `return [1, 2` | `Unclosed array literal`<br>`1:13 [12,12) expected ']'`<br>Hint `Add ']' to close the array.` | **Good.** Close the array after the second item. (literal hook) |
| `return [1 2]` | `Expected ',' between array items`<br>`1:10 [9,9) missing comma`<br>Hint `Separate array items with commas, e.g. [1, 2, 3].` | **Good.** Insert the comma after the first item. (literal hook) |
| `return {a: 1 b: 2}` | `Expected expression after ':' in ternary operator`<br>`1:11 [10,10) missing expression`<br>Hint `Provide an expression after the colon to complete the ternary operation.` | **Poor.** Put a separator between the two properties. (common) |
| `return [1)` | `Unexpected closing delimiter ')'`<br>`1:10 [9,10) unexpected closing delimiter`<br>Hint `Check that opening and closing delimiters match.` | **Good.** Highlight the mismatched parenthesis. (literal hook) |
| `return {a: 1]` | `Expected expression after ':' in ternary operator`<br>`1:11 [10,10) missing expression`<br>Hint `Provide an expression after the colon to complete the ternary operation.` | **Poor.** Identify the wrong closer and match it to the object. (common) |
| `return 1 ]` | `Syntax error: extraneous input ']' expecting <EOF>`<br>`1:10 [9,10)` | **Partial.** The stray bracket is localized. Describe the unmatched closer in FQL terms. (raw fallback) |
| `return (1 + 2` | `Unclosed parenthesized expression`<br>`1:14 [13,13) missing ')'`<br>Hint `Add a closing ')' to complete the expression.` | **Good.** Insert a closing parenthesis at EOF. (common) |
| `return (` | `Unclosed parenthesized expression`<br>`1:9 [8,8) missing ')'`<br>Hint `Add a closing ')' to complete the expression.` | **Good.** Identifies the open group. The user may also need to supply its expression. (common) |
| `return SUM(` | `Syntax error: extraneous input '(' expecting <EOF>`<br>`1:11 [10,11)` | **Poor.** The call opener is intentional. Allow an argument or a closing parenthesis. (raw fallback) |
| `return SUM(1` | `Syntax error: mismatched input '(' expecting <EOF>`<br>`1:11 [10,11)` | **Poor.** Point after the argument and close the call. (raw fallback) |
| `return SUM(1,` | `Syntax error: no viable alternative at input 'SUM(1,'`<br>`1:14 [13,13)` | **Poor.** The grammar permits a trailing comma. Request another argument or a closing parenthesis. (raw fallback) |
| `LET x = SUM(1\nRETURN x` | `Unclosed function call`<br>`1:14 [13,13) missing ')'`<br>Hint `Add a closing ')' to complete the function call.` | **Good.** Close the call before the next statement. (common) |
| `return 'abc` | `Unclosed string literal`<br>`1:12 [11,11) missing closing "'"`<br>Hint `Add a matching "'" to close the string.` | **Good.** Close the ordinary quoted string at the line end. (literal hook) |
| ``return `abc`` | `Unclosed string literal`<br>``1:12 [11,11) missing closing '`'``<br>Hint ``Add a matching '`' to close the string.`` | **Good.** Close the template at EOF. (literal hook) |
| ``return `a${1`` | `Unclosed string literal`<br>``1:13 [12,12) missing closing '`'``<br>Hint ``Add a matching '`' to close the string.`` | **Partial.** The interpolation still needs a closing brace before the final backtick. (literal hook) |
| ``return `abc\\`` | `Unclosed string literal`<br>``1:12 [11,11) missing closing '`'``<br>Hint ``Add a matching '`' to close the string.`` | **Poor.** Diagnose the dangling template escape locally and return the error through Core. Stderr also receives three lines per compile. (literal hook) |
| `return [...` | `Expected expression after '...' in array spread`<br>`1:12 [11,11) missing expression`<br>Hint `Provide an Array expression or none after '...'.` | **Good.** Supply the spread operand. (literal hook) |
| `return {: 1}` | `Expected property name before ':'`<br>`1:9 [8,8) missing property name`<br>Hint `Object properties must have a name before the colon, e.g. { property: 123 }.` | **Good.** Here the colon really is present and lacks a property name. (literal hook) |

### Expressions, clauses and declarations

| Source | Actual diagnostic and primary location | Assessment and expected behavior |
| --- | --- | --- |
| `let` | `Expected variable name`<br>`1:4 [3,3) missing name`<br>Hint `Did you forget to provide a variable name?` | **Good.** The declaration needs a binding name. (assignment) |
| `let x =` | `Expected expression after '=' for variable 'x'`<br>`1:8 [7,7) missing value`<br>Hint `Did you forget to provide a value?` | **Good.** Supply a binding value at EOF. (assignment) |
| `return 1 +` | `Syntax error: extraneous input '+' expecting <EOF>`<br>`1:10 [9,10)` | **Poor.** The valid operator needs its right operand. (raw fallback) |
| `return 1 >` | ` Syntax error: mismatched input '<EOF>' expecting  `⟨set 1⟩<br>`1:11 [10,10)` | **Poor.** Request a comparison operand without listing the lexer vocabulary. (raw fallback) |
| `return 1 ** 2` | ` Syntax error: extraneous input '*' expecting  `⟨set 1⟩<br>`1:11 [10,11)` | **Partial.** The second asterisk is localized. Identify the invalid operator sequence concisely. (raw fallback) |
| `let o = {}\nreturn o.` | `Syntax error: extraneous input '.' expecting <EOF>`<br>`2:9 [19,20)` | **Poor.** Request a member name after the dot. (raw fallback) |
| `let a = []\nreturn a[` | `Syntax error: extraneous input '[' expecting <EOF>`<br>`2:9 [19,20)` | **Poor.** Describe an unfinished indexed access after the opener. (raw fallback) |
| `return math::` | `Syntax error: no viable alternative at input 'math::'`<br>`1:14 [13,13)` | **Poor.** Request the next namespace-qualified name. (raw fallback) |
| `return` | `Expected expression after 'return'`<br>`1:7 [6,6) missing return value`<br>Hint `Did you forget to provide a value to return?` | **Good.** The return expression needs a value. (RETURN) |
| `for x in` | ` Syntax error: mismatched input '<EOF>' expecting  `⟨set 2⟩<br>`1:9 [8,8)` | **Poor.** Request an iterable after IN. (raw fallback) |
| `for x in [1] filter` | `Syntax error: rule forExpressionBody failed predicate: {p.isForExpressionBodyStatementStart()}?`<br>`1:14 [13,19)` | **Poor.** Request the filter predicate. (raw fallback) |
| `for x in [1] sort` | `Syntax error: rule forExpressionBody failed predicate: {p.isForExpressionBodyStatementStart()}?`<br>`1:14 [13,17)` | **Poor.** Request a sort expression. (raw fallback) |
| `for x in [1] limit` | `Syntax error: rule forExpressionBody failed predicate: {p.isForExpressionBodyStatementStart()}?`<br>`1:14 [13,18)` | **Poor.** Request a limit value. (raw fallback) |
| `for x in [1] collect k =` | `Expected expression after '=' for variable 'k'`<br>`1:25 [24,24) missing value`<br>Hint `Did you forget to provide a value?` | **Partial.** The value and anchor are useful. Identify the COLLECT grouping assignment. (assignment) |
| `return waitfor event 'a' @obs` | `Expected 'IN' after event expression in WAITFOR EVENT`<br>`1:26 [25,26) missing IN`<br>Hint `Add IN <expression> after the event expression, e.g. WAITFOR EVENT "message" IN source.` | **Partial.** Correct missing IN. An insertion immediately before the source operand would be more precise. (WAITFOR) |
| ``return query `.x` in @doc using "css"`` | `Dialect after USING must be an identifier`<br>`1:33 [32,37) invalid dialect`<br>Hint `Provide a dialect identifier such as css or xpath.` | **Good.** Selects the invalid dialect literal and explains the allowed form. (query) |
| `` return @doc[~? css`.x` `` | `Unclosed string literal`<br>``1:23 [22,22) missing opening '`'``<br>Hint ``Add a matching '`' to close the string.`` | **Poor.** The template is already closed. The missing token is the selector bracket. (literal hook) |
| `return FAIL() on error return` | `Expected expression after 'RETURN' in recovery tail`<br>`1:24 [23,29)`<br>Hint `Provide a fallback expression, e.g. ON ERROR RETURN NONE.` | **Partial.** Correct action and hint. The primary range highlights RETURN instead of locating the insertion after it. (compiler recovery-tail validation) |
| `return FAIL() on error retry` | `Expected retry count after 'RETRY'`<br>`1:24 [23,28)`<br>Hint `Provide an integer retry count, e.g. ON ERROR RETRY 3.` | **Partial.** Correct missing count. An insertion after RETRY would be more precise. (compiler recovery-tail validation) |
| `func f(x => x\nreturn 1` | `Unclosed function call`<br>`1:9 [8,8) missing ')'`<br>Hint `Add a closing ')' to complete the function call.` | **Partial.** A closing parenthesis is needed, but it belongs to declaration parameters. Place it after x. (common) |
| `return dispatch 'change' in` | ` Syntax error: mismatched input '<EOF>' expecting  `⟨set 3⟩<br>`1:28 [27,27)` | **Poor.** Request the dispatch target after IN. (raw fallback) |
| `return match 1 { 1 => 2 _ => 3 }` | `Expected ',' between MATCH arms`<br>`1:24 [23,23) missing comma`<br>Hint `Separate MATCH arms with commas, e.g. 0 => 0, 1 => 1, _ => 0.` | **Good.** Localizes the missing arm separator. (MATCH separators) |
| `return 1 ??` | `Expected right-hand expression after '??'`<br>`1:10 [9,11) missing expression`<br>Hint `Provide a fallback expression, e.g. value ?? fallback.` | **Partial.** Correct operand and hint. An insertion anchor would be more precise than highlighting the operator. (coalesce) |
| `RETURN 1..` | `Expected end value after '..' in range expression`<br>`1:11 [10,10) missing value`<br>Hint `Provide an end value to complete the range, e.g. 1..10.` | **Good.** Requests the upper bound at EOF. (RETURN) |
| `LET x = {}\nDELETE x.\nRETURN x` | `DELETE requires a property or computed-key target`<br>`3:8 [28,29) invalid delete target`<br>Hint `Use DELETE obj.foo or DELETE obj["foo"] to remove a property.` | **Poor.** The unfinished DELETE is on line 2. The highlighted x belongs to the following valid return. (DELETE) |
| `return true ? 1 :` | ` Syntax error: mismatched input '<EOF>' expecting  `⟨set 2⟩<br>`1:18 [17,17)` | **Poor.** A real ternary lacks its false branch. State that directly. (raw fallback) |

### Recovery, coordinates and output channels

| Source | Actual diagnostic and primary location | Assessment and expected behavior |
| --- | --- | --- |
| `LET x =\nLET y =\nRETURN 1 +` | `Expected expression after '=' for variable 'x'`<br>`1:8 [7,7) missing value`<br>Hint `Did you forget to provide a value?`<br>**Next** `Expected expression after '=' for variable 'y'`<br>`2:8 [15,15) missing value`<br>Hint `Did you forget to provide a value?`<br>**Next** `Syntax error: extraneous input '+' expecting <EOF>`<br>`3:10 [25,26)` | **Partial.** Three local problems are retained in order. The final operator needs an operand. (assignment twice, then raw fallback) |
| `LET x = LET y = RETURN 1 +` | `Expected expression after '=' for variable 'x'`<br>`1:8 [7,7) missing value`<br>Hint `Did you forget to provide a value?` | **Poor.** Three raw callbacks, only the first assignment survives. The two other edits remain independently necessary. (assignment) |
| `LET x =\nLET y = 2\nRETURN y` | `Expected expression after '=' for variable 'x'`<br>`1:8 [7,7) missing value`<br>Hint `Did you forget to provide a value?` | **Good diagnostic.** Only x needs a value. The following declaration and return are syntactically valid. (assignment) |
| `LET a = [1 2]\nLET b =\nRETURN 1 +` | `Expected ',' between array items`<br>`1:11 [10,10) missing comma`<br>Hint `Separate array items with commas, e.g. [1, 2, 3].` | **Partial.** The array repair is correct. Later independent errors are absent. The raw parser emitted one event in this case. (array separator) |
| `LET a =\nRETURN 1 ??` | `Expected right-hand expression after '??'`<br>`2:10 [17,19) missing expression`<br>Hint `Provide a fallback expression, e.g. value ?? fallback.` | **Poor.** The later operator captures the first assignment callback. Both errors should survive. (coalesce, then line suppression) |
| `LET a = 2\nRETURN 1 ??` | `Expected right-hand expression after '??'`<br>`2:10 [19,21) missing expression`<br>Hint `Provide a fallback expression, e.g. value ?? fallback.` | **Partial.** Fixing the assignment leaves only the genuine missing coalesce operand. (coalesce) |
| `LET a =\nRETURN 1 ?? 2` | `Expected expression after '=' for variable 'a'`<br>`1:8 [7,7) missing value`<br>Hint `Did you forget to provide a value?` | **Good.** Finishing the coalesce value exposes the independently incomplete assignment. (assignment) |
| `LET a = ]\nRETURN FOR x IN [1] RETURN x` | ` Syntax error: extraneous input ']' expecting  `⟨set 2⟩<br>`1:9 [8,9)`<br>**Next** `Expected expression after 'RETURN'`<br>`2:7 [16,16) missing return value`<br>Hint `Did you forget to provide a value to return?` | **Poor.** The first line contains the only edit. The valid following RETURN FOR receives spurious advice. (raw fallback, then RETURN) |
| `func f(x { return x }\nlet z =\nreturn 2 +` | `Expected function parameters before function body`<br>`1:7 [6,7) missing parameter list before function body`<br>Hint `Add a parameter list before the block body, e.g. FUNC fib(n) { ... RETURN expr }. Use FUNC fib() { ... } for no parameters.` | **Poor.** Parameter x is present. Native wording asks for an entire parameter list and suppresses the later independent failures. (function params) |
| 12 lines of `LET xN =`, N increasing from 0, then `RETURN 1 +` on the next line. | `Expected expression after '=' for variable 'xN'` for N = 0…9, in order. Hint `Did you forget to provide a value?`. Each insertion has label `missing value`.<br>`1:9 [8,8)` `2:9 [17,17)` `3:9 [26,26)` `4:9 [35,35)` `5:9 [44,44)` `6:9 [53,53)` `7:9 [62,62)` `8:9 [71,71)` `9:9 [80,80)` `10:9 [89,89)`<br>`SemanticError` `Too many errors`<br>No annotation<br>Hint `Too many errors encountered during compilation.` | **Partial.** Ten real issues are preserved. The summary has semantic kind and no source. Later errors are dropped. (assignment / handler threshold) |
| 9 lines of `LET xN =`, N increasing from 0, then `RETURN 1 +` on the next line. | `Expected expression after '=' for variable 'xN'` for N = 0…8, in order. Hint `Did you forget to provide a value?`. Each insertion has label `missing value`.<br>`1:9 [8,8)` `2:9 [17,17)` `3:9 [26,26)` `4:9 [35,35)` `5:9 [44,44)` `6:9 [53,53)` `7:9 [62,62)` `8:9 [71,71)` `9:9 [80,80)`<br>`Syntax error: extraneous input '+' expecting <EOF>`<br>`10:10 [90,91)`<br>`SemanticError` `Too many errors`<br>No annotation<br>Hint `Too many errors encountered during compilation.` | **Partial.** Exactly ten real issues trigger the same summary even though no further callback was dropped. (assignment / handler threshold / raw fallback) |
| Empty string | `Query is empty`<br>No annotation | **Good for batch compilation.** A blank editor can decide when to surface this source-less annotation set. (compiler empty-source guard) |
| `    \n ` | `Syntax error: no viable alternative at input '<EOF>'`<br>`1:4 [4,4)` | **Poor.** Blank input deserves a concise empty-query diagnosis. Native line-end affinity is visible. (raw fallback) |
| `return 4 §` | `Syntax error: extraneous input '§' expecting <EOF>`<br>`1:10 [9,11)` | **Partial.** Correct byte range for the unknown character. Say it is unexpected without ANTLR vocabulary. (raw fallback) |
| `// 😀\r\nreturn {a: 'é'   // end\n` | `Expected expression after ':' in ternary operator`<br>`2:11 [19,19) missing expression`<br>Hint `Provide an expression after the colon to complete the ternary operation.` | **Poor.** Byte conversion is in bounds. The colon and ternary repair are wrong. (common) |
| `return ['é'   // 😀\r\n` | `Unclosed array literal`<br>`1:13 [12,12) expected ']'`<br>Hint `Add ']' to close the array.` | **Partial.** Correct byte insertion before trivia. The CLI caret lands one displayed column late. (literal hook) |
| `return [1   // 😀\r\n` | `Unclosed array literal`<br>`1:10 [9,9) expected ']'`<br>Hint `Add ']' to close the array.` | **Good.** The missing array closer is anchored before trailing whitespace, comment and CRLF. (literal hook) |
| `return 1 /* unterminated` | ` Syntax error: extraneous input '*' expecting  `⟨set 1⟩<br>`1:11 [10,11)` | **Poor.** The block comment opener is treated as operators. Identify the unfinished comment. (raw fallback) |

### Additional construct and recovery controls

<details>
<summary>Show the remaining diagnostic and recovery cases</summary>

| Source | Actual diagnostic and primary location | Assessment and expected behavior |
| --- | --- | --- |
| `return {a: 1 +` | `Syntax error: no viable alternative at input '{a: 1 +'`<br>`1:15 [14,14)` | **Poor.** Request the right operand before attempting an object repair. (raw fallback) |
| `return {a: SUM(1) b: 2}` | `Syntax error: no viable alternative at input '{a: SUM(1) b:'`<br>`1:20 [19,20)` | **Poor.** The missing separator precedes b. The reported range lands on its colon. (raw fallback) |
| `return (SUM(1` | `Unclosed function call`<br>`1:14 [13,13) missing ')'`<br>Hint `Add a closing ')' to complete the function call.` | **Good first repair.** Close the inner call, then the outer group. (common) |
| `LET a = [1 2]\nRETURN a[` | `Expected ',' between array items`<br>`1:11 [10,10) missing comma`<br>Hint `Separate array items with commas, e.g. [1, 2, 3].` | **Partial.** Correct array separator. The subsequent unfinished index does not surface in this parse. (array separator) |
| `func f(x) => { return x }\nlet y =\nreturn 1 +` | `Cannot combine arrow and block function body syntax`<br>`1:16 [15,21) RETURN is only valid in a block function body`<br>Hint `Use either 'FUNC f(x) => expr' or 'FUNC f(x) { ... RETURN expr }'.`<br>Note `Remove '=>' to use a block body, or remove RETURN and keep a single expression after '=>'.` | **Partial.** Correct primary repair and note. The later assignment and operand remain invalid. (function body) |
| ``return `a\\`` | `Unclosed string literal`<br>``1:10 [9,9) missing closing '`'``<br>Hint ``Add a matching '`' to close the string.`` | **Poor.** The dangling escape is skipped and output reaches stderr. The displayed anchor precedes that byte. (literal hook) |
| `return {a: (1 + 2` | `Unclosed parenthesized expression`<br>`1:18 [17,17) missing ')'`<br>Hint `Add a closing ')' to complete the expression.` | **Good first repair.** Close the inner group before the object. (common) |
| `let a = 1\nlet b =\nreturn a` | `Expected expression after '=' for variable 'b'`<br>`2:8 [17,17) missing value`<br>Hint `Did you forget to provide a value?` | **Good.** Earlier valid declarations and the return do not receive spurious diagnostics. (assignment) |
| `return 2 § §` | `Syntax error: mismatched input '§' expecting <EOF>`<br>`1:10 [9,11)` | **Partial.** Localizes the first unknown multibyte token. Replace ANTLR wording with a concise unexpected-character diagnosis. (raw fallback) |
| `LET a = [1 2]\n)\nRETURN 1 +` | `Expected ',' between array items`<br>`1:11 [10,10) missing comma`<br>Hint `Separate array items with commas, e.g. [1, 2, 3].` | **Partial.** Array separator is correctly located. The later unmatched closer and incomplete return are absent. (array separator) |
| `return {a: SUM(1), b: (2)` | `Unclosed parenthesized expression`<br>`1:26 [25,25) missing ')'`<br>Hint `Add a closing ')' to complete the expression.` | **Poor.** Both parentheses are closed. The object needs a brace. (common) |
| `return (true ? 1 :` | `Unclosed parenthesized expression`<br>`1:19 [18,18) missing ')'`<br>Hint `Add a closing ')' to complete the expression.` | **Poor.** Finish the ternary false branch before closing the group. (common) |
| `return {a: 1, b: 2 3}` | `Expected expression after ':' in ternary operator`<br>`1:17 [16,16) missing expression`<br>Hint `Provide an expression after the colon to complete the ternary operation.` | **Poor.** Identify the extra integer or a malformed property boundary. (common) |
| `return {a: 'é', b: 2` | `Expected expression after ':' in ternary operator`<br>`1:20 [19,19) missing expression`<br>Hint `Provide an expression after the colon to complete the ternary operation.` | **Poor.** The property separator is not a ternary. Insert the object closer after the integer. (common) |
| `return (1 @ 2)` | `Unclosed parenthesized expression`<br>`1:10 [9,9) missing ')'`<br>Hint `Add a closing ')' to complete the expression.` | **Poor.** The parentheses are balanced. Diagnose the stray parameter syntax inside the group. (common) |
| `return (\nlet x =\nreturn 1 +` | `Expected variable name`<br>`2:4 [12,12) missing name`<br>Hint `Did you forget to provide a variable name?` | **Poor.** The x binding exists. Identify the unfinished first expression or assignment. (assignment) |
| `return (true ? 1 : \n` | `Unclosed parenthesized expression`<br>`1:19 [18,18) missing ')'`<br>Hint `Add a closing ')' to complete the expression.` | **Poor.** Request the false branch before suggesting a group closer. (common) |
| `return @` | `Syntax error: no viable alternative at input '@'`<br>`1:9 [8,8)` | **Poor.** Request the missing bind parameter name. (raw fallback) |
| `RETURN 2; LET x = 1` | `Syntax error: mismatched input ';' expecting <EOF>`<br>`1:9 [8,9)` | **Partial.** The semicolon is highlighted. Explain the permitted statement boundary. (raw fallback) |
| `return [1 b` | `Expected ',' between array items`<br>`1:10 [9,9) missing comma`<br>Hint `Separate array items with commas, e.g. [1, 2, 3].` | **Good.** Insert the missing array separator after the first item. (literal hook) |
| `return {a: "}` | `Unclosed string literal`<br>`1:14 [13,13) missing closing '"'`<br>Hint `Add a matching '"' to close the string.` | **Good first repair.** Close the ordinary quoted value at line end. (literal hook) |
| `return X(hello` | `Syntax error: mismatched input '(' expecting <EOF>`<br>`1:9 [8,9)` | **Poor.** Complete the call after the argument. (raw fallback) |
| `let o = { a: 1\nreturn o` | `Expected expression after ':' in ternary operator`<br>`1:13 [12,12) missing expression`<br>Hint `Provide an expression after the colon to complete the ternary operation.` | **Poor.** Close the object before the following statement. (common) |
| `let o = {\nreturn o` | `Unclosed object literal`<br>`1:10 [9,9) missing '}'`<br>Hint `Add a closing '}' to complete the object.` | **Good.** The historical empty-opener-before-RETURN fixture still works. (literal hook) |
| `return {a: 1, b: @x` | `Syntax error: no viable alternative at input '{a: 1, b: @x'`<br>`1:20 [19,19)` | **Poor.** A complete bind parameter can finish the last property. Close the object. (raw fallback) |
| `LET x =\nRETURN 1 + 2` | `Expected expression after '=' for variable 'x'`<br>`1:8 [7,7) missing value`<br>Hint `Did you forget to provide a value?` | **Good.** The next statement is valid and the assignment gets its own insertion. (assignment) |
| `return {a: 'missing ..', b: 3` | `Expected expression after ':' in ternary operator`<br>`1:28 [27,27) missing expression`<br>Hint `Provide an expression after the colon to complete the ternary operation.` | **Poor.** The string contents and property colon do not imply a ternary. (common) |
| `return {a: 1   // end\n` | `Expected expression after ':' in ternary operator`<br>`1:11 [10,10) missing expression`<br>Hint `Provide an expression after the colon to complete the ternary operation.` | **Poor.** Place the brace after the last property and before trailing trivia. (common) |
| `return {missing: 1` | `Expected expression after ':' in ternary operator`<br>`1:17 [16,16) missing expression`<br>Hint `Provide an expression after the colon to complete the ternary operation.` | **Poor.** A property named missing still needs only the outer brace. (common) |

</details>

### Valid controls

Each program below compiled and analyzed successfully. Both APIs returned zero diagnostics, and the ordinary parser trace had zero syntax callbacks.

| Source | Behavior exercised |
| --- | --- |
| A with `}` | A plus a closing brace. |
| B with `}` | B plus a closing brace. |
| `return SUM(1)` | Completed function call. |
| `return {a: {b: 2}}` | Completed inner and outer objects. |
| `for x in [1] filter x > 0 sort x limit 1 return x` | Complete FILTER, SORT and LIMIT clauses. |
| `` return `abc` `` | Closed template. |
| `return 'abc'` | Closed ordinary string. |
| `func f(x) => x\nreturn 1` | Complete UDF parameter list and body. |
| `let a = 1\nreturn {a}` | Declared shorthand object property. |
| ``return @doc[~? css`.x`]`` | Closed query selector and closed template. |
| `` return `a${1}` `` | Completed interpolation and template. |
| `return (SUM(1))` | Balanced group around a completed call. |
| `return true ? 1 : 2` | Complete ternary. |
| `LET a = []\nRETURN FOR x IN [1] RETURN x` | Restoring the single array opener fixes both reported errors. |
| `return [1][0]` | Array literal followed by complete indexing. |

**Verbatim expected-token sets in raw output**

- Set 1 is `{'.', '[', '(', '{', And, Or, '?', 'MATCH', 'WHEN', 'FOR', 'RETURN', 'QUERY', 'USING', 'WAITFOR', 'DISPATCH', 'DELETE', 'OPTIONS', 'TRIGGER', 'TIMEOUT', 'EVERY', 'BACKOFF', 'JITTER', 'EXISTS', 'COUNT', 'VALUE', 'ONE', 'DISTINCT', 'FILTER', 'SORT', 'LIMIT', 'LET', 'VAR', 'COLLECT', SortDirection, 'NONE', 'NULL', BooleanLiteral, 'USE', 'AS', 'AT', 'LEAST', 'INTO', 'KEEP', 'WITH', 'ALL', 'ANY', 'AGGREGATE', 'EVENT', 'LIKE', Not, 'IN', 'DO', 'WHILE', '@', Identifier, StringLiteral, BacktickOpen, DurationLiteral, IntegerLiteral, FloatLiteral, NamespaceSegment}`.
- Set 2 is `{'.', '[', '(', '{', '+', '-', And, Or, '?', 'MATCH', 'WHEN', 'FOR', 'RETURN', 'QUERY', 'USING', 'WAITFOR', 'DISPATCH', 'DELETE', 'OPTIONS', 'TRIGGER', 'TIMEOUT', 'EVERY', 'BACKOFF', 'JITTER', 'EXISTS', 'COUNT', 'VALUE', 'ONE', 'DISTINCT', 'FILTER', 'SORT', 'LIMIT', 'LET', 'VAR', 'COLLECT', SortDirection, 'NONE', 'NULL', BooleanLiteral, 'USE', 'AS', 'AT', 'LEAST', 'INTO', 'KEEP', 'WITH', 'ALL', 'ANY', 'AGGREGATE', 'EVENT', 'LIKE', Not, 'IN', 'DO', 'WHILE', '@', Identifier, StringLiteral, BacktickOpen, DurationLiteral, IntegerLiteral, FloatLiteral, NamespaceSegment}`.
- Set 3 is `{'[', '(', '{', And, Or, 'MATCH', 'WHEN', 'FOR', 'RETURN', 'QUERY', 'USING', 'WAITFOR', 'DISPATCH', 'DELETE', 'OPTIONS', 'TRIGGER', 'TIMEOUT', 'EVERY', 'BACKOFF', 'JITTER', 'EXISTS', 'COUNT', 'VALUE', 'ONE', 'DISTINCT', 'FILTER', 'SORT', 'LIMIT', 'LET', 'VAR', 'COLLECT', SortDirection, 'NONE', 'NULL', BooleanLiteral, 'USE', 'AS', 'AT', 'LEAST', 'INTO', 'KEEP', 'WITH', 'ALL', 'ANY', 'AGGREGATE', 'EVENT', 'LIKE', Not, 'IN', 'DO', 'WHILE', '@', Identifier, NamespaceSegment}`.

## Reproducing and validating the review

The exact FQL inputs, hints and locations are in the [behavioral audit](#behavioral-audit-by-input). Use the two example sources without a trailing newline to reproduce the byte offsets. Save this probe outside the checkout and run `go run "$scratch/readstdin.go" < example.fql` from the Core module.

```go
package main

import (
	"context"
	"fmt"
	"io"
	"os"

	"github.com/MontFerret/ferret/v2/pkg/compiler"
	"github.com/MontFerret/ferret/v2/pkg/diagnostics"
	"github.com/MontFerret/ferret/v2/pkg/source"
)

func main() {
	input, err := io.ReadAll(os.Stdin)
	if err != nil {
		panic(err)
	}
	c, err := compiler.New()
	if err != nil {
		panic(err)
	}
	src := source.New("case.fql", string(input))
	_, err = c.Compile(context.Background(), src)
	if err != nil {
		fmt.Print(diagnostics.Format(err))
	}
	a, _ := c.Analyze(src)
	for _, item := range a.Diagnostics() {
		fmt.Printf("%s %q %q %+v\n", item.Kind, item.Message, item.Hint, item.Spans)
	}
}
```

The investigation probe additionally registered an independent listener alongside Ferret's on a separate parse with the production stream setup. It recorded the callback exception, text, main parser's expected set, stack, cursor and token history. The scratch matcher overlay only logged the selected index. A separate uninstrumented process invoked the formatter and UAPI, captured stderr per operation, and serialized both native and portable results. Across the 63 primary fixtures, all portable counts, kinds, messages, hints, notes, annotations and their order matched the native values after projection. The 727-input edit sweep checked bounds and repeatability, not the human quality of each generated edit. The [named cases](#behavioral-audit-by-input) carry the manual assessments.

Validation and benchmark commands run from the Core module are shown below. `$scratch` denotes the temporary directory. Historical programs ran through `go run` from directories populated by `git archive` of each tag with their own dependency declarations. The Go build cache and downloaded, already-pinned historical dependencies were outside the repository.

```sh
go test -count=1 ./pkg/parser/... ./pkg/diagnostics ./pkg/source ./pkg/compiler/... ./pkg/formatter/... ./uapi ./test/integration/compiler ./test/integration/formatter
go test -run '^$' -bench '^(BenchmarkIncompleteArrayDiagnostic|BenchmarkDiagnosticCoordinates)$' -benchmem -benchtime=200ms -count=3 ./test/integration/compiler
go test -run '^$' -bench '^BenchmarkObject$' -benchmem -benchtime=150ms -count=3 "$scratch/object_test.go"
go test -o "$scratch/object.test" -run '^$' -bench '^BenchmarkObject$/^1024$/^open$' -benchtime=1s -memprofile "$scratch/object.mem" "$scratch/object_test.go"
pprof -top -alloc_space -nodecount=5 "$scratch/object.mem"
```

All listed test packages and benchmark runs passed. No persistent test, benchmark or investigation harness was added. Save the following scratch benchmark as `object_test.go` to reproduce the object table.

<details>
<summary>Standalone object benchmark source</summary>

```go
package audit

import (
	"context"
	"fmt"
	"github.com/MontFerret/ferret/v2/pkg/compiler"
	"github.com/MontFerret/ferret/v2/pkg/diagnostics"
	"github.com/MontFerret/ferret/v2/pkg/source"
	"strings"
	"testing"
)

func BenchmarkObject(b *testing.B) {
	c, e := compiler.New()
	if e != nil {
		b.Fatal(e)
	}
	for _, size := range []int{8, 64, 256, 1024} {
		var q strings.Builder
		q.WriteString("return {")
		for i := 0; i < size; i++ {
			fmt.Fprintf(&q, "k%d: 1, ", i)
		}
		q.WriteString("tail: FAIL() on error return 0")
		for _, test := range []struct{ name, end string }{{"open", ""}, {"closed", "}"}} {
			src := source.New("case", q.String()+test.end)
			b.Run(fmt.Sprintf("%d/%s", size, test.name), func(b *testing.B) {
				_, e := c.Compile(context.Background(), src)
				mb := 0
				nd := 0
				if test.end == "" {
					d, ok := e.(*diagnostics.Diagnostic)
					if !ok || !strings.Contains(d.Message, "no viable alternative") {
						b.Fatalf("unexpected %v", e)
					}
					mb = len(d.Message)
					nd = 1
				} else if e != nil {
					b.Fatal(e)
				}
				b.ReportAllocs()
				for b.Loop() {
					_, e = c.Compile(context.Background(), src)
					if (e == nil) != (test.end != "") {
						b.Fatal(e)
					}
				}
				b.ReportMetric(float64(mb), "msg-B")
				b.ReportMetric(float64(nd), "diags")
				b.ReportMetric(float64(src.Length()), "src-B")
			})
		}
	}
}
```

</details>

The review used local release history and read-only downstream source. It did not run a hosted Playground, editor UI, race suite or long-running fuzzer. Those checks would answer different questions from the Core reproduction and single-process measurements here. The documentation impact is this maintainer review. This report is the sole repository change.

## Task 1 implementation outcome

The classification and error-preservation fixes were compared with Core at `6d70e9c3`. The sections above record the original investigation. Both object reproductions from the review and the full 452-byte Playground source now report **Unclosed object literal**, with the hint **Add a closing '}' to complete the object.** Appending the brace clears the diagnostic in all three.

### Classification and recovery

The shared parser listener uses the callback offender, the parser cursor, the active grammar rule and its labeled operator to identify the failed construct. These can refer to different tokens after prediction rewinds. A ternary or coalescing operator requires a missing operand at that operator. An expression already started on the right can have its own error. Query clauses require the active query or a completed query immediately before the rejected clause.

When prediction stops before entering a literal, the existing array entry validator also handles object entries. It checks candidate values, separators, nested entry positions and recovery tails with the generated grammar. Its private cursor borrows buffered tokens and preserves the parser position. A complete, recovery-free SLL parse suffices. A partial or ambiguous result goes through full-context prediction. Results for a literal opener belong to one parse. Nearby call, selector and group failures use the same validator. An uncertain repair leaves the original localized syntax diagnostic in place.

Independent repairs retain their source order, including repairs on the same line and in different entries of the same literal. Repeated reports of the same kind, message, hint, note and annotations collapse. Recovery can also discard a report when the generated rule accepts the affected suffix in its actual role, or all entries of a closed literal have been accounted for. Speculative sibling and suffix checks use a 64-token window. The existing collector threshold and native half-open byte spans apply throughout.

| Source | Original result | Current result and primary byte span |
| --- | --- | --- |
| Review example A | Ternary operand at `[41,41)` | Missing `}` at `[43,43)` |
| Review example B and full Playground input | ANTLR excerpt at EOF | Missing `}` at `[286,286)` and `[452,452)` respectively |
| `return (true ? 1 :` | Unclosed parentheses | Missing false arm at `[18,18)` |
| `` return @doc[~? css`.x` `` | Unclosed string | Missing selector `]` at `[22,22)` |
| `LET a =\nRETURN 1 ??` | Only the trailing `??` | Missing assignment at `[7,7)` and missing fallback at `[17,19)` |
| `LET x = LET y = RETURN 1 +` | Only the first assignment | Missing values at `[7,7)`, `[15,15)` and `[26,26)` |
| `LET a = ]\nRETURN FOR x IN [1] RETURN x` | Unexpected `]` and a missing value on the valid return | Unexpected `]` at `[8,9)` |
| `func f(x => x\nreturn 1` | Unclosed call at `[8,8)` | Missing declaration parameter closer at `[8,8)` |

### Behavioral comparison

The original probe and its recorded results were available for all 115 named cases and 727 generated edits. The permanent test uses the original named sources and regenerates the unique prefixes and single non-whitespace character deletions from the same six ASCII programs. Both APIs were exercised twice per input. Acceptance, diagnostic order, kinds, messages, hints, notes, labels and byte coordinates were compared. The tests also cover complete-token edits, unexpected tokens, repaired variants, UTF-8 boundaries and trailing trivia. [Regression tests](../../../test/integration/compiler/compiler_diagnostic_classification_test.go) · [Named corpus](../../../test/integration/compiler/testdata/parser_diagnostics_review.json) · [Full Playground source](../../../test/integration/compiler/testdata/incomplete_playground.fql)

| Result | Named cases | Generated edits |
| --- | ---: | ---: |
| Inputs | 115 | 727 |
| Diagnostics changed | 47 | 156 |
| First primary range changed | 27 | 89 |
| Identical published diagnostics | 68 | 571 |
| Compiled before and after | 15 | 147 |
| Inputs exposing a raw fallback, before → after | 31 → 13 | 194 → 128 |
| Compile/Analyze disagreement, unstable result or invalid byte range | 0 | 0 |

- **Corrected classification and localization.** Of the 47 changed named cases, the original review rated 43 poor and four partial. Changes cover the enclosing delimiter, an operand inside it, a missing separator, an unfinished clause and a localized generic fallback when the old repair contradicted the input. The 156 changed edits comprise 113 object closers, 12 selector closers, ten loop source or clause values, four call closers, three object separators, three malformed selector operators, two unexpected closers, one missing member separator and eight local generic diagnostics.
- **Preserved independent errors.** The named `suffix`, `sameline` and `nestedfun` cases retain one, two and two additional diagnostics respectively. The test suite fixes either defect separately in the assignment/coalescing case and in an array containing two incomplete coalescing expressions.
- **Removed cascades and duplicates.** The named `echo` case and one generated edit lose a spurious missing-return report after an unexpected bracket. In additional controls, a malformed selector no longer produces a ternary complaint at its closer. An array with two incomplete entries yields one diagnostic per missing operand.
- **Unchanged correct behavior.** All 15 named valid controls, 30 named cases rated good or good for the first repair, and all 147 accepted generated edits retained their results. None of the 842 inputs changed acceptance. The original sweep did not assign individual human-quality grades to all unchanged malformed edits.
- **Unchanged known defects.** Seventeen partial and six poor named cases retain their original diagnostics. The poor cases cover two dangling template escapes, an unterminated comment, a bare namespace prefix, a bare bind marker and whitespace-only input. Recovery still sometimes yields a single callback for a program with several defects. For example, the missing array separator in `LET a = [1 2]\nLET b =\nRETURN 1 +` remains the only report.
- **Regressions.** Comparison of the changed cases found no outstanding new regression. Seven generated edits now use a generic report at a malformed separator or selector after the prior message proposed an unrelated repair. An unfinished postfix keyword after a property also keeps its generic fallback while the prefix is ambiguous. The eighth changed generic result retains the correct bracket diagnostic and drops the cascade.

### Performance

The reference and implementation ran on the same Apple M2 Max with Go 1.27.4. The object benchmark above used the same inputs and accepted either version's diagnostic text. The additional compiler benchmark covers a valid nested literal, an open nested literal and three missing operands. The normal three-sample runs used these commands.

```sh
go test -run '^$' -bench '^BenchmarkObject$' -benchmem -benchtime=150ms -count=3 "$scratch/object_test.go"
go test -run '^$' -bench '^BenchmarkParserDiagnosticEdits$' -benchmem -benchtime=150ms -count=3 ./test/integration/compiler
go test -run '^$' -bench '^(BenchmarkIncompleteArrayDiagnostic|BenchmarkDiagnosticCoordinates)$' -benchmem -benchtime=200ms -count=3 ./test/integration/compiler
```

For the object harness, change the original raw-message assertion to `if !ok` before measuring both versions. For the nested and multiple-error comparison, use the programs in `BenchmarkParserDiagnosticEdits` on both revisions. To check timing variation, compile the same harness on each revision with `go test -c` and run its binaries six times each, alternating which revision goes first. The binary flags were `-test.run=^$ -test.benchmem -test.count=1`, the corresponding benchmark filter, and the same 150 ms or 200 ms duration as above. The table gives medians from those six samples. Allocation units are bytes per compile.

| Workload | Time before → after | Bytes before → after | Allocations before → after |
| --- | ---: | ---: | ---: |
| Open object, 1,024 properties plus recovery tail | 19.10 → 12.78 ms | 39,367,176 → 32,972,939 | 96,388 → 49,559 |
| Repaired object, same size | 10.61 → 12.01 ms | 8,767,949 → 8,767,944 | 94,391 → 94,392 |
| Valid nested literal | 779 → 841 µs | 809,754 → 813,405 | 11,030 → 11,077 |
| Incomplete nested literal | 111 → 36 µs | 85,832 → 27,758 | 1,369 → 356 |
| Multiple independent errors | 35.0 → 34.5 µs | 27,708 → 25,426 | 342 → 318 |
| Open array, 4,096 entries | 45.28 → 28.54 ms | 99,564,005 → 88,201,848 | 206,240 → 114,926 |
| Unicode coordinate benchmark, multiple errors | 433 → 159 µs | 227,004 → 74,934 | 3,124 → 687 |

The large open object's published message fell from 9,208 to 23 bytes. It still allocates about 33 MB before returning. All measured coordinate cases allocated fewer bytes. The six-sample wall times varied widely, including for valid controls. Benchstat found no significant slowdown in that run. An eight-sample repeat, alternating binaries with `-test.cpu=1 -test.benchtime=400ms`, measured the 1,024-property valid control at 14.85 ms before and 14.88 ms after (p=0.721). The 64-property valid control allocated 0.01% more bytes. Timing variance limits the size of any speed change this machine can rule out.

### Validation and remaining work

The focused Core, formatter and UAPI suites passed on Go 1.27.4. The parser, compiler, formatter and compiler integration suites also passed on Go 1.26.9. The final 45-second fuzz run completed 33,641 executions with two workers. An earlier run found a nil token-history access during recovery. The minimized input is a permanent seed. [Fuzz regression](../../../test/integration/compiler/testdata/fuzz/FuzzParserDiagnosticEdits/bb0fcda12680978f)

```sh
go test -count=1 ./pkg/parser/... ./pkg/diagnostics ./pkg/source ./pkg/compiler/... ./pkg/formatter/... ./uapi ./test/integration/compiler ./test/integration/formatter
GOTOOLCHAIN=go1.26.9 go test -count=1 ./pkg/parser/... ./pkg/compiler ./pkg/formatter ./test/integration/compiler
go test ./test/integration/compiler -run '^$' -fuzz '^FuzzParserDiagnosticEdits$' -fuzztime=45s -parallel=2
make test
make fmt
make lint
make compile-32bit
GOOS=linux GOARCH=386 CGO_ENABLED=0 go test -c -o "$scratch/compiler-386.test" ./test/integration/compiler
```

The repository race, integration and security targets passed. Formatting and lint passed on a clean copy of the working sources. In the original checkout, the lint target also scanned the ignored `bin/website-output-docs/core-snapshot` and reported 216 findings in its generated parser. The clean run used the same Makefile and tools. All root production and test packages cross-compiled for Linux/386. The cross-compiled compiler integration binary executed `-test.run '^TestParserDiagnostic'` successfully in a local Linux container. The broader Linux/386 execution matrix and hosted workflows were outside this local run.

The final review checked parser and validator cursor ownership, operator and clause applicability, positive and negative controls, ordering, collection limits, source coordinates and the complete diff. Review corrections include distinguishing keyword-named calls from new statements, retaining a generic result for ambiguous property suffixes, validating siblings before discarding recovery noise, and protecting an absent rule context. The formatter and compiler coordinate assertions reflect the insertion point for a missing operand and the label for a missing object closer. Public FQL and embedding contracts require no documentation change.

Task 2 still owns excerpt construction before the parser listener runs. A short returned diagnostic can coexist with a large allocation. Task 3 still owns lexer output. The original probe recorded 15 lexer stderr lines per dangling-template fixture across its five parses both before and after the change. The Linux/386 tests also reproduced that output. The grammar, public diagnostic representation and downstream implementations retain their existing contracts.

### Follow-up review fixes

The second comparison uses the initial Task 1 implementation as its baseline. The listener now keeps the repairs it can prove in each literal entry, including a missing separator after multiple incomplete operands. The structural scan retains nearby closed frames so an inner array or object can own a failure. A partially validated literal can contribute repairs. If the parser also reports an error inside an unclassified entry, that callback keeps its original location. Only a fully accounted-for frame can explain subsequent callbacks across its contents.

The bounded validator checks the expression position in a property, spread, or argument list and records the identity of a postfix question mark. Call, index and selector diagnostics check the grammatical receiver. A comma in a quoted string cannot establish a call. The listener owns selector classification because it has the parser context needed to confirm the receiver. The declaration recovery check validates the following return prefix through the prediction's offending token. A later error in that return can then be published independently.

| Input | Before review fixes | After review fixes |
| --- | --- | --- |
| `RETURN {a: F()?` | Missing brace and ternary operand | Missing brace at `[15,15)` |
| `RETURN [1 +, 2 +, 3 4]` | Only the first missing operand | Missing operands at `[11,11)` and `[16,16)`, missing comma at `[19,19)` |
| `LET a = 1 RETURN {a ?}` | Missing ternary operand | Unexpected `?` at `[20,21)` |
| `RETURN @x(1` and `RETURN 1[2` | Suggested a closing parenthesis or bracket | Unexpected opener at `[9,10)` and `[8,9)`, respectively |
| `LET x = 1 RETURN [? x]` | Suggested a query selector or filter | Unexpected `?` at `[18,19)` |
| `RETURN {a: [1 ?? 0, 2 ??]}` | Raw errors on the inner closer and comma | One missing fallback at `[22,24)` |
| `LET a = ] RETURN 1 ??` | Three errors, including one on the valid `1` | Unexpected `]` at `[8,9)` and missing fallback at `[19,21)` |
| `RETURN {a:'(,' @ 1}` | Suggested an argument list | Local syntax error on `@` at `[15,16)` |

The original 115 named inputs, 727 generated edits, and full Playground reproduction and repair retained their acceptance. Twenty generated edits changed diagnostics. In 19 incomplete calls, the new diagnostic identifies the missing parenthesis after the last argument or trailing comma. Appending the outstanding delimiters made each program compile. The twentieth edit removes an opening selector bracket in the price expression. Its diagnostic now highlights the actual `~?` at `[221,223)` instead of advising a call closer at `[221,221)`. All inputs had deterministic diagnostics, matching Compile and Analyze results, and valid native byte ranges. The dedicated regression cases also verify partial repairs individually, the collector's threshold, and compiler/formatter agreement on Unicode source. Public FQL syntax and the diagnostic representation retain their existing contracts.

The final self-review checked the lifetime of the secondary parser, original token identities, bounds of cached literal frames, handling of unclassified siblings, and the diagnostic limit. It found a panic when a recovery listener unwound a top-level recursive expression. Validation now enters through the generated `expressionStatement` rule, which supplies the required parent. It also found a nested call that recovery mistook for a ternary after a valid postfix operator. The validator now records postfix roles from the accepted grammar rule, including in argument lists. EOF recovery skips the extra pass over previously closed children when the failure is outside those children.

The following local checks passed on the final implementation. Formatting and lint ran on a clean copy to exclude the ignored website source snapshot described above. The fuzz run completed 44,246 executions. Linux/386 validation compiled the packages and test binaries. Hosted CI and execution on Linux/386 were outside this follow-up run.

```sh
go test -count=1 ./pkg/parser/... ./pkg/compiler/... ./pkg/formatter/... ./test/integration/compiler ./test/integration/formatter
GOTOOLCHAIN=go1.26.9 go test -count=1 ./pkg/parser/... ./pkg/compiler ./pkg/formatter ./test/integration/compiler
go test ./test/integration/compiler -run '^$' -fuzz '^FuzzParserDiagnosticEdits$' -fuzztime=45s -parallel=2
make test
make fmt
make lint
make compile-32bit
git diff --check HEAD
```

#### Follow-up benchmark results

The comparison used Go 1.27.4 on an Apple M2 Max, with the same integration benchmark source in both binaries. Six rounds alternated the order of the binaries. Each filter ran in a fresh process, with the second sample retained for each workload. The table shows medians.

| Workload | Time per compile, before → after | Bytes per compile, before → after | Allocations per compile, before → after |
| --- | ---: | ---: | ---: |
| Valid nested literal | 751 → 714 µs | 628,284 → 628,299 | 8,535 → 8,535 |
| Open nested literal | 41.5 → 39.6 µs | 27,752 → 28,120 | 356 → 367 |
| Nested missing operands | 603 → 541 µs | 514,500 → 481,857 | 6,714 → 6,173 |
| Mixed literal entries | 410 → 391 µs | 279,409 → 280,762 | 2,185 → 2,134 |
| Multiple independent errors | 37.5 → 38.1 µs | 25,265 → 25,282 | 317 → 317 |
| Open array, 4,096 entries | 36.7 → 35.3 ms | 88,201,431 → 88,201,429 | 114,923.5 → 114,925 |
| Unicode source, multiple errors | 169 → 180 µs | 74,877 → 77,461 | 687 → 704.5 |

Nested missing operands took 10.3% less time (benchstat p=0.009) and used 541 fewer allocations per compile. The open nested literal cost 368 additional bytes and 11 additional allocations. The valid nested control kept its allocation count. Benchstat found no significant timing difference for the other six workloads.

The baseline build used an overlay that maps the integration benchmark file in the pre-review checkout to the current test file. These commands give the build and individual sample invocations. Run each binary with the same three filters for each round.

```sh
go test -C "$before" -overlay="$scratch/comparebench.json" -c -o "$scratch/before-with-review.test" ./test/integration/compiler
go test -c -o "$scratch/roles.test" ./test/integration/compiler
for filter in '^BenchmarkParserDiagnosticEdits$' '^BenchmarkIncompleteArrayDiagnostic$/4096$' '^BenchmarkDiagnosticCoordinates$/Unicode$/Multiple$'
do
    "$binary" -test.run='^$' -test.bench="$filter" -test.benchmem -test.cpu=1 -test.benchtime=200ms -test.count=2
done
```

## Task 2 implementation outcome

Task 2 bounds report construction and replaces the raw fallback. It was compared with Core at `52041372`, after Task 1 and its follow-up fixes. The original review, its baselines and the Task 1 sections above are unchanged.

### Where the allocation happened

| Stage | Behavior at `52041372` |
| --- | --- |
| Recognize | `AdaptivePredict` fails and creates a `NoViableAltException` whose start is the token at the decision and whose offender is the token where every alternative died. Prediction then seeks back, so the parser's current token is the start of the failed alternative. LL(1) decisions in generated code create the same exception with start and offender at the current token. |
| Construct | Generated rules call `GetErrorHandler().ReportError`. ANTLR's `ReportNoViableAlternative` passes the token interval from start to offender to `CommonTokenStream.GetTextFromInterval`. That method appends each token's text to a growing string (`s += t.GetText()`), so the cost is quadratic in the length of the failed alternative. `escapeWSAndQuote` then copies the text again before any listener runs. Mismatch, extraneous and missing-token reports quote one token through `GetTokenErrorDisplay`, plus an expected-token set. The vocabulary bounds that set at 920 bytes. |
| Classify | The Ferret listener seeds `Syntax error: <report>` and runs its matchers. Most matchers replace that text. The rest read the report family, the start and end of the excerpt, and the expected set. A classified diagnostic therefore discarded an excerpt that had already been built. |
| Present | An unclassified report was published verbatim with the generic hint `Check your syntax. Did you forget to write something?` |

The entire cost was in the construct stage, before Ferret received the callback. In the allocation profile of the 1,024-property object at `52041372`, `GetTextFromInterval` accounted for 60% of the bytes allocated in the run, and every call came from `ReportNoViableAlternative`. Removing it reduced the object's allocations from 33 MB to 3.1 MB per compile (see Performance). Auxiliary parsers (literal entry validation, the query dialect probe and the WAITFOR operand probe) used the same default strategy and discarded the text. Each prediction failure extracted its own interval, so nested failures in one program extracted overlapping ranges.

### Integration approach

Each FQL parser now uses the error strategy from `pkg/parser/diagnostics`. `parser.New` installs it for the compiler, analysis, formatter and debugger evaluation, and the three auxiliary diagnostic parsers install it too. It embeds ANTLR's `DefaultErrorStrategy`. For a failed prediction, it calls ANTLR's own `ReportError` with a recognizer view:

- The view returns no token stream, so ANTLR's report takes its documented `<unknown input>` branch.
- The view replaces that placeholder with a bounded excerpt read from the source, then notifies the real parser with the original offender and exception.

All other reports pass through unchanged. ANTLR's recovery state, error-recovery suppression, recovery set and listener dispatch remain its own.

The approach keeps `ReportError` because of two limits in ANTLR Go v4.13.1:

- Go methods do not dispatch virtually. `DefaultErrorStrategy.ReportError` calls `ReportNoViableAlternative` on the embedded struct, so overriding that method in a wrapper has no effect.
- Entering error-recovery mode needs the unexported `beginErrorCondition`, so `ReportError` cannot be reimplemented outside the runtime.

The following alternatives were rejected:

- **Bounding in the listener or at presentation.** The excerpt is built before the listener runs. This would have left about 30 MB per compile.
- **Overriding text methods on the tracking stream or adding a stream.** This would change the `TokenStream` contract for every consumer.
- **A copied strategy, a runtime fork or a dependency upgrade.** Each needs separate maintenance or approval, and none is necessary.
- **`BailErrorStrategy`, grammar changes or a global limit on diagnostic count.** Each changes recognition or discards diagnostics.

Inline deletion and insertion reach `ReportUnwantedToken` and `ReportMissingToken` through static calls inside `RecoverInline` and `Sync`. Those reports still quote one token in full, which is linear in that token's length. The listener bounds the report on receipt, before any matcher reads it.

A differential test parses the review corpus, its 727 edits and large malformed programs with both strategies. It requires the same recognition callbacks (offender, position and exception type), the same reports apart from bounded failed-prediction excerpts, and the same parse tree. An excerpt within the bounds must equal ANTLR's text exactly. A unit test parses a 24 KiB malformed object through probe streams. With the installed strategy, no token-interval text is requested and no source read exceeds the excerpt tail. With ANTLR's default strategy, interval text is requested; this control will fail if a runtime upgrade reroutes the report.

### Bounds

`pkg/parser/diagnostics/report_bounds.go` holds every limit.

| Limit | Value | Basis |
| --- | --- | --- |
| Failed-prediction excerpt | First 32 and last 64 runes, joined by `…` | Matchers that read the excerpt inspect its final tokens (a quote, a trailing comma, a lone bracket or `INTO`); the Task 2.1 follow-up below lists them. In the named cases and edits, 351 of 500 reported failed predictions quote at most 96 runes. The longest quotes 229, so 149 reports are elided, and all of them classify as before. Token text is read from the character stream by range, so one large token is never copied in full. |
| Other recognition reports | First and last 2,048 bytes when longer than 4,096 | The only unbounded part is the quoted offender. A test checks that the full vocabulary's expected set (920 bytes) and the report family fit in one edge. |
| Quoted token in a published message | 32 runes, then `…` | Line breaks and tabs are escaped, as are other non-graphic characters, which become `\uXXXX`, or `\UXXXXXXXX` above U+FFFF. Applies to the fallback, the Task 1 local `Unexpected token` diagnostic, quoted variable and property names, and the standalone-assignment hint. |
| Expected tokens in a fallback hint | End of input, or one or two literal tokens | ANTLR returns the same set of more than 60 names where an operand is required and after a complete loop expression where `RETURN` is missing, so broad sets name nothing actionable. Symbolic token names stay internal. |

A quoted token in a published message is therefore at most 32 runes, each displayed in at most ten bytes, plus an elision.

### Fallback diagnostics

A report that no matcher classifies keeps its offender's range and is described by what the parser found there.

| Report | Token offender | End of input |
| --- | --- | --- |
| Failed prediction, failed predicate | `Unexpected token '<token>'`, hint `Check the syntax at this token.` | `Unexpected end of input`, hint `Complete the unfinished syntax before the end of the query.` |
| Mismatched or extraneous input | Same, with `The query is already complete before this token.` when only the end of input may follow, or `Expected ',' or '}'.` for one or two literal tokens | Same |
| Missing token (single-token insertion) | `Expected '=' before '['`, hint `Check whether '=' is missing before this token.` | `Expected '}' at end of input`, hint `Add '}' to complete the query.` |

Labels are `unexpected token`, `unexpected end of input`, `expected <token>` or `missing <token>`. Matchers still read the ANTLR-shaped report internally; only the published diagnostic changes.

| Source | Published at `52041372` | Published now |
| --- | --- | --- |
| `return 1 ]` | `Syntax error: extraneous input ']' expecting <EOF>` | `Unexpected token ']'` / `The query is already complete before this token.` at `[9,10)` |
| `return 1 ** 2` | `Syntax error: extraneous input '*' expecting {'.', '[', '(', … 61 names}` | `Unexpected token '*'` / `Check the syntax at this token.` at `[10,11)` |
| `return math::` | `Syntax error: no viable alternative at input 'math::'` | `Unexpected end of input` at `[13,13)` |
| `return {a: 1, b: 2 3}` | `Syntax error: no viable alternative at input '{a: 1, b: 2 3'` | `Unexpected token '3'` at `[19,20)` |
| `for x in [1] filter x >` | `Syntax error: rule forExpressionBody failed predicate: {p.isForExpressionBodyStatementStart()}?` | `Unexpected token 'filter'` at `[13,19)` |
| `let p` | `Syntax error: mismatched input '<EOF>' expecting '='` | `Unexpected end of input` / `Expected '='.` at `[5,5)` |
| `let products  []` (deleted `=`) | `Syntax error: missing '=' at '['` | `Expected '=' before '['` at `[14,15)` |
| `RETURN 1 "<64 KiB>"` | The 65,587-byte report | `Unexpected token '"xxxx…'` with 31 characters of the string |
| `LET <64 KiB name> =` | `Expected expression after '=' for variable '<64 KiB>'` | The same message with the first 32 runes of the name |

### Behavioral comparison

The comparison compiled 969 inputs before and after the change: the 115 named cases, the 727 generated edits, the open and closed Playground sources and the 125 sources from the Task 1 tables. For every published diagnostic it compared kind, message, hint, labels and byte spans. It ran again after the final review fixes, with the same result.

| Input set | Inputs with diagnostics | Diagnostics | Raw fallbacks, before → after |
| --- | ---: | ---: | ---: |
| Named cases | 100 | 127 | 13 → 0 |
| Generated edits | 580 | 600 | 112 → 0 |
| Task 1 table sources | 90 | 111 | 7 → 0 |
| Playground sources | 1 | 1 | 0 → 0 |

| Change category | Inputs |
| --- | ---: |
| Raw fallback replaced by a concise diagnostic | 132 |
| Unchanged | 639 |
| Changed classification, location or count, lost diagnostic or regression | 0 |

Each changed input had exactly one raw fallback. The replaced reports were 83 failed predictions, 27 extraneous tokens, 19 mismatches, two failed predicates and one missing token. Their hints are the generic token hint (85), the end-of-input hint (18), the complete-query hint (11), `Expected '='.` (9), `Expected ',' or '}'.` (8) and the missing `=` hint (1). Every replacement kept its kind, primary span and position in the list. The longest published message fell from 620 to 53 bytes, and the longest replaced fallback is 30 bytes.

The wording is only as specific as the parser's recovery. In the edit `return fo product in products`, the offender is `product` with the complete-query hint, because `return fo` is a complete query. That is accurate, but the typo lies one token earlier. The whitespace-only input that the original review rated poor now reads `Unexpected end of input` with the end-of-input hint, which is still generic. A probe of about 8,000 prefixes and deletions of the corpus and Task 1 sources reached the end-of-input missing-token form twice and never produced a set of three or more literal tokens; the permanent tests cover both reachable forms.

### Performance

The comparison ran on an Apple M2 Max with Go 1.27.4. The baseline binary was built from an archive of `52041372` with the new benchmark file copied in, so both binaries ran identical workloads. Six rounds alternated the order of the two binaries, with `-test.cpu=1 -test.benchmem`, 200 ms per benchmark and three iterations at 64 KiB. Tables give benchstat medians per compile. Times marked ~ showed no significant difference (p ≥ 0.05). The final review fixes changed only the escaping of supplementary characters and which reports receive an expected-token hint. Neither path occurs in these workloads.

The review's object reproduction now allocates less than its repaired control:

| Properties | Original review, open | `52041372`, open | Now, open | Now, closed control |
| ---: | ---: | ---: | ---: | ---: |
| 8 | 0.211 ms, 167,112 B, 2,551 allocs | 80.8 µs, 53,366 B, 768 allocs | 82.5 µs (~), 50,949 B, 716 allocs | 313 µs, 251,818 B, 3,598 allocs |
| 64 | 0.775 ms, 746,944 B, 7,977 allocs | 408 µs, 321,764 B, 3,464 allocs | 351 µs, 213,246 B, 2,750 allocs | 978 µs, 728,025 B, 8,716 allocs |
| 256 | 2.909 ms, 4,379,035 B, 25,681 allocs | 1.97 ms, 2,597,426 B, 12,688 allocs | 1.31 ms, 813,576 B, 9,668 allocs | 3.15 ms, 2,311,212 B, 25,878 allocs |
| 1,024 | 15.372 ms, 39,365,804 B, 96,384 allocs | 14.7 ms, 32,972,726 B, 49,560 allocs | 4.97 ms, 3,123,104 B, 37,322 allocs | 11.9 ms, 8,765,530 B, 94,388 allocs |

The original review used three-sample medians and its own harness. The last three columns come from `BenchmarkUnclosedObjectDiagnostic`. The published message stays at 23 bytes, down from the original 134–9,208. Closed controls did not change.

Each malformed program below has one defect at the end of an expression that grows with the source:

| Construct | 1 KiB | 4 KiB | 16 KiB | 64 KiB | 256 KiB (ad hoc) |
| --- | ---: | ---: | ---: | ---: | ---: |
| Open object | 794 → 386 KB | 7.46 → 1.42 MB | 93.6 → 5.46 MB | 1.41 GB → 21.8 MB | 19.6 GB → 84.5 MB |
| Open array | 1.21 MB → 658 KB | 11.6 → 2.69 MB | 153 → 11.0 MB | 2.36 GB → 45.6 MB | → 183 MB |
| Open call | 1.70 → 1.14 MB | 13.9 → 4.61 MB | 161 → 18.8 MB | 2.39 GB → 80.7 MB | → 327 MB |
| Open nested literal | 1.23 MB → 652 KB | 11.6 → 2.48 MB | 152 → 10.3 MB | 2.35 GB → 42.5 MB | → 171 MB |
| Unexpected token after entries | 1.45 → 1.03 MB | 10.1 → 3.87 MB | 103 → 15.2 MB | 1.45 GB → 59.7 MB | 19.8 GB → 234 MB |
| Operand missing at the end of a `+` chain | 3.10 MB (~) | 12.4 MB (~) | 49.6 MB (~) | 199 MB (~) | → 797 MB |

| Construct | 1 KiB | 4 KiB | 16 KiB | 64 KiB | 256 KiB (ad hoc) |
| --- | ---: | ---: | ---: | ---: | ---: |
| Open object | 793 → 616 µs | 4.23 → 2.22 ms | 32.0 → 8.19 ms | 333 → 30.7 ms | 1.71 s → 115 ms |
| Open array | 1.18 ms → 958 µs | 6.34 → 3.76 ms | 52.1 → 14.9 ms | 309 → 59.5 ms | → 226 ms |
| Open call | 1.69 → 1.45 ms | 8.82 → 5.93 ms | 60.7 → 21.7 ms | 354 → 88.4 ms | → 346 ms |
| Open nested literal | 1.32 → 1.07 ms | 7.11 → 4.17 ms | 55.6 → 15.9 ms | 325 → 63.3 ms | → 241 ms |
| Unexpected token after entries | 1.67 → 1.45 ms (~) | 7.41 → 5.23 ms | 49.2 → 19.3 ms | 331 → 72.7 ms | 1.96 s → 264 ms |
| Operand missing at the end of a `+` chain | 3.73 → 3.67 ms (~) | 14.5 ms (~) | 57.9 → 59.5 ms (~) | 250 → 254 ms (~) | → 1.02 s |

Before the change, each fourfold increase in size multiplied bytes by 9–15 for the first five constructs. After it, bytes and time grow about fourfold, so for these constructs cost grows linearly with the input. The 256 KiB column ran outside `BenchmarkParserDiagnosticInputSize`, three iterations after and one before, and only for two constructs before, because each baseline iteration allocated about 20 GB. The message for the unexpected token fell from 1,078, 4,147, 16,434, 65,584 and 262,195 bytes to 20 bytes at every size. The other messages were already constant (22–41 bytes) after Task 1. The operand chain never reached report construction. Its cost is ANTLR prediction over the chain and did not change. Each valid counterpart showed no significant timing difference and at most 0.03% more bytes. Long argument lists and `+` chains are capped at 1 KiB because the compiler's register-coalescing and concatenation passes are superlinear on valid input (see limitations).

| Workload | Time | Bytes | Allocations | Published message |
| --- | ---: | ---: | ---: | ---: |
| 64 KiB string as an extraneous token | 20.0 → 9.18 ms | 3.44 → 1.91 MB | 444 → 346 | 65,587 → 54 B |
| 64 KiB string inside a failed prediction | 2.71 → 2.32 ms | 811 → 296 KB | 291 → 298 | 38 B, unchanged |
| `LET <64 KiB name> =` | 3.52 → 3.20 ms | 502 → 281 KB | 98 → 102 | 65,581 → 80 B |
| Valid program returning the 64 KiB string | 4.30 → 4.46 ms (~) | 980 KB, unchanged | 65,817 → 65,819 | none |
| Four unexpected-bracket statements (seven diagnostics) | 527 → 490 µs (~) | 368 → 364 KB | 5,505 → 4,457 | 616 → 21 B |
| Eight `1 ** 2` statements | 1.14 → 1.07 ms (~) | 785 → 778 KB | 11,099 → 9,374 | 606 → 20 B |
| Four `** 2` operators after 8 KiB arrays | 122 → 120 ms (~) | 99.5 MB, unchanged | 781,856 → 780,593 | 606 → 20 B |
| Ten Playground editing snapshots through `Analyze` | 60.4 → 59.6 ms (~) | 55.2 MB, unchanged | 723,411 → 721,398 | not measured |
| Existing open array, 4,096 entries | 42.9 → 12.0 ms | 88.2 → 8.24 MB | 114,925 → 90,465 | unchanged |

The existing nested, multiple-error and coordinate benchmarks showed no significant timing difference. Their allocation counts changed by −20% to +4%. The 118 valid compiler benchmarks in `test/benchmarks` showed no significant timing difference (geomean −0.17%). Each compile allocates two more objects for the strategy, which is +0.62% for the smallest program and +0.03% as a geomean. Bytes rose by at most 32 per compile.

#### Profiles

Allocation profiles used `-test.memprofilerate=1` on the same binaries. Shares are of all bytes allocated in each benchmark run.

| Workload | `CommonTokenStream.GetTextFromInterval`, before → after | What remains after |
| --- | --- | --- |
| Open object, 1,024 properties | 60.3% → absent | ANTLR prediction (ATN configurations and prediction contexts, about 55%) and the Task 1 literal validator |
| 64 KiB string inside a failed prediction | 34.2% → absent | The parser's own rune copy of the source (79%) |
| 64 KiB extraneous string | absent → absent | Rune copies of the source (66%), four-fifths of them made by `lexDefaultTokens` and the WAITFOR source checks, and an upper-case copy made by those checks (14%). ANTLR's single display of the token and its escape take 3.6% each. Token-text copies made by `is()` fell from 24% to 0.02%. |
| Operand at the end of a 16 KiB `+` chain | absent → absent | ANTLR prediction (ATN configurations, 45%) |
| Four `** 2` operators after 8 KiB arrays | absent → absent | `lexDefaultTokens` (35%) and the two WAITFOR source checks (18% each) |
| Ten Playground editing snapshots | 0.02% → absent | `lexDefaultTokens` (26%) and the WAITFOR source checks (20%) |

CPU profiles agree: interval text took 16.5% of CPU for the object and 13.5% for the prediction window before, and does not appear after. ANTLR's no-viable-alternative report is no longer a cost; its cumulative share now consists of the Ferret listener that it calls.

#### Commands

```sh
go test -c -o "$scratch/after.test" ./test/integration/compiler
go test -C "$scratch/baseline" -c -o "$scratch/before.test" ./test/integration/compiler
"$binary" -test.run='^$' -test.benchmem -test.cpu=1 -test.benchtime=200ms \
  -test.bench='^(BenchmarkUnclosedObjectDiagnostic|BenchmarkParserDiagnosticLargeToken|BenchmarkParserDiagnosticRepeated|BenchmarkParserDiagnosticSnapshots|BenchmarkParserDiagnosticEdits|BenchmarkIncompleteArrayDiagnostic|BenchmarkDiagnosticCoordinates)$'
"$binary" -test.run='^$' -test.benchmem -test.cpu=1 -test.benchtime=200ms -test.bench='^BenchmarkParserDiagnosticInputSize$/./^(1|4|16)KiB$'
"$binary" -test.run='^$' -test.benchmem -test.cpu=1 -test.benchtime=3x -test.bench='^BenchmarkParserDiagnosticInputSize$/./^64KiB$'
"$bench_binary" -test.run='^$' -test.benchmem -test.cpu=1 -test.benchtime=200ms -test.bench='^BenchmarkCompiler'   # built from ./test/benchmarks
benchstat before.txt after.txt
"$binary" -test.run='^$' -test.bench="$filter" -test.benchmem -test.cpu=1 -test.memprofile="$name.mem" -test.memprofilerate=1
go tool pprof -sample_index=alloc_space -nodefraction=0 -top -cum "$binary" "$name.mem"
```

Use an unanchored size filter with care: `4KiB` also matches `64KiB`.

### Validation

The following checks passed on the final implementation with Go 1.27.4. The repository race, integration and security targets ran through `make test`. Formatting and lint ran on a clean copy of the working sources, which excludes the ignored website snapshot described in the Task 1 section; formatting changed nothing. The fuzz run completed 87,099 executions with two workers and found no new input. Linux/386 validation compiled the packages and test binaries. Hosted CI was outside this run.

```sh
go test -count=1 ./pkg/parser/... ./pkg/compiler/... ./pkg/formatter/... ./test/integration/compiler ./test/spec/...
GOTOOLCHAIN=go1.26.9 go test -count=1 ./pkg/parser/... ./pkg/compiler ./pkg/formatter ./test/integration/compiler
go test ./test/integration/compiler -run '^$' -fuzz '^FuzzParserDiagnosticEdits$' -fuzztime=60s -parallel=2
make test
make fmt
make lint
make compile-32bit
git diff --check
```

The new tests are in the [strategy](../../../pkg/parser/diagnostics/error_strategy_test.go), [bounds](../../../pkg/parser/diagnostics/report_bounds_test.go) and [recognition](../../../pkg/parser/error_strategy_test.go) unit tests and the [compiler integration tests](../../../test/integration/compiler/compiler_diagnostic_bounds_test.go). Every corpus and fuzz input also passes a check that published syntax diagnostics contain no ANTLR report text and stay within the message bound. The benchmarks are in [the bounds benchmark file](../../../test/integration/compiler/compiler_diagnostic_bounds_bench_test.go). Public FQL syntax, the diagnostic representation and the embedding API keep their contracts; only the wording, hint and label of previously raw syntax diagnostics changed. The public documentation does not quote parser report text, so it needs no change.

### Limitations and out-of-scope findings

- **Inline reports quote one token in full.** ANTLR's static `ReportUnwantedToken`, `ReportMissingToken` and `ReportInputMisMatch` read and escape the whole offending token once, which is linear in its length. The listener bounds the report on receipt. Bounding the copy itself would require a copied strategy.
- **Full-source helpers still dominate some malformed inputs.** `lexDefaultTokens` and the WAITFOR source checks re-lex the whole source per candidate. They account for most remaining cost in the large-token, repeated and editing workloads. The original review identified them; they remain separate work.
- **Ambiguity reports.** At this commit, `DiagnosticErrorListener.ReportAmbiguity` still requested interval text for an ambiguity that passed the listener's filters. The Task 2.1 follow-up removes that request.
- **Superlinear valid compilation (found while sizing benchmarks).** A valid `SUM(1, …)` with 16 KiB of arguments takes about 7 s to compile and 64 KiB about 190 s. About 70% of CPU is `RegisterCoalescingPass.buildInterferenceGraph`. A valid `1 + 1 + …` chain takes about 1.7 s at 16 KiB and 32 s at 64 KiB, mostly in `inferConcatAtomType`. This compiler optimization behavior is outside parser diagnostics.
- **Fallback specificity follows recovery.** A fallback names the token where ANTLR's recovery stopped, which can follow the actual mistake: `return fo product …` reports `product`, and `return f(1 2)` reports `(` with the complete-query hint because `return f` is complete. Whitespace-only input remains generic.
- **Other quoted names.** At this commit, semantic diagnostics such as unknown or duplicate variables still quoted whole identifiers. The Task 2.1 follow-up bounds the messages that `pkg/parser/diagnostics` formats.
- **Lexer output (Task 3).** Lexer errors still go to standard error; for example, a dangling template escape prints `token recognition error` lines.

### Self-review

The review checked ANTLR's dispatch and recovery paths, every Ferret caller of the changed helpers, the auxiliary parsers, and the complete diff, and found no change to recognition, classification order, collector limits or source coordinates. It corrected the following:

- Characters above U+FFFF were escaped with a variable number of digits, which was ambiguous and could exceed the test's message bound. They now use `\U` and eight digits, and the bound counts ten bytes per character.
- Reports without an exception received an expected-token hint even when they did not come from inline recovery. Only inline deletion, inline insertion and mismatches use the parser's expected tokens now.
- The fallback forms for a missing token at the end of input, a two-token hint and a missing offender gained tests. No input produced three literal tokens, so the hint is limited to two.
- The differential recognition test regenerates the corpus edits itself and now checks the 115 and 727 counts, so it cannot silently diverge from the compiler test.
- The editing benchmark was renamed `BenchmarkParserDiagnosticSnapshots` to keep it distinct from `BenchmarkParserDiagnosticEdits`.

Earlier passes removed an expression-start hint because ANTLR returns the same broad set after a complete loop expression where `RETURN` is missing, added a guard for a parser that has not entered a rule, and reduced the sizes of the large-input tests for race runs.

## Task 2.1 follow-up

The review of `932cf72e` found four gaps:
- specialized and semantic messages still quoted whole tokens;
- ANTLR's ambiguity report still built interval text;
- a matcher read the elided excerpt as if it were the source;
- the test helper bounded only `Unexpected…` and `Expected…` messages.

This follow-up closes them within the Task 2 architecture. The Task 2 sections above describe `932cf72e`, except for corrected statements about head checks, ambiguity reports and quoted names.

### Source text in published diagnostics

Every message, hint, note and span label that `pkg/parser/diagnostics` formats was audited. These sites quoted unbounded text:

| Site | Quoted text at `932cf72e` | Now |
| --- | --- | --- |
| `match_error_array_ops.go`, both query-string paths | Query dialect identifier | Bounded display. Reached by `doc[~ css()]` and `doc[~ css "x" y]`. |
| `match_error_literals.go`, property hint | Property name | Bounded display. Reached by `RETURN ({ a: })`. |
| `match_error_common.go`, range hint | Range start operand | Fixed example `e.g. 1..10.` The tested paths had printed `e.g. ..10.` |
| `match_error_literals.go`, computed-property hint | Receiver text, twice | Removed as unreachable |
| `match_error_waitfor.go`, token-path group mode | Up to two arbitrary tokens | Removed as unreachable. The source scan validates the mode and classifies every empty group. |
| `handler.go`, name and regex messages | Whole binding names and regular expressions | Bounded display through `textDisplay` |
| `handler.go`, `InvalidToken` and `MissingReturnValue` | ANTLR's token debug string; rule context text | Bounded display of the token |

`textDisplay` applies the escaping and 32-rune limit of `tokenDisplay` to text that a diagnostic receives as a string. These values were already bounded:
- operators and clause keywords, which the vocabulary limits;
- quote characters and closing delimiters;
- expected-token summaries;
- the Task 2 sites;
- the only note, which is constant.

Text used only for classification is never displayed and keeps its full content: `is()`, `tokenText` and the WAITFOR source scan.

Instrumented builds checked reachability across:
- every suite;
- about 8,000 prefixes and deletions of the corpus and Task 1 sources;
- a 120-second fuzz run of 897,793 executions that panicked if either removed branch was reached.

Neither removed branch was reached:
- **Computed-property branch.** It needs an extraneous or mismatched `]` after a consumed `[`. A `[` is followed by a predicted expression, so the parser reports a failed prediction instead, and the "Unclosed computed property expression" branch classifies it.
- **WAITFOR token path.** It needs a consumed `{`, but prediction rewinds before the brace.

Compiler-internal messages still quote whole names once per diagnostic, in `udf_collect.go`, `binding_compiler.go`, `expr_call_compiler.go` and `name_collision_validator.go`. They are outside this subsystem.

### Ambiguity reports

ANTLR's `DiagnosticErrorListener.ReportAmbiguity` passes the interval from the decision's start token to the detection point to `GetTextFromInterval`, then notifies the listeners. Ferret never read that text: the report has no exception, matches no report family, and reaches the fallback.

The listener now formats the report itself as `reportAmbiguity in <rule>: ambigAlts=<alternatives>`, with no excerpt. It keeps the rule-stack filters and the coalescing filter for inexact ambiguities. The embedded `DiagnosticErrorListener` remains part of the exported type.

The parser, compiler, formatter, integration and spec suites sent 6,027 ambiguity callbacks to the listener. All were inexact, none spanned more than 57 tokens, and the filters dropped every one. No FQL program found here passes the filters, so `TestReportAmbiguityDoesNotRequestInterval` calls the listener directly over a 24 KiB input behind probe streams:
- the report requests no interval text and reads no more than a token display;
- an expression-atom context and an inexact coalescing ambiguity stay filtered, while an exact one is reported;
- ANTLR's own listener on the same input does request the text.

The other runtime readers of token intervals are:
- `ReportAttemptingFullContext` and `ReportContextSensitivity`, which the listener already implements as no-ops;
- `ParserATNSimulator` debug output, which is disabled;
- the lexer's token-recognition error text, which belongs to Task 3.

### Recognition text and excerpt limits

| Consumers | Examples | Effect of excerpt limits |
| --- | --- | --- |
| Report family | `isNoAlternative`, `isMissing`, `isMismatched`, `isExtraneous`, `isMissingToken` | Read only the prefix |
| Grammar text | Predicate names, `stringliteral`, `']'` in a mismatch, the `'=>'`/`'{'` expected set | Always within the kept 2,048-byte edge |
| Quoted source | The last word of a failed-prediction excerpt as quote evidence; `COLLECT =`; a trailing LIMIT comma; whole-excerpt `INTO` and `[` | Quote evidence affected; the others read the excerpt's end or its whole short text |

A metamorphic comparison took every corpus, edit and Task 1 source with a syntax diagnostic. It produced 15,844 variants by:
- lengthening string literals with ASCII and multibyte text;
- adding report-like text to strings;
- lengthening identifiers;
- widening whitespace;
- inserting comments before delimiters.

Padding ran from 1 to 200 runes, around the 32- and 64-rune limits. The comparison checked wording (with quoted tokens and padding removed), labels, and spans mapped into each variant. It ran on `52041372` (no limits), on `932cf72e` and on the follow-up:

- **The only defect introduced by the limits** came from the Playground edit that drops the comma before `'$'`. Once that string grew by 63 runes or more, the excerpt's last word became a fragment such as `` css`…xxxx' ``. The quote heuristic read it as an unopened string and reported "Unclosed string literal".
  - **Fix:** the literal matcher now receives the parser and skips its quote heuristics when the failed prediction ends with a complete string literal. A closed string cannot lack a quote. The excerpt limits did not change.
- **After the fix,** the only differences that `52041372` lacks are 14 variants whose lengthened offending token is now quoted with a bounded display. The fix also removes eight older mismatches, in which spaces inside a string changed the excerpt's last word.
- **One remaining difference predates Task 2:** in one edit, whitespace inside a string before a lone quote changes the quote heuristic's result.

`TestParserDiagnosticsAcrossExcerptLimits` applies the same transformations to 15 representative programs at the same limits. The programs exercise the reproduced defect, both quote heuristics, the LIMIT, FUNC and COLLECT clauses, object, array and argument failures, independent errors and report-like string content. The test fails without the fix.

### Published text checks

`checkPublishedSyntaxDiagnostic` runs on every corpus, edit, regression and fuzz input. It now:
- bounds the message, hint, note and every span label of each syntax diagnostic. The bound is a token display (32 runes of at most ten bytes, plus an elision) plus 256 bytes of wording.
- rejects the listener's seed message and hint, and any field that begins with an ANTLR report form: no viable alternative, extraneous, mismatched, `missing … at`, failed predicate, `reportAmbiguity` or token recognition error.
- accepts Ferret messages that quote report-like source text.

`TestPublishedSyntaxDiagnosticCheck` covers both sides with constructed diagnostics and a compiled query that contains report text. `TestParserDiagnosticsQuoteLargeTokensBriefly` now covers 64 KiB values in each of these positions:
- query dialects and property names;
- range operands;
- undefined, redefined and forward-referenced variables;
- duplicate destructuring and MATCH bindings;
- a regular expression with a tab and an accented character;
- string offenders with multibyte and supplementary characters.

### Bounded construction and the remaining exception

- **Excerpt construction is bounded.** Failed-prediction and ambiguity reports read no more of the source than the excerpt limits.
- **Published text is bounded.** Every message, hint, note and label that `pkg/parser/diagnostics` formats quotes at most one bounded token display.
- **ANTLR's inline reports are the exception.** `ReportUnwantedToken`, `ReportMissingToken` and `ReportInputMisMatch` copy and escape the whole offending token once before the listener runs. That cost grows with one token's length, not with an interval. The listener trims the report on receipt and does not copy the token again.

This does not make diagnostic allocations constant. Lexing, prediction, Task 1 validation and the full-source helpers still grow with the input. Some malformed inputs, such as a long `+` chain, cost what ANTLR prediction costs.

### Behavioral comparison with `932cf72e`

The audit compiled 1,616 inputs with Compile and Analyze on both builds:
- the 115 named cases;
- 706 edits not otherwise used by a test;
- both Playground sources;
- 793 inputs used by the compiler diagnostic tests, which include the Task 1, Task 2 and metamorphic cases.

Compile and Analyze agreed on every input. 1,561 inputs were unchanged and 55 changed, with no change to diagnostic counts, kinds, order or spans:

| Change | Inputs |
| --- | ---: |
| Range hint now shows the fixed example | 24 |
| Long name, dialect or regular expression now shown as a bounded display | 19 |
| Lengthened Playground string no longer misread as an unopened string | 12 |

### Performance

The comparison used the same method as Task 2:
- six alternating rounds of a `932cf72e` binary and a follow-up binary, both compiled with the same benchmark file;
- `-test.cpu=1 -test.benchmem`, 200 ms per benchmark, and three iterations at 64 KiB;
- benchstat medians.

A focused test run overlapped round 5, which can only add timing noise. Allocation results are unaffected.

| Workload | `932cf72e` | Follow-up | Published message |
| --- | ---: | ---: | ---: |
| Open object, 1,024 properties | 4.79 ms, 3,123,112 B | 4.80 ms (~), 3,123,118 B | 23 B, unchanged |
| Open object, 64 KiB | 30.1 ms, 21.8 MB | 30.5 ms (~), 21.8 MB | 23 B, unchanged |
| Open array, 64 KiB | 56.2 ms, 45.6 MB | 55.6 ms (~), 45.6 MB | 22 B, unchanged |
| 64 KiB query dialect identifier | 3.44 ms, 507 KB | 3.07 ms, 286 KB | 65,566 → 65 B |
| 64 KiB undefined variable | 3.41 ms, 499 KB | 3.33 ms (~), 352 KB | 65,562 → 61 B |
| 64 KiB extraneous string | 8.75 ms, 1.91 MB | 8.77 ms (~), 1.91 MB | 54 B, unchanged |
| Ten Playground editing snapshots | 57.0 ms, 55.2 MB | 57.0 ms (~), 55.2 MB | not measured |

In the other diagnostic benchmarks, including the repeated errors, nested edits and the 4,096-entry array, every significant allocation change was 0.3% or less. None showed a significant slowdown.

Of the 118 valid compiler benchmarks in `test/benchmarks`, 13 differed significantly in time, all 0.7–2.6% faster, which is within run-to-run noise. Allocation counts did not change. The Task 2 improvements over `52041372` are intact. No ambiguity benchmark was added, because no FQL program reaches an unfiltered ambiguity.

### Validation

The following checks passed on the follow-up with Go 1.27.4:
- **`make test`**, which runs the race, integration and security targets.
- **The changed packages under the race detector**, rerun after formatting reordered three test tables.
- **Formatting and lint**, run on a clean copy of the tracked sources. `make fmt` reordered fields in three test tables; the committed tables use that order.
- **Fuzzing:** a 60-second run with two workers completed 193,189 executions.
- **Linux/386:** validation compiled the packages and test binaries.

Hosted CI runs on the pull request.

```sh
go test -count=1 ./pkg/parser/... ./test/integration/compiler
GOTOOLCHAIN=go1.26.9 go test -count=1 ./pkg/parser/... ./pkg/compiler ./pkg/formatter ./test/integration/compiler
go test ./test/integration/compiler -run '^$' -fuzz '^FuzzParserDiagnosticEdits$' -fuzztime=60s -parallel=2
CGO_ENABLED=1 go test -race -count=1 ./pkg/parser/diagnostics ./test/integration/compiler
make test
make fmt
make lint
make compile-32bit
```

### Self-review

The self-review covered:
- every source-derived string in messages, hints, notes and labels;
- every consumer of recognition text;
- ANTLR's remaining interval readers;
- the filters and exactness handling of ambiguity reports;
- the reachability of the removed branches;
- the assertions of the new tests.

It corrected these problems:
- **The trailing-whitespace walk in `endsWithStringLiteral` had no effective cap.** Its bound was recomputed from the token it was reassigning, so it never stopped a long run of whitespace. The walk now stops after the tail limit.
- **A metamorphic harness defect.** The first version lexed without case folding and renamed keywords as identifiers. It also placed inserted comments inside the following token's span. Both produced false mismatches, which the corrected harness removed.

The excerpt limits, the strategy, the public API and the grammar are unchanged.

### Remaining findings

- **Compile and Analyze disagree on `FUNC f() {A0000000}`.** Compile accepts it, while Analyze reports an undefined variable. The same happens on `52041372`. Fuzzing found it; the input is not committed, because it would fail the existing fuzz target.
- **`expectsKeyword(msg, "in")` always matches**, because every report contains "input".
- **Grammar-text substring checks can match quoted source text.** For example, `has(msg, "stringliteral")` matches a token with that text.
- **Whitespace inside a string before a lone quote changes the quote heuristic**, because it splits the excerpt's last word.
- **Some messages outside this subsystem still quote whole names:** the compiler-internal name messages listed above.
- **Unchanged from Task 2:** the full-source helpers, superlinear valid compilation and Task 3 lexer output.

## Task 3 implementation outcome

Task 3 routes lexical failures into the parser diagnostic pipeline. It was compared with Core at `2fe9804c`, after Task 2.1. The sections above, including their baselines, are unchanged.

### Baseline at `2fe9804c`

| Input | Standard error | Published diagnostics |
| --- | --- | --- |
| ``return `abc\`` and ``return `a\`` | Three `token recognition error` lines for each Compile, Analyze, Format, engine Compile and UAPI Compile | `Unclosed string literal` at `[11,11)` and `[9,9)`, before the backslash. A backtick inserted there or at the end of input does not fix the program. |
| ``LET a = [1 2]\nRETURN `x\`` and ``return ] `a\`` | One and three lines | Only the earlier error. ANTLR is still in recovery mode at the end of input, so the parser never reports the template, and the lexical failure is lost. |
| ``RETURN WAITFOR EVENT `a\`` | Four lines, one of them `line 1:2` in the coordinates of a suffix | `Expected 'IN'` only |

The probe recorded the callbacks for each input. A lexical failure arrives with the `*antlr.BaseLexer` as recognizer, a nil offending symbol and a `LexerNoViableAltException`. `TokenStartCharIndex` is the backslash and `GetCharIndex()` is the input size. ANTLR's recovery then emits EOF, so the tokens are the template's opener and characters followed by EOF. The parser's report has EOF as its offender.

**Which lexical failures exist.** The default lexer mode ends in `UnknownIdentifier: .`, which matches any character, so it cannot fail; malformed text there reaches the parser as tokens. The template mode accepts every character except a backslash with nothing after it. Lexing every string of up to six characters drawn from `` ` \ $ { } a ``, space, newline, `" ' ´ / *` produced 5,229,043 inputs. 101,280 of them failed, every one at a final backslash, with one callback and a one-character interval. Three consequences follow:

- A source has at most one lexical failure.
- Nothing can follow it; any character after a backslash completes the escape.
- ANTLR builds its report from that one-character interval, so message construction outside Ferret is constant.

### Lexer construction and ownership

| Site | Role | Input | Case folding | Listeners before → after | Coordinates |
| --- | --- | --- | --- | --- | --- |
| `parser.New` (compiler Compile and Analyze, formatter, debugger, ferretd, CLI migration) | Authoritative | Source or expression | Case-changing stream | ANTLR console → the operation's listener | Source runes |
| `lexDefaultTokens` (MATCH, array, literal, spread, FOR and assignment matchers) | Inspection | Source | None | None → none | Source runes |
| `waitForEventOperandError`, `waitForEmptyGroupInSource` | Inspection | Source | ASCII upper | ANTLR console → none | Source runes |
| `lexerAtRune` (query dialect span, WAITFOR missing-`IN` span, WAITFOR `EVERY` scan) | Inspection | Suffix | ASCII upper | ANTLR console → none | Suffix runes plus its offset |
| Literal entry validation, query and WAITFOR helper parsers | Inspection parsers over existing tokens | — | — | Parser listeners already removed | Token coordinates |

**Authoritative lexer.** `Parser.AddErrorListener` and `Parser.RemoveErrorListeners` now apply to the lexer as well as the parser. Core, ferretd and the CLI migration tool already remove the listeners and add their own, so they receive lexical failures and stop writing to standard error without code changes. `parser.New` reads no tokens: ANTLR's `SetTokenStream` resets the parser before it attaches the stream. Listeners added after `New` therefore precede every token, including tokens that the Task 1 analyzer later buffers with `Fill()`. Token-stream transformers must not read tokens either. A caller that never removes the listeners keeps ANTLR's console output from both recognizers, as before.

**Inspection lexers.** All inspection lexers are created by `inspectionLexer`, which removes ANTLR's listeners. Each site keeps its source representation; unifying case folding would change classification (see limitations). The two WAITFOR scans keep their own token loops. Calling `lexDefaultTokens` instead would cost two heap allocations per scan, because a returned slice cannot use the stack buffer that Go gives a local `append` loop. Inspection lexers never reach the handler. Because the only failure ends the input, their token sequences are faithful prefixes of the source. A classification made while handling the parser's report of that failure is rejected through the authoritative record described below, whatever helper produced it.

### Integration

The operation's `ErrorListener` receives lexer callbacks through the same `SyntaxError` method. `pkg/parser/diagnostics/lexical_error.go` records the input the lexer skipped as `[TokenStartCharIndex, resume)`. `resume` is the input size when the failed match reached it, and the next character otherwise, as in ANTLR's `Recover`. Classification reads the source, not ANTLR's message:

| Failure | Message | Hint | Label and span |
| --- | --- | --- | --- |
| A backslash that ends the input | `Incomplete escape sequence in template literal` | ``Complete the escape sequence or remove the trailing backslash, then add a closing '`'.`` | `incomplete escape sequence`, on the backslash |
| Any other failure (unreachable in FQL) | `Unexpected character '<first skipped character>'` | `Remove or replace this character.` | `unexpected character`, on the skipped input |

The hint also asks for the closing backtick, because the template is still open when the input ends. A tripwire test fails if the lexer gains another mode or the default mode stops tokenizing a backslash. The diagnostic uses the existing `SyntaxError` kind, the operation's source, the handler's limit and the compiler's and formatter's existing conversion from rune offsets to bytes. Its text is constant, apart from one character shown with `textDisplay`.

**Publication and order.** The handler records a lexical failure as soon as the lexer reports it, so the operation fails even if the parser never reports the template. The lexer reads ahead of the parser, and the Task 1 analyzer can call `Fill()` while handling an earlier report. For that reason, `ErrorHandler.Add` places a diagnostic that starts before a recorded lexical failure ahead of it, keeping the collection's identity and the summary of the error limit last. Without a lexical failure, `Add` appends as before.

**Derivative reports.** When the offending token of a parser report starts at a failure's `resume`, the parser is reporting the token sequence without the skipped input. The listener drops that report's diagnostics whose primary span starts within `[start, resume]`. For a dangling escape those are `Unclosed string literal` before the backslash, `Unexpected end of input` and the like, which repeat the lexical failure with a wrong repair. Repairs that the same report anchors earlier, such as a missing comma in an earlier array entry, are kept. Reports with any other offender are not affected. The rule depends on how ANTLR recovered, not on diagnostic origin, line, overlap or order.

### Before and after

| Source | `2fe9804c` | Now |
| --- | --- | --- |
| ``return `abc\`` | `Unclosed string literal` `[11,11)`, 3 lines on stderr | `Incomplete escape sequence in template literal` `[11,12)` |
| ``return `a\`` | `Unclosed string literal` `[9,9)`, 3 lines | Incomplete escape `[9,10)` |
| ``return `é😀\`` | `Unclosed string literal` `[14,14)`, 3 lines | Incomplete escape `[14,15)` |
| ``LET a = [1 2]\nRETURN `x\`` | Missing comma `[10,10)`, 1 line | Missing comma `[10,10)`, then incomplete escape `[23,24)` |
| ``return ] `a\`` | Unexpected `]` `[7,8)`, 3 lines | Unexpected `]` `[7,8)`, then incomplete escape `[11,12)` |
| ``RETURN [1 2, `a\`` | Missing comma `[9,9)`, 3 lines | Missing comma `[9,9)`, then incomplete escape `[15,16)` |
| ``RETURN WAITFOR EVENT `a\`` | `Expected 'IN'` `[15,20)`, 4 lines | `Expected 'IN'` `[15,20)`, then incomplete escape `[23,24)` |
| ``LET x =\nRETURN `a\`` | Missing value `[7,7)`, then `Unclosed string literal` `[17,17)` | Missing value `[7,7)`, then incomplete escape `[17,18)` |
| ``return `a${1\`` | `Unexpected token '\'` `[12,13)`, no output | Unchanged: the default mode tokenizes the backslash |

The debugger's evaluator collects ANTLR's messages through its own listener. For ``"`a\"`` its error now begins with `line 1:3 token recognition error at: '\'`, followed by the parser's report, and nothing reaches standard error.

### Output isolation

A child process runs Compile, Analyze, Format, the engine's Compile and UAPI Compile on:

- both reproductions;
- an independent error followed by an escape;
- valid controls;
- inputs that reach both WAITFOR scans, all three suffix lexers and four `lexDefaultTokens` matchers.

The child checks each operation's diagnostics, and that malformed input yields no program, plan or formatted output. The parent requires an empty standard error. A second child in `pkg/parser` parses the reproduction after `RemoveErrorListeners` and must write nothing. Its control keeps the default listeners and must write ANTLR's line, which shows the check can see the output. Child processes avoid replacing `os.Stderr` in a test process that may run tests in parallel or under the race detector.

| Probe of 31 inputs (24 lexical failures, 7 controls), five operations each | `2fe9804c` | Now |
| --- | ---: | ---: |
| Operations that wrote to standard error | 120 of 155 | 0 |
| Lines written | 340 | 0 |

### Behavioral comparison with `2fe9804c`

The comparison compiled and analyzed 1,650 inputs on both builds:

- the 115 named cases;
- 706 generated edits not otherwise used by a test;
- both Playground sources;
- 827 inputs logged from every `diagnosticsForEdit` call in the compiler diagnostic tests, including the Task 1, Task 2, Task 2.1 metamorphic and fuzz seed cases and the new lexical cases.

It compared kind, message, hint, note, labels, spans and order. Compile and Analyze agreed on every input in both builds, and no input changed acceptance. 1,625 inputs were unchanged. All 25 changed inputs end in a template backslash:

| Change | Inputs |
| --- | ---: |
| Derivative parser report replaced by the lexical diagnostic at the backslash | 18 |
| Earlier independent errors kept; lexical failure newly published after them | 7 |
| Any other change, lost diagnostic or regression | 0 |

The two named cases are `tplbackslash` and `failtpl`, which the original review rated poor. In the 64 KiB valid-prefix case, an `Unexpected end of input` at EOF became the incomplete escape on the backslash before it. The known `FUNC f() {A0000000}` disagreement was not among these inputs and is unchanged.

### Performance

The comparison ran on an Apple M2 Max with Go 1.27.4. It used a binary built from an archive of `2fe9804c` with the new benchmark file added, and one built from this branch. Six rounds alternated the two binaries with `-test.cpu=1 -test.benchmem` and 200 ms per benchmark; tables use benchstat medians.

The machine was noisy, with time intervals of ±19% to ±200%. Benchstat found no significant time difference in any diagnostic benchmark. In the 117 valid compiler benchmarks of `test/benchmarks`, three timings differed significantly, all faster, which is noise. Allocation counts are deterministic. The figures below come from the final code; a late change touched only the WAITFOR scans' allocations.

| Workload | Bytes per compile | Allocations | Diagnostics | Longest message |
| --- | ---: | ---: | ---: | ---: |
| ``RETURN `abc\`` | 34,577 → 34,736 | 493 → 493 | 1 → 1 | 23 → 46 B |
| ``LET a = [1 2]\nRETURN `x\`` | 27,281 → 27,584 | 306 → 311 | 1 → 2 | 32 → 46 B |
| 64 KiB template ending in a backslash | 1,410,347 → 1,410,482 | 460 → 457 | 1 → 1 | 23 → 46 B |
| 64 KiB of string and template entries, then a dangling escape | 87,840,880 → 87,840,424 | 880,487 → 880,477 | 1 → 1 | 23 → 46 B |
| Valid counterparts of the above | +80 to +88 | +1 | 0 | — |
| Ten Playground editing snapshots through `Analyze` | 55,164,856 → 55,175,038 | 721,397 → 721,400 | 0 | — |

**Cost on valid programs.** A compile now makes one more allocation, the lexer's listener slice, and about 88 more bytes, which includes the new parser, listener and handler fields. In the valid compiler suite, every significant allocation change was that constant: at most 0.40% of bytes and 0.31% of allocations. `BenchmarkCompilerCompileUdfMemberStatements_None` once reported 1.45 million allocations instead of 145,000. Its first compile builds ANTLR's prediction cache and takes about 182 ms in both binaries, and when it exceeded the 200 ms budget, the harness reported that single iteration. With a fixed 20 iterations, both binaries made 145,096 to 145,098 allocations in about 12 ms.

**Cost on malformed programs.** The published message is the 46-byte constant at every size. A 64 KiB template ending in a backslash costs about 2.3 times its valid control, in both builds:

- Rune copies from `antlr.NewInputStream` account for 61% of its bytes and ASCII-uppercased copies for 17%. They come from the inspection helpers that lex the whole source again: the WAITFOR scans, the spread and array scans, and others.
- The lexical path itself does not appear in the profile.
- ANTLR's own lexer report copies one character.

#### Commands

```sh
go test -C "$baseline" -overlay="$scratch/overlay.json" -c -o "$scratch/before.test" ./test/integration/compiler
go test -c -o "$scratch/after.test" ./test/integration/compiler
"$binary" -test.run='^$' -test.benchmem -test.cpu=1 -test.benchtime=200ms \
  -test.bench='^(BenchmarkLexicalDiagnostic|BenchmarkUnclosedObjectDiagnostic|BenchmarkParserDiagnosticEdits|BenchmarkParserDiagnosticSnapshots|BenchmarkDiagnosticCoordinates|BenchmarkParserDiagnosticRepeated|BenchmarkParserDiagnosticLargeToken|BenchmarkIncompleteArrayDiagnostic)$'
"$binary" -test.run='^$' -test.benchmem -test.cpu=1 -test.benchtime=200ms -test.bench='^BenchmarkParserDiagnosticInputSize$/^object$/^(1|4|16)KiB$'
"$valid_binary" -test.run='^$' -test.benchmem -test.cpu=1 -test.benchtime=200ms -test.bench='^BenchmarkCompiler'   # built from ./test/benchmarks
"$valid_binary" -test.run='^$' -test.benchmem -test.cpu=1 -test.benchtime=20x -test.bench='^BenchmarkCompilerCompileUdfMemberStatements_None$'
benchstat before.txt after.txt
"$binary" -test.run='^$' -test.bench='^BenchmarkLexicalDiagnostic$/^template$/^64KiB$/^open$' -test.benchtime=40x -test.memprofile=template.mem -test.memprofilerate=1
```

### Validation

The following passed on the final implementation with Go 1.27.4, unless noted:

- **The suites below**, and the same packages on Go 1.26.9.
- **`make test`**, which runs the race, integration and security targets. It ran before the last two changes: the WAITFOR scans went back to their own token loops, and a test loop was rewritten for lint. Both are behavior-neutral, and the affected packages were rerun under the race detector afterwards.
- **Fuzzing:** two 60-second runs with two workers completed 40,050 and about 113,000 executions with no failure. Throughput fell as the fuzzer reached expensive inputs.
- **Formatting and lint**, on a clean copy of the tracked and new files.
- **Linux/386**, which compiled the packages and test binaries.

Hosted CI runs on the pull request.

```sh
go test -count=1 ./pkg/parser/... ./pkg/compiler/... ./pkg/formatter/... ./pkg/debugger/... ./uapi . ./test/integration/compiler ./test/integration/formatter ./test/spec/...
GOTOOLCHAIN=go1.26.9 go test -count=1 ./pkg/parser/... ./pkg/compiler ./pkg/formatter ./pkg/debugger ./uapi . ./test/integration/compiler
CGO_ENABLED=1 go test -race -count=1 ./pkg/parser/... ./pkg/formatter/... ./pkg/debugger/... ./uapi . ./test/integration/compiler ./test/integration/formatter
go test ./test/integration/compiler -run '^$' -fuzz '^FuzzParserDiagnosticEdits$' -fuzztime=60s -parallel=2
make test
make fmt
make lint
make compile-32bit
git diff --check
```

The new tests are:

- [parser listener and lexer grammar tests](../../../pkg/parser/lexer_listener_test.go);
- [lexical diagnostic and handler unit tests](../../../pkg/parser/diagnostics/lexical_error_test.go);
- [compiler integration tests](../../../test/integration/compiler/compiler_lexical_diagnostic_test.go) and [benchmarks](../../../test/integration/compiler/compiler_lexical_diagnostic_bench_test.go);
- [public output isolation test](../../../lexical_output_public_test.go);
- added cases in the formatter coordinate, UAPI projection and debugger evaluation tests, and two fuzz seeds.

Every regression test except the controls and the concurrency test fails on `2fe9804c`. Public FQL syntax, the diagnostic kinds and the representation keep their contracts. The public documentation names neither parser listeners nor this message, so it needs no change. ferretd and the CLI migration tool need no change.

### Limitations and new findings

- **Unreachable cases.** A source cannot contain two lexical failures, or one followed by more input. The tests demonstrate this and do not exercise those cases.
- **Inspection lexers still fold case differently.** `lexDefaultTokens` lexes the raw source, so lowercase keywords become identifiers. The WAITFOR and suffix lexers uppercase ASCII only. The main lexer folds Unicode lookahead, which maps `ſ` to `S`. Aligning them changes classification and belongs with the remaining matcher work.
- **Full-source rescans.** The inspection helpers still dominate the cost of malformed input, as in Task 2.
- **ANTLR report construction.** ANTLR still builds its one-character report before calling the listener. Ferret does not read it.
- **Runtime coupling.** The listener relies on ANTLR passing its `*antlr.BaseLexer`. `TestNewReadsNoTokens` fails if a runtime upgrade changes that.
- **Intentional output is unchanged.** Callers that keep ANTLR's default listeners still get console output from both recognizers. Debugger evaluation errors remain ANTLR-formatted text.
- **Benchmark harness finding.** A benchmark whose first compile builds ANTLR's prediction cache can report that single iteration when the machine is slow. `BenchmarkCompilerCompileUdfMemberStatements_None` showed this.
- **Unchanged from Task 2.1:** the `FUNC f() {A0000000}` Compile/Analyze disagreement, `expectsKeyword(msg, "in")`, grammar-text substring checks, the whitespace-sensitive quote heuristic and compiler-internal name messages.

### Self-review

The review covered:

- recognizer dispatch;
- the failure range against ANTLR's `Recover`;
- the reach of the derivative rule, including the Task 1 problems anchored earlier in the same report;
- re-entrant `Fill()` and the ordering of publication;
- the error limit and the collection's identity;
- every lexer construction site and the inputs that reach each inspection site;
- coordinate conversion, published text bounds and concurrency;
- the complete diff and documentation.

It corrected these problems:

- **A dropped comment.** `make fmt` reordered the listener's fields and dropped an existing comment on the embedded ANTLR listener. The comment is restored, and the field order is stable.
- **Extra allocations in the WAITFOR scans.** Folding their token loops into `lexDefaultTokens` added two heap allocations per scan. A loop whose slice is returned cannot use the stack buffer Go gives a local `append` loop. The scans keep their loops and only switch to `inspectionLexer`.
- **Needless rebuilds.** The handler rebuilt its collection even when appending; it now rebuilds only to insert.
- **Lint.** A test lexing loop had an empty body.

## Task 3.1 — Lexer ownership and diagnostic integration

The review baseline is `23e75686` on PR #1074. The following audit and measurements describe the initial integration at `6f813492`. See [the subsequent review fixes](#review-fixes-after-6f813492) for the updated listener contract, validation and measurements.

### Auxiliary lexer consumer audit

| Consumer | Evidence used and failure handling |
| --- | --- |
| MATCH separator, array separator, missing spread operand | `lexDefaultTokens` uses raw source. These matchers require real arrows, entries, separators or closers. A truncated token list ends the search and cannot create those witnesses. |
| FILTER assignment, FOR variable, quoted-literal insertion | The same raw scan locates the assignment operator and its target, tokens around the FOR header, or identifiers preceding a quote on its line. The end of the list bounds inspection. It does not validate a complete expression. |
| Empty WAITFOR group and missing operands | One ASCII-folded full-source stream retains mode transitions and original rune coordinates. An actual pair of braces proves an empty group. EVENT and IN, real statement boundaries, and the event operand's tokens establish which part is missing. A template opener necessarily precedes a failed escape, so a skipped backslash cannot make a present operand disappear. |
| WAITFOR missing-IN location | The existing rule validator parses an independent cursor over those buffered tokens. A recovery-free expression followed by a **real** token establishes the insertion anchor. EOF, recovery or an incomplete operand uses the EVENT token. A later malformed template can coexist with a proven earlier anchor. An IN inside template interpolation cannot stand in for the outer delimiter. |
| WAITFOR EVERY | The scan examines the same tokens through at most 16 default-channel tokens beyond the offender. Template text and interpolated expressions retain their lexical roles. Restarting a suffix lexer at a backtick opener used to let text spelling EVERY become a clause keyword. |
| QUERY dialect literal | A real USING token establishes the suffix's starting mode. An authoritative buffered string token supplies a complete span directly. The template fallback uses a silent lexer recorder for the first skipped rune and a local parser recovery recorder. A real, recovery-free closer before the first skipped rune proves the full span. Otherwise the opener proves the independent dialect error. An unclosed single or double quote uses only a contiguous real-token prefix. Suffix runes are rebased once before publication. |
| Literal entry and expression validation | Bounded cursors share already buffered tokens and retain their original coordinates. They start no lexer. An artificial EOF bounds the rule being tested. It does not certify successful tokenization of the containing source. |

The main lexer retains its case-changing character stream. Raw and ASCII-folded inspection paths retain their existing case policies. Auxiliary listeners publish no diagnostics. Lexer grammar and dependencies are unchanged.

### Low-level parser compatibility

Before PR #1074, `AddErrorListener` and `RemoveErrorListeners` applied only to the parser. During alpha they now apply to both recognizers, giving embedders ownership of lexical failures. A lexer callback receives ANTLR's base lexer and a nil offending symbol. Parser callbacks receive an ANTLR parser and its offending token. Custom listeners that cast either argument unconditionally must distinguish the recognizer first. Keeping the defaults preserves ANTLR console output.

Transformers still run synchronously in the order supplied to `New`. A lazy caller installs its listeners after construction and before `Program`, `Expression`, `AtEOF`, or reading a captured stream. For eager consumption, obtain the original token source as `antlr.Lexer` in the first transformer, remove its console listener and install the desired listener before reading. After `New` returns, remove both recognizers' listeners and add the desired listener once. Earlier events were delivered during construction. The [executable example](../../../pkg/parser/example_test.go) buffers the complete stream and observes its lexical error before parsing.

Core's compiler and formatter wrap the stream lazily. The accessible ferretd workspace document parser and CLI migration parser use the same tracking wrapper and install the shared listener before parsing. They can keep their existing calls. The sibling assessment covered source usage. The tests below exercised Core.

### Reconciliation and debugger results

A callback trace for `RETURN WAITFOR EVENT 'ready' IN` followed by a template ending in a backslash identified EVENT as the parser offender. Its classified repair requested a closing backtick at the backslash. Closing the template made the program valid. Requiring the parser offender to be EOF therefore retained a duplicate. The listener now checks the actual repair at publication, after any re-entrant token buffering, using the recorded end of the terminal escape. A closing backtick there and a generic unexpected EOF repeat the lexical repair. Other delimiters, a specific expected token, or an earlier insertion retain their own meaning.

The listener needs one rune offset for this grammar. The handler separately tracks **admitted** lexical diagnostics to maintain insertion order. It keeps the collection object held by callers, rebuilding the small backing collection only for a middle insertion. Lexical errors take a normal slot. The limit summary remains last and a full handler admits no further diagnostics. Real parser tests exercise lazy and prefilled streams at limits one, two and three.

| Input or defect | Review baseline | Follow-up |
| --- | --- | --- |
| WAITFOR source operand ending in a template escape | Incomplete escape and unclosed string at the same backslash | One incomplete escape. Closing the template repairs the program. |
| Missing comma in an array before an unfinished template | Missing comma, then incomplete escape | Both remain. Each single repair removes only its own diagnostic. |
| QUERY dialect consisting of an opening backtick, `css` and a terminal backslash | Invalid dialect covered the recovered prefix `[44,48)` in the LET/QUERY fixture | Invalid dialect on the opener `[44,45)`, plus the escape at `[48,49)`. Closing the template restores its full invalid-dialect span. |
| Debugger template consisting of an opening backtick, `a` and a terminal backslash | Raw lexer recognition report and parser recovery text | `line 1:3 Incomplete escape sequence in template literal` |
| Debugger `[1 2, 3 4]` | ANTLR recovery text | Two missing-comma diagnostics, in order, at character columns 3 and 8. |
| Debugger `F(1,` and `(missing +` | ANTLR recognition text | Unclosed function call and missing right-hand expression, respectively. |

Debugger evaluation keeps its standalone grammar entry, safe expression subset, cancellation and runtime error wrapping. It defers source and diagnostic allocation until an actual recognition failure. An optional history on the shared listener can be reconstructed from buffered tokens at the parser cursor, avoiding tracking every speculative consume on successful evaluations. Native and portable callers continue to receive debugger text for syntax failures. The existing trailing-input category still applies where the expression rule returns a prefix, including `F(1` and `1 +`. An expression with a parse error or trailing input never reaches evaluation.

### Qualification against `23e75686`

The compiler integration suite exercised the 115 named cases, 727 generated edits, Playground reproductions and Task 1–3 regressions, including the Task 2.1 repair variants. A temporary overlay recorded a hash of each input and its complete serialized diagnostic sequence at the return from `diagnosticsForEdit`. That helper runs Compile and Analyze twice, checks acceptance and diagnostic equality, and verifies order, text bounds and UTF-8 byte spans.

The baseline recorded 1,737 calls on 1,650 distinct inputs. The follow-up recorded 1,746 calls on 1,658 distinct inputs. All 1,650 baseline inputs were present, with identical acceptance. Of those, 1,649 had identical diagnostics. The sole change was the QUERY opener span shown above. The new WAITFOR duplicate regression was reproduced separately on the baseline. Subprocess tests checked stdout and stderr for Core entry points, including the debugger and malformed QUERY, and separately exercised intentional low-level console output. The race suite includes concurrent compilation and analysis of distinct sources.

The following checks passed on Go 1.27.4. Formatting, lint and Linux/386 compilation used a copy of the working sources without the ignored website snapshot. Formatted Go files matched the submitted files. The two final fuzz runs completed 30,384 compiler edits and 53,322 lexer inputs, respectively.

```sh
make fmt
make lint
make test
make compile-32bit
go test ./test/integration/compiler -run '^$' -fuzz '^FuzzParserDiagnosticEdits$' -fuzztime=60s -parallel=2
go test -run '^$' -fuzz '^FuzzLexerRecognitionBoundary$' -fuzztime=30s -parallel=2 ./pkg/parser
git diff --check
```

### Performance against `23e75686`

Both revisions used the same benchmark sources and Go toolchain on an Apple M2 Max. Each benchmark ran once per round with one CPU and a 200 ms measurement interval. Six rounds alternated which revision went first. The table reports medians, with baseline on the left. Timing varied appreciably between rounds. Benchstat found significant time reductions for the two malformed template sizes, missing IN and EVERY with the 32 KiB tail. The successful compilation and debugger timings were inconclusive.

| Workload | Time/op | Bytes/op | Allocs/op |
| --- | ---: | ---: | ---: |
| Successful variable bindings | 2.89 → 2.73 ms | 2.055 → 2.055 MiB | 28,718 → 28,718 |
| Successful WAITFOR EVENT | 867 → 819 µs | 614.2 → 614.2 KiB | 8,686 → 8,686 |
| Valid template, 64 KiB | 3.93 → 3.88 ms | 599.2 → 599.1 KiB | 280 → 280 |
| Malformed template, 1 KiB | 197 → 173 µs | 56.91 → 48.48 KiB | 457 → 433 |
| Malformed template, 64 KiB | 9.33 → 7.73 ms | 1,377.7 → 968.2 KiB | 458 → 434 |
| Missing IN | 28.1 → 25.1 µs | 15.58 → 13.77 KiB | 233 → 207 |
| EVERY with 32 KiB tail | 3.13 → 2.17 ms | 1,107 → 631 KiB | 4,069 → 3,976 |
| QUERY dialect, complete template | 46.4 → 46.1 µs | 21.45 → 21.52 KiB | 383 → 388 |
| QUERY dialect, terminal escape | 41.2 → 42.7 µs | 18.72 → 18.77 KiB | 348 → 352 |
| Unclosed object, 1,024 entries | 5.43 → 5.39 ms | 2.978 → 2.978 MiB | 37,326 → 37,324 |
| Debugger value | 3.59 → 3.55 µs | 2.93 → 2.94 KiB | 48.5 → 48.5 |
| Debugger incomplete call | 29.2 → 38.2 µs | 26.28 → 35.97 KiB | 252 → 362 |
| Debugger terminal escape | 30.5 → 51.5 µs | 26.38 → 38.40 KiB | 319 → 569 |

The extra QUERY allocations are local to validating a dialect template. WAITFOR saves a repeated full-source scan. The 8-, 256- and 1,024-entry malformed-object workloads retained the bounded construction behavior. Successful debugger evaluation and trailing-input rejection showed no significant allocation difference. On actual debugger syntax failures, constructing and rendering Ferret diagnostics added 110 allocations for the incomplete call and 250 for the terminal escape.

For each revision the benchmark binaries were built with `go test -c -o valid ./test/benchmarks`, `go test -c -o compiler ./test/integration/compiler` and `go test -c -o debug ./pkg/debugger`. The following are the invocations for one round, using those binaries. Benchstat compared all six samples.

```sh
set -- '-test.run=^$' -test.cpu=1 -test.benchmem -test.benchtime=200ms
./valid "$@" '-test.bench=^BenchmarkCompilerCompile(VarBindings|WaitForEvent)_Full$'
./compiler "$@" '-test.bench=^BenchmarkLexicalDiagnostic$/^(escape|independent)$'
./compiler "$@" '-test.bench=^BenchmarkLexicalDiagnostic$/^(template|literals)$/^1KiB$'
./compiler "$@" '-test.bench=^BenchmarkLexicalDiagnostic$/^template$/^64KiB$'
./compiler "$@" '-test.bench=^BenchmarkDiagnosticCoordinates$/^ASCII$/^(Query|Every|MissingIn|EveryTrailing32KiB)$'
./compiler "$@" '-test.bench=^BenchmarkUnclosedObjectDiagnostic$/^(8|256|1024)$/^open$'
./compiler "$@" '-test.bench=^BenchmarkQueryDialectTemplateInspection$'
./debug "$@" '-test.bench=^BenchmarkEvaluateExpression$'
```

### Final self-review and remaining limits

The second pass covered the complete PR from its base, including the original handler, API projections and output checks. It traced authoritative and auxiliary callbacks through eager and lazy buffering, admission at the error limit, stable collection identity, rune-to-byte projection and debugger error wrapping. It also checked the first skipped rune, parser recovery tokens and the cursor that supplies a missing-IN location. Review fixes narrowed suppression to insertion repairs, stopped WAITFOR keyword inspection from crossing a template interpolation boundary, and moved debugger history work off successful evaluations. Tests exercise the counterexamples and the final checks and measurements above include these fixes.

The grammar probe checks the exact interval ANTLR reads for the lexical report. Tests and fuzzing also require every observed recognition failure to be a single final template backslash, with EOF following it. A grammar or runtime change that admits another kind of failure requires reconsidering the one-offset reconciliation rule. Full-source inspection costs and the previously recorded semantic disagreement on `FUNC f() {A0000000}` remain outside this task. The parser and debugger maintainer guides and the exported Go documentation now describe ownership and debugger text. Public FQL syntax and the public diagnostic representation retain their existing contracts.

### Review fixes after `6f813492`

A lazy transformer can replace the token stream or call `SetTokenSource` on the existing stream. In both cases the parser now registers and removes listeners on the lexer exposed by the final stream. If a token source hides its lexer, listener methods continue to reach the original lexer. A transformer hiding a replacement owns that lexer's listeners. An eager transformer must configure the lexer it reads before its first read. The subprocess tests exercise both replacement forms, an opaque wrapper around the original, caller-installed listeners and the default console behavior.

The compiler, formatter and debugger supply a common token buffer directly or through the tracking stream. WAITFOR and QUERY now use the original token types and absolute rune positions for validation. A speculative parser receives a separate cursor only after the lexer has finished filling the buffer. This preserves Unicode case folding inside interpolation and keeps syntax recovery local. The source-only matcher retains its silent lexical inspection and suffix offset conversion. For WAITFOR, the backwards search skips completed interpolations and can still select an inner wait at its closing brace.

| Reproduction | At `6f813492` | With the review fixes |
| --- | --- | --- |
| A valid nested WAITFOR in the event name or source, followed by outer `EVERY 1s` | Unexpected-token reports on the valid outer `IN` and on `EVERY` | One unsupported-clause diagnostic on `EVERY`. Removing the clause compiles. An invalid inner clause is still diagnosed inside the interpolation. |
| `` RETURN QUERY `.x` IN @doc USING `x${falſe}` `` | Invalid dialect covers only the opening backtick at bytes `[32,33)` | Invalid dialect covers the complete template at `[32,44)`. |
| `` RETURN WAITFOR EVENT `x${falſe}` @source `` | Missing `IN` highlights `EVENT` at `[15,20)` | The anchor is `@` at `[34,35)`. Inserting `IN` compiles. |
| Debugger `EvaluateFrame` on `F(1,` followed by 64 newlines | `line 65:1 Unexpected end of input` | `line 1:5 Unclosed function call`, including with 65 trailing comments. The insertion stays after the comma. |

The debugger regression exposed two lookbehind limits. Reconstructing recent history counted hidden tokens, as did the expression matcher when seeking the opener and callee. Both now count significant tokens within the existing 64-token budget. The lexer-mode guard initializes the generated lexer through its own probe and passes by itself and under shuffled package order.

The final corpus recorded 1,762 Compile/Analyze comparisons across 1,671 distinct sources. All 1,658 sources shared with `6f813492` produced identical serialized diagnostics. All 1,650 sources shared with `23e75686` retained their acceptance and 1,649 retained identical diagnostics. The one difference is the previously documented opener-only span for the dialect ending in a backslash. The new fixtures separately assert the repaired diagnostics, byte spans, accepted edits, and debugger character coordinates.

The isolated grammar guard, shuffled parser tests, focused race checks and the repository targets below passed with Go 1.27.4. The final compiler and lexer fuzz runs completed 31,375 and 3,841 executions, respectively. Formatting, lint and Linux/386 compilation used a copy of the tracked sources. A checksum comparison verified that all formatted Go files matched the submitted tree.

```sh
go test ./pkg/parser -run '^TestOnlyTemplateModeCanFailToLex$' -count=1
go test ./pkg/parser -shuffle=on -count=1
go test -race . ./pkg/parser/diagnostics ./pkg/parser ./pkg/debugger -count=1
make fmt
make lint
make compile-32bit
make test
go test ./test/integration/compiler -run '^$' -fuzz '^FuzzParserDiagnosticEdits$' -fuzztime=60s -parallel=2
go test -run '^$' -fuzz '^FuzzLexerRecognitionBoundary$' -fuzztime=30s -parallel=2 ./pkg/parser
git diff --check
```

The [benchmark commands above](#performance-against-23e75686) ran in six alternating rounds on the same Apple M2 Max with Go 1.27.4. The table gives medians for the newly paired comparison from `6f813492` to the review fixes. Benchstat compared the six samples in each group.

| Workload | Time/op | KiB/op | Allocs/op |
| --- | ---: | ---: | ---: |
| Malformed template, 64 KiB | 7.49 → 6.31 ms | 968.2 → 558.2 | 434 → 400 |
| WAITFOR missing IN | 25.05 → 21.44 µs | 13.77 → 10.92 | 207 → 175 |
| WAITFOR EVERY with 32 KiB tail | 2.19 → 1.53 ms | 631.2 → 411.0 | 3,976 → 3,928 |
| QUERY dialect, complete template | 46.45 → 39.50 µs | 21.51 → 17.65 | 387.5 → 327.5 |
| QUERY dialect, terminal escape | 41.19 → 39.31 µs | 18.77 → 18.27 | 351.5 → 346.5 |
| Debugger terminal escape | 51.71 → 44.25 µs | 38.40 → 33.83 | 569 → 496 |

Successful variable-binding and WAITFOR compilations retained 28,718 and 8,686 allocations, respectively. The valid 64 KiB template retained 280 allocations and used eight more bytes per operation. Benchstat found no significant timing change for those three workloads, the 1,024-entry malformed object or the incomplete debugger call. The original `23e75686` measurements for the malformed 64 KiB template were 9.33 ms, 1,377.7 KiB and 458 allocations.

The final PR review traced lexer registration, token buffering during error publication, speculative cursor isolation, repaired-source acceptance and debugger evaluation. It found the additional raw-token limit between a callee and its opener. The public debugger regression with 65 intervening newlines covers that correction. The grammar, public diagnostic types and debugger error categories retain their existing contracts. The source-only fallback still uses ASCII folding, and a transformer hiding a replacement lexer is responsible for configuring it.

### Review fixes after `666bec00`

The parser listener identifies a repeated template escape repair by its
classification and insertion span. The terminal escape suppresses a
closing-backtick insertion or a generic EOF report at the escape boundary.
The shared inspection lexer remains silent, and speculative validation over a
live parser's buffer still uses a separate cursor.

WAITFOR inspection now follows matching delimiters in parentheses, arrays,
objects, and templates. Inner polling clauses retain their scope, and the
lookahead budget counts tokens at the enclosing event wait's level. If the
outer wait has its own `EVERY`, the unsupported-clause report highlights
that token, including after a long operand. If the outer `TIMEOUT`
has no value, the report highlights `TIMEOUT`. An inner event wait ending
with `IN` before an enclosing closer highlights its own `IN`. A proven
event name also lets syntax analysis ignore a later recovery callback on
that name's closer when the source is missing.

The compiler integration fixtures assert one diagnostic with the relevant
byte span and exercise the repaired query through both Compile and Analyze.
The debugger's syntax listener remains lazy and its error text keeps
one-based character columns.

An Analyze comparison against `666bec00` covered 1,148 distinct fixture and
edited inputs. Acceptance matched in all cases. Four serialized diagnostic
results changed, all involving outer WAITFOR clauses or recovery callbacks.
The final lexer and compiler fuzz runs completed 7,461 and 65,840 executions.
An earlier run found a Compile/Analyze disagreement on
`FUNC f() {RETUR%A0}`, which also reproduces at `666bec00`.

Six alternating benchmark rounds compared `666bec00` with the review fixes
on an Apple M2 Max with Go 1.27.4. Benchstat detected no significant timing
changes. Valid compiler and debugger workloads showed no significant allocation
changes. Selected medians are below.

| Workload | Time/op | KiB/op | Allocs/op |
| --- | ---: | ---: | ---: |
| Valid WAITFOR EVENT | 822.1 → 801.3 µs | 614.2 → 614.2 | 8,686 → 8,686 |
| Missing IN | 21.05 → 20.76 µs | 10.93 → 10.93 | 176 → 176 |
| EVERY with a 32 KiB tail | 1.527 → 1.497 ms | 411.0 → 410.8 | 3,928 → 3,905 |
| QUERY dialect with a terminal escape | 39.87 → 39.53 µs | 18.86 → 18.85 | 348.5 → 348 |
| Malformed 64 KiB template | 6.265 → 6.210 ms | 558.0 → 558.0 | 400 → 396 |
| Debugger value | 3.459 → 3.351 µs | 2.956 → 2.950 | 48.5 → 48 |
| Debugger terminal escape | 42.59 → 43.29 µs | 33.83 → 33.79 | 496 → 491 |

The binaries came from `go test -c -o valid ./test/benchmarks`,
`go test -c -o compiler ./test/integration/compiler`, and
`go test -c -o debug ./pkg/debugger` for each source tree. Each benchmark
invocation ran once per round on both trees. Benchstat compared the
resulting six samples per side.

```sh
set -- '-test.run=^$' -test.cpu=1 -test.benchmem -test.benchtime=200ms
./valid "$@" '-test.bench=^BenchmarkCompilerCompile(VarBindings|WaitForEvent)_Full$'
./compiler "$@" '-test.bench=^BenchmarkDiagnosticCoordinates$/^ASCII$/^(Every|EveryTrailing32KiB|MissingIn)$'
./compiler "$@" '-test.bench=^BenchmarkLexicalDiagnostic$/^(escape|independent)$'
./compiler "$@" '-test.bench=^BenchmarkLexicalDiagnostic$/^template$/^(1|64)KiB$'
./compiler "$@" '-test.bench=^BenchmarkQueryDialectTemplateInspection$'
./debug "$@" '-test.bench=^BenchmarkEvaluateExpression$'
benchstat before-paired.txt after-paired.txt
```

## Task 4.1 — Compile and Analyze semantic consistency

### Baseline and root causes

The public compiler API probe ran on GitHub main at
`9d94d9db8f41b4340bcf3af389c0f5ee062817b8` with Go 1.27.4. The source
named `probe.fql` contained this program.

```fql
FUNC f() {
    A0000000
}
```

Default, Basic, and Full compilation returned no error and published one
implicit `RET` with no UDF metadata. None and debug returned no program and
reported a `NameError` on bytes `[15,23)` with the label “undefined variable.”
Analyze returned the same diagnostic with a partial snapshot in every
configuration. The snapshot retained the function declaration, the unresolved
token, and its unknown expression type. There was no definition or reference
at the unresolved token. Appending `RETURN f()` made every configuration reject
the program.

Both APIs call the same frontend after parsing. Previously, the UDF catalog
pruned functions from both code emission and lexical lookup at Basic and Full
before capture analysis and function lowering. As a result, the undefined
identifier never reached normal name resolution. The grammar permits a
standalone expression in a block, and the existing execution tests establish
that its value is discarded. Its identifier still requires a binding.

Two further paths could change the source result. An unused nested declaration
could make its parent forward a capture even when the parent never called it.
Omitting that declaration could also change cell promotion and the type facts
used by another binding. Separately, MATCH folding selected an arm before
lowering the others, and result merging compiled only one occurrence of
certain expressions. Analyze bypassed both MATCH shortcuts to collect
per-occurrence source information.

### Implementation and examples

The shared frontend keeps the lexical catalog intact, reuses the capture call
graph to pick executable UDFs, and checks omitted bodies with temporary output
tables and a position-only emitter. Capture requirements follow calls and
storage promotion considers all source bodies. Constant MATCH uses the same
lowerer for skipped arms that need validation. Each such arm starts from the
same lexical and type state, and its direct host calls, parameter loads, and
other executable metadata stay out of VM warmup. Scalar arm merging uses the
existing literal decoder. See the [shared frontend contract](overview.md#shared-source-validation)
and [source-level regressions](../../../test/integration/compiler/compiler_semantic_consistency_test.go).

| Example | On main | After Task 4.1 |
| --- | --- | --- |
| Original unused block and corresponding arrow, nested, and called variants | Basic and Full could publish a program for an invalid unused body. | All configurations reject with the normal binding diagnostic. |
| Call a parent function before a binding captured only by an unused child is initialized | None, debug, and Analyze wrongly required the capture. | All configurations accept. Calling the child restores the legitimate missing-capture error. |
| Folded MATCH with an unresolved result or guard, or an out-of-range later pattern | Compile could publish bytecode while Analyze rejected the program. | Both diagnose the affected source occurrence. |
| Two nonconstant MATCH arms refer to the same unresolved name | Compile reported one span. Analyze reported two. | Both report both spans in source order. |
| Folded MATCH with a later arm that would divide by zero or require an unregistered host call and parameter | The selected arm executed normally. | The selected arm still executes normally. Evaluating the division in the selected arm still raises the runtime error. |

The public language reference already describes expression statements and
lexical captures. The implementation adds no syntax or language restriction.

### Differential qualification

The existing diagnostic comparison covered 1,826 baseline invocations across
1,735 distinct sources, including the 115 named cases, 727 generated edits,
the Playground examples, and the classification, construction, metamorphic,
and lexical regressions. The patched run adds two fuzz seeds. Every shared
source retained identical acceptance, program publication, and serialized
diagnostics from both operations. The existing bounds, byte ranges, and
error-preservation checks still ran.

The focused semantic table covers 38 sources in four configurations. Compared
with main, Compile rejects 52 previously accepted source/configuration pairs
with valid source diagnostics and accepts two that had a false capture error.
Analyze loses the false capture error in all four configurations and now
catches the invalid augmented assignment in each configuration regardless
of the order of folded-away arms. Four pairs keep their rejection and gain
the missing MATCH diagnostic occurrence. The analyzer still returns the
partial tokens, declarations, scopes, and resolved references that tooling
needs. A canceled compilation of valid source remains a separate API outcome.

### Performance

The comparison used Go 1.27.4 on an Apple M2 Max. The baseline was an archive
of the main revision with the same benchmark source. Six rounds alternated
the order of the baseline and patched binaries. Figures are benchstat medians.

| Workload | Time/op | Bytes/op | Allocs/op |
| --- | ---: | ---: | ---: |
| Compile ordinary bindings, Full | 2.245 → 2.243 ms | 2.055 → 2.055 MiB | 28.72k → 28.71k |
| Analyze semantic snapshot | 2.160 → 2.177 ms | 2.033 → 2.036 MiB | 28.61k → 28.66k |
| Compile UDF lifecycle, Full | 1.958 → 1.957 ms | 1.842 → 1.844 MiB | 26.04k → 26.07k |
| Compile transitive captures, Full | 3.150 → 3.161 ms | 3.070 → 3.069 MiB | 42.25k → 42.24k |
| Compile 64 reachable functions | 23.51 → 23.26 ms | 21.51 → 21.49 MiB | 301.4k → 301.1k |
| Analyze 64 reachable functions | 21.38 → 21.25 ms | 20.31 → 20.29 MiB | 277.5k → 277.4k |
| Compile 64 unused functions | 20.54 → 20.60 ms | 19.74 → 19.92 MiB | 273.5k → 276.3k |
| Analyze 64 unused functions | 20.90 → 20.81 ms | 20.06 → 20.04 MiB | 275.0k → 274.8k |
| Compile an invalid unused body | 57.91 → 56.18 µs | 39.91 → 37.00 KiB | 588 → 534 |
| Analyze an invalid unused body | 61.33 → 60.63 µs | 42.05 → 41.76 KiB | 595 → 593 |
| Compile a folded MATCH with a nonliteral omitted result | 62.22 → 65.63 µs | 38.15 → 40.95 KiB | 611 → 661 |
| Analyze the same MATCH | 55.13 → 57.05 µs | 32.85 → 33.26 KiB | 457 → 488 |
| Compile 128 scalar MATCH arms and one nonliteral omission | 2.065 → 2.148 ms | 1.150 → 1.195 MiB | 13.10k → 13.91k |
| Analyze the same mixed MATCH | 2.168 → 2.256 ms | 1.327 → 1.264 MiB | 11.53k → 12.32k |
| Compile malformed nested operands | 457.3 → 465.3 µs | 480.5 → 480.6 KiB | 6.324k → 6.324k |
| Compile an unclosed nested object | 35.82 → 35.71 µs | 27.56 → 27.56 KiB | 363 → 363 |

Benchstat found no significant timing change for ordinary bindings, the
existing Analyze snapshot, or the UDF workloads with valid source
(`p >= 0.05`). Checking 64 unused bodies added 0.92% bytes and 1.02%
allocations to Compile. The invalid unused-body case also stops before program
construction and optimization now. MATCH with an omitted nonliteral result
takes 5.47% more time in Compile because it now checks the arm in its own
binding and type state. Compile's scalar-only MATCH control took 44.69 → 44.45
µs. Analyze's scalar control took 39.92 → 41.21 µs. Across the five diagnostic
workloads, allocation differences were statistically insignificant and timing
changes ranged from statistically insignificant to a 1.76% increase.

```sh
go test -c ./test/benchmarks -o "$revision/bench.test"
go test -c ./test/integration/compiler -o "$revision/diagnostic.test"
"$revision/bench.test" -test.run '^$' \
  -test.bench 'BenchmarkCompiler(SemanticConsistency|AnalyzeSemanticSnapshot|Compile(VarBindings|UdfLifecycle|UdfTransitiveCapture|MatchQueryMix)_Full)$' \
  -test.benchmem -test.cpu 1 -test.benchtime 175ms
"$revision/diagnostic.test" -test.run '^$' -test.bench '^BenchmarkParserDiagnosticEdits$' \
  -test.benchmem -test.cpu 1 -test.benchtime 175ms
benchstat base/bench.txt final/bench.txt
```

### Review, validation, and remaining findings

The final implementation and diff were checked for scope identity, capture
forwarding, error order, instruction positions, output isolation, and published
metadata. Independent review reproduced the capture-cell inconsistency and a
folded MATCH case where one omitted arm could mask a type error in another.
Those cases now have regression tests. Review also found quadratic allocations
in a mixed MATCH probe with many scalar arms. The final implementation skips
proven scalar omissions in Compile and uses a reusable scope for their
metadata in Analyze. At 512 arms the corrected probe used about 5 MiB per
operation for each API, down from about 48 MiB in the first implementation.

The validation used the commands below. Formatting and lint ran on a clean
copy of the candidate sources because the working directory contains an
ignored website build with its own generated parser. The formatted Go
sources matched the candidate. The compiler diagnostic and lexer fuzz runs
completed 82,565 and 32,208 executions, respectively.

```sh
make test
make fmt
make lint
make compile-32bit
go test ./test/integration/compiler -run '^$' -fuzz '^FuzzParserDiagnosticEdits$' -fuzztime=60s -parallel=2
go test ./pkg/parser -run '^$' -fuzz '^FuzzLexerRecognitionBoundary$' -fuzztime=30s -parallel=2
git diff --check
```

A separate pre-existing order dependency remains in general, nonconstant
MATCH lowering. With `VAR x = true` and `MATCH @key`, an arm containing
`x = 1` in a loop can widen the type used to validate another arm's `x -= 1`.
Swapping the arms changes the diagnostic result on both main and this
revision. Compile and Analyze agree in both orders. This case belongs to the
broader language semantics qualification in issue #1078. Hosted CI status is
unavailable for the local candidate.

## Task 4.2 — Diagnostic classification and lexical evidence

### Baseline and reproductions

The baseline was GitHub `main` at
`182059d9553ee0ff99eff69f9a0968fcf0b31b6f` with Go 1.27.4 on darwin/arm64.
It includes #1083's shared source validation. A temporary listener overlay
recorded the recognition exception, parser rule stack, current and reported
tokens, expected set, report, and selected matcher. Compile on the baseline
accepted the independently repaired controls below.

| Baseline source and repair | Recognition and matcher | Published result before → after |
| --- | --- | --- |
| `` RETURN QUERY `x${1 + }` IN @doc `` → add `2` after `+` | Inline deletion, `templateElement`. Current and offender `+` at `[19,20)`, expected `TemplateExprEnd`. Report `extraneous input '+' expecting TemplateExprEnd`. The QUERY matcher found “in” in “input”. | “Expected IN after query expression” at `[19,20)`, with the missing-IN hint → “Unexpected token '+'” at the same range, with “Check the syntax at this token.” |
| `` RETURN QUERY `x${QUERY `a` IN @inner}` @doc `` → insert outer `IN` | Inline insertion, `queryExpression`. Current and offender `@` at `[39,40)`, expected `IN`. Report `missing 'IN' at '@'`. The inner `IN` blocked the old QUERY matcher. | Generic “Expected 'IN' before '@'” at `[39,40)`, with “Check whether 'IN' is missing before this token.” → specialized missing-`IN` at `[38,38)` after the outer payload. |
| `` RETURN QUERY `.x` "stringliteral" IN @doc `` → remove the extra string | Inline deletion, `queryExpression`. Current and offender `"stringliteral"` at `[18,33)`, expected `IN`. Report `extraneous input '"stringliteral"' expecting 'IN'`. The QUERY matcher read the literal's spelling as grammar metadata. `"backtickopen"` reproduced the same failure. | “QUERY requires a query expression” at `[16,17)` with a payload-example hint → unexpected extra token at `[18,33)` with “Expected 'IN'.” A neutral string had incorrectly received the missing-`IN` diagnosis. |
| `RETURN [ 'xa'' ]` / `RETURN [ 'x a'' ]` → remove the stray quote | Failed prediction, `expressionAtom`. Current `[` at `[7,8)`, offender the catch-all quote token at `[13,14)` or `[14,15)`. The expected set describes expression-atom starts. Reports `no viable alternative at input '[ 'xa'''` and `no viable alternative at input '[ 'x a'''`. The quote matcher split the second excerpt inside the complete literal. | Only the spaced variant said “Unclosed string literal” at `[14,14)` with a missing-opening-quote label and a matching-quote hint. Both now highlight the stray quote and use the same unexpected-token hint. |
| `` RETURN QUERY `.x` IN @doc USING `x${WAITFOR EVENT 'x' ın @s}` `` → use `css` | Mismatch, `program`. Current and offender `USING` at `[26,31)`, expected EOF. Report `mismatched input 'USING' expecting <EOF>`. The QUERY matcher used a template rule to decide the invalid dialect span. | The production parser highlighted the whole template at `[32,62)`. Source-only inspection highlighted just the opening backtick because ASCII folding split `ın` into different token kinds. Both paths now highlight the whole template. |

A second source-content defect came from the raw FOR WHILE binding regexp.
`LET text = "FOR 123 WHILE TRUE"\nRETURN ]` could highlight `123` inside the
string. Inspection now uses a local sequence of real header tokens. The
historical escaped-excerpt truncation of a complete string remained fixed at
the baseline. The remaining excerpt consumers were inspected for exposure to
elision even where no separate language-level failure was reproduced.

### Recognition-message consumer audit

| Consumer | Required evidence | Baseline source and risk | Disposition |
| --- | --- | --- | --- |
| Listener recovery bookkeeping, fallback, literal analysis, and matcher family gates | Report family | Anchored report prefixes. Inline callbacks supply a nil exception. | Use typed exceptions for native mismatch, predicate and prediction. Retain fixed prefixes for inline recovery and the source-only API. |
| QUERY `expectsKeyword`, missing payload and dialect checks | A completed payload, the actual `IN`, owning rule, or dialect token | Whole-message substring matching and a nearby-token history window. Report boilerplate and quoted text could change the result. | Replace with callback-state expected kinds, generated rule contexts, and local tokens or validated syntax. |
| QUERY, WAITFOR, recovery policy and assignment predicate gates | Failed predicate and rule identity | Rule names and “failed predicate” substrings. | Replace with the exception type and generated rule index. |
| Function body and selector or array closers, common parens, template closer | Expected literal kind at the error | Substrings, exact missing-token prefix, or family and excerpt. Quoted tokens could contain the asserted syntax. | Replace with expected kinds where the parser state describes the offender. Retain exact missing-literal prefixes for the legacy source-only matcher. |
| Literal matcher and old QUERY dialect fallback | Actual quote or bracket token and its role | `extractNoAlternativeInput(s)`, `extractExtraneousInput`, `extractMismatchedInput`, quote-fragment tests, and symbolic-name text. Excerpts may elide or split a token. | Replace with the callback token and buffered lexical context. Remove the extractors and quote-string recognizer. |
| FOR `COLLECT`, `INTO`, and `LIMIT`, and standalone `DO WHILE` | Locally ordered keywords, separator and operand boundary | Substring, whole-excerpt equality, report regex, or final excerpt field. Comments, elision, and rewind could alter the apparent sequence. | Replace with actual neighboring tokens and rule identity where needed. |
| FOR WHILE invalid binding | A binding slot in the reported header | Raw-source regular expressions and an independent ASCII spelling test. The first match anywhere could override the actual error. | Replace with the local token sequence and the existing loop-variable token check. |

The report conventions depend on ANTLR Go v4.13.1. The fixed prefixes end
before source content. Failed prediction excerpts and published diagnostic
token displays retain their prior limits. Expected sets used for repairs
come from inline recovery or a mismatch at the actual offender. The resolver
for a rewound QUERY validates a complete payload on the existing separate
cursor. That validation also distinguishes a complete unparenthesized ternary
payload from a missing `IN`: when the actual delimiter follows a recoverable
grouping mistake, the diagnostic points to the expression and asks for
parentheses. A malformed inner expression falls back to its own error.

### Lexical evidence and recovery

Production inspection reuses the parser's buffer for separator, spread,
loop-header, assignment, and quote checks. The default-channel view is
materialized on error when a matcher needs it. Rule validation copies a
fully buffered stream and seeks that copy. Source-only inspection uses a
silent Unicode case-changing stream with original token spelling. The QUERY
dialect fallback reads a fragment after the default-mode `USING` token and
translates fragment-local rune offsets back to source coordinates. It extends
a template span only through a real closing token in the validated fragment.

A complete literal is one token, and a template chunk cannot supply a keyword
or delimiter. An ordinary stray quote is anchored by its lexer catch-all
token. Opening and closing repairs require a local value or property slot.
The authoritative lexer still owns skipped template escapes, and parser
diagnostics for independent or ordered sibling errors retain their ownership.
EOF and insertion spans are published as UTF-8 byte ranges; the debugger
renders character columns.

### Performance

On the same Apple M2 Max and Go 1.27.4, the two revisions used identical
benchmark sources. Six rounds alternated the order of the baseline and
candidate binaries. Each round used one CPU and 200 ms per subbenchmark.
The table reports medians.

| Workload | Time/op | Bytes/op | Allocs/op |
| --- | ---: | ---: | ---: |
| Valid variable-binding program | 2.341 → 2.388 ms | 2.055 → 2.055 MiB | 28.71k → 28.71k |
| Valid WAITFOR EVENT program | 699 → 718 µs | 614.1 → 614.1 KiB | 8,685 → 8,685 |
| Unclosed 16 KiB object | 8.277 → 8.462 ms | 5.206 → 5.206 MiB | 63.32k → 63.32k |
| Unclosed 16 KiB array | 14.58 → 14.89 ms | 10.50 → 10.50 MiB | 120.5k → 120.5k |
| Incomplete 1 KiB operand chain | 3.623 → 3.696 ms | 2.961 → 2.961 MiB | 38.92k → 38.92k |
| 64 KiB extraneous token | 6.544 → 2.663 ms | 1,046.4 → 496.1 KiB | 298 → 170 |
| 64 KiB token in a failed prediction | 2.253 → 2.322 ms | 288.8 → 288.8 KiB | 299 → 299 |
| Invalid QUERY dialect | 30.55 → 27.49 µs | 13.22 → 12.58 KiB | 270 → 212.5 |
| Unsupported WAITFOR EVERY | 299.3 → 301.5 µs | 274.9 → 274.9 KiB | 3,903 → 3,904 |
| WAITFOR missing IN | 19.29 → 19.24 µs | 10.93 → 10.99 KiB | 176 → 178 |
| Multiple errors | 166.1 → 154.0 µs | 76.05 → 70.92 KiB | 707 → 655 |
| 1 KiB malformed template | 130.31 → 83.72 µs | 39.49 → 32.90 KiB | 396 → 369 |

Benchstat detected time improvements for the large extraneous token
(59%), invalid QUERY dialect (10%), and malformed template (36%). The large
failed prediction measured 3% slower (p=0.041), with the same allocation count
and 0.01% more bytes. Successful compilation timings were inconclusive.
WAITFOR missing IN spent two additional allocations to retain the token view
for the operation. The successful path creates the view only after an error.

Both revisions built benchmark binaries with
`go test -c -o "$scratch/compiler.test" ./test/integration/compiler` and
`go test -c -o "$scratch/benchmarks.test" ./test/benchmarks`. Each binary used
`-test.run=^$ -test.cpu=1 -test.benchmem -test.benchtime=200ms` with these
`-test.bench` filters. Results were compared with `benchstat base.bench candidate.bench`.

```text
^BenchmarkCompilerCompile(VarBindings|WaitForEvent)_Full$
^BenchmarkParserDiagnosticInputSize$/^(object|array)$/^16KiB$/^open$
^BenchmarkParserDiagnosticInputSize$/^operand$/^1KiB$/^open$
^BenchmarkParserDiagnosticLargeToken$/^(extraneous|prediction)$
^BenchmarkDiagnosticCoordinates$/^ASCII$/^(Query|Every|MissingIn|Multiple)$
^BenchmarkLexicalDiagnostic$/^template$/^1KiB$/^open$
```

### Qualification and review

An integration-test overlay captured the full ordered Compile and Analyze
diagnostics for 1,782 shared sources. This set includes the 115 named cases,
727 generated edits, complete and partial Playground programs, and existing
classification, ownership, and excerpt tests. The helper checks both APIs
twice per input, including acceptance, kind, message, hint, note, labels,
and UTF-8 byte spans. A second probe compared 327 sources extracted from the
syntax and #1083 semantic consistency fixtures. Together the comparisons
covered 2,069 distinct baseline sources. Source acceptance matched across
both revisions.

Seven sources changed in the first comparison. Six typo edits now highlight
an unexpected token after a failed prediction involving a complete template.
The seventh moves the opening quote insertion in `` return abc` `` from the
statement start to the beginning of the text being quoted. In the second
comparison, 14 sources changed only the repair span or its opening/closing
label. The other source gained the parenthesize-QUERY-payload diagnostic.
The before-and-after examples above cover new #1084 fixtures outside the
baseline corpus.

Permanent tests assert the exact diagnostics and repaired controls, including
missing operands and delimiters that must not become missing `IN`. The excerpt
variants cover the rune and byte limits, spelling and whitespace inside
complete strings, Unicode, escape pairs, comments, and report-like text.
The public subprocess test checks the fixes through Compile, Analyze,
Formatter, debugger evaluation, and UAPI. It checks native source identity,
portable source and byte range, debugger character columns, and both output
streams.

A second pass through the implementation used independent negative cases for
nested waits, complete templates, rejected QUERY clauses, and interrupted
index expressions. It caught an index repair that would insert the closer
after the first operand of a multi-token selector. The matcher now validates
the entire bounded selector and falls back when that selector is incomplete.
The missing-`WITH` control at EOF also confirmed that a local lookahead was
needed even when the initial buffered tokens stopped at the clause keyword.

Two existing generic repair limitations remain. An incomplete WAITFOR operand
can surface at `EVENT` after prediction rewinds. The ordinary string
`RETURN 'abc\` still reports an unclosed string with a closing-quote hint.
Its last backslash needs completing or removing before a closing quote can
terminate the literal. The former belongs to broader recovery localization
and the latter to ordinary-string escape repair.

Final local checks used the following commands. Formatting and lint ran on
a copy of the candidate sources without the ignored website checkout. The
formatted Go files matched the candidate. The compiler and lexer fuzz runs
completed 12,668 and 10,971 executions respectively.

```sh
make test
make fmt
make lint
make compile-32bit
go test ./test/integration/compiler -run '^$' -fuzz '^FuzzParserDiagnosticEdits$' -fuzztime=60s -parallel=2
go test ./pkg/parser -run '^$' -fuzz '^FuzzLexerRecognitionBoundary$' -fuzztime=30s -parallel=2
git diff --check
```

## Task 4.3 — Diagnostic aggregation and error limits

### Baseline and ownership

The baseline was `573b29493ec8a448234fac0d630cdb57a13e673d`, including
#1093 (shared Compile and Analyze validation, tracked by #1083) and #1094
(recognition and lexical evidence, tracked by #1084). The qualification is
tracked by [#1085](https://github.com/MontFerret/ferret/issues/1085).

For the following input, the first parser prediction fails on `2` on line 1.
On a lazy stream, classification fills the token buffer and the authoritative
lexer reports the terminal escape reentrantly before the array matcher can
publish the missing comma. On a prefilled stream, the lexer reports before the
parser callback starts.

```fql
LET a = [1 2]
RETURN `x\
```

At limit one, lazy classification found the comma. The literal emission gate
returned before `ErrorHandler.Add` could consider it because the escape used the
last slot. With prefill the listener's threshold check skipped classification
entirely. `ErrorHandler.Add` also rejected additions once the summary was
present. Its insertion rule could only reorder candidates that had survived
both gates. The literal gate could also stop a single callback midway through
its independent repairs.

The baseline appended a source-less `SemanticError` when the collection first
reached its cap. Ten independent missing assignment values produced the same
notice as eleven. Both native and portable consumers received the semantic kind
and lacked a source association for the notice, even for a syntax-only failure.

### Admission and publication

This section records the initial qualification. The follow-up review below
supersedes its callback allowance and clarifies lowering and internal failures.

ANTLR drives recognition and recovery. The listener and existing matchers
classify each callback and suppress derivative repairs using parser context and
authoritative lexical evidence. Exact duplicate recognition diagnostics are
filtered before the handler spends a slot. The handler owns selection, ordering
around lexical failures, and notices. A full collection can admit an earlier
primary span by evicting the latest-ranked retained candidate. A lexical report
wins a tie with a parser report at the same offset, and encounter order breaks
the remaining ties. Within the regions separated by retained lexical reports,
the published sequence preserves encounter order.

The handler keeps up to *N* actionable diagnostics and one notice in the existing
collection. Failed lexical recognition remains recorded independently of the
retained items. The parser classifies at most *N* + 8 callbacks. This allowance
does not depend on how many lexical reports have arrived or on when individual
callbacks yield several repairs. The additional calls let recovery and
deduplication distinguish exact capacity from actual truncation and allow a
later callback to propose an earlier repair. A further callback that exceeds
the allowance can produce a locationless processing-limit notice. Confirmed
overflow takes precedence and produces `Too many errors`. Both parser notices
carry `SyntaxError`, the operation's source identity, and zero annotations.
A lowering overflow retains `SemanticError` with the same source and annotation
contract. Compile, Analyze, Formatter, and the Universal API keep their existing
diagnostic representations.

| Input and limit | Baseline sequence | Qualified sequence |
| --- | --- | --- |
| Missing comma and escape, 1 | Escape `[23,24)`, semantic summary | Comma `[10,10)`, syntax overflow notice |
| Missing comma and escape, 2 | Comma, escape, semantic summary | Comma, escape |
| Missing comma and escape, 3 | Comma, escape | Comma, escape |
| `LET a = [1 2, 3 4]` followed by the same template, 2 | First comma, escape, semantic summary | Both commas `[10,10)` and `[15,15)`, syntax overflow notice |
| Exactly ten missing assignment values, 10 | Ten assignments, semantic summary | Ten assignments |
| Eleven missing assignment values, 10 | Ten assignments, semantic summary | Ten assignments, syntax overflow notice |

### Recovery controls and corpus

- `LET x = LET y = RETURN 1 +` retains three diagnoses. Supplying the value
  for `x`, the value for `y`, or the operand independently removes its own
  diagnostic. A broken function parameter list preceding an incomplete
  assignment and return operand also retains all three on the baseline and
  candidate. `LET a = ]` followed by a valid `RETURN FOR` raises two raw
  callbacks and retains only the broken declaration. The second callback is
  derivative. Repairing the declaration makes the program valid.
- `RETURN {a: [1 +, 2 +], b: 3 +}` retains three operand repairs. Repairing the
  first nested entry leaves the other two. For a WAITFOR operand ending in a
  template escape, lazy prediction reaches the escape before its parser
  callback. Reconciliation still publishes only the escape, including at
  limit one. A specific independent repair at that insertion point remains
  eligible.
- `LET a = [1 2]` followed by `LET b =` and `RETURN 1 +` still reports the comma
  alone. The raw trace contains one callback. Repairing the separator exposes
  both later errors. Likewise, an unfinished index after this array may require
  a second edit before the parser reaches it. These are recovery discovery
  limits. The first repair remains actionable for beta, and recovering the later
  statements in the same pass would need broader parser changes.

Compile and Analyze were each called twice per source in a differential run of
2,161 shared inputs. This covered the 115 named cases, all 727 generated edits,
the Playground fixtures, the classification, recovery, bound and excerpt
regressions, the Task 2.1 metamorphic regression, the lexical regressions, the
#1083 and #1084 cases, and new saturation cases. Both versions accepted the same
260 sources and rejected the remaining 1,901. The complete sequences matched
for 2,139 sources. All 22 differences concerned the limit notice:

- Five exact-capacity inputs lost the premature notice. These were two literals,
  a ten-declaration source, and two nine-declaration sources ending in an
  incomplete return operand or template escape.
- Seventeen actual-overflow inputs retained the same actionable diagnostics and
  gained the syntax kind, source identity, and accurate hint on the notice.

A separate low-level probe parsed all 2,161 sources with both lazy and prefilled
streams at limits 1, 2, 3, and 10. The complete sequences matched for all 8,644
pairs. The focused tests cover collection identity, independent repairs, the
recognition cutoff, Unicode source ranges, and the portable notice with no
annotations. Compile and Analyze both fail when a terminal lexical error is
omitted at the limit, and Analyze keeps the syntax tokens in its partial
snapshot. Debugger and formatter regressions exercise the shared listener.

### Bounded work and performance

The default ten-slot budget retained at most ten actionable diagnostics in the
probe. The optional notice accounts for the eleventh published item. The
classification ceiling counts parser reports, including duplicates that pass
through classification. It leaves ANTLR's recognition, token buffering, and
recovery intact. Measurements on missing assignment values were:

| Recognition callbacks | Baseline classified | Candidate classified | Candidate classified after ten retained | Candidate published |
| ---: | ---: | ---: | ---: | ---: |
| 1 | 1 | 1 | 0 | 1 |
| 10 | 10 | 10 | 0 | 10 |
| 11 | 10 | 11 | 1 | 11 |
| 64 | 10 | 18 | 8 | 11 |
| 256 | 10 | 18 | 8 | 11 |

The 12-entry array and object cases each produced one callback and retained
ten repairs and a notice. The existing literal validation window limits
recovery for the 128-entry cases. Each retained one repair from its sole
callback on both revisions. The work cap bounds classification and retention.
ANTLR prediction and individual existing matchers still incur source-dependent
costs, including the known full-source inspections tracked by #1088.

The benchmark used Go 1.27.4 on Darwin/ARM64. The same benchmark suite was
compiled in each revision. Six alternating runs measured time, bytes,
allocations, and published counts with `GOMAXPROCS=1`:

```sh
go test -c -o "$binary" ./test/integration/compiler
GOMAXPROCS=1 "$binary" -test.run '^$' -test.bench '^(BenchmarkParserDiagnosticAggregation|BenchmarkParserDiagnosticRepeated)$' -test.benchmem -test.benchtime=150ms
benchstat baseline.txt candidate.txt
```

The valid workload published zero diagnostics and had the same allocation count.
At 64 and 256 independent errors, allocated bytes increased by 1.13% and 0.28%
and allocations by 1.96% and 0.51%. The additional eight classifications are
bounded in both cases. The 12-entry literal benchmarks varied between processes.
Their paired medians increased by under 0.5% in bytes and by about 7–8% in
allocation count. Host contention made the paired wall-clock timings
inconclusive, so the timing follow-up alternated three fixed-iteration samples
per isolated workload with `GOMAXPROCS=1 /usr/bin/time -p "$binary"`, the
same benchmark flags, and `-test.benchtime=<iterations>x`. Median paired
process CPU deltas (user plus system time) were:

| Workload | Iterations per sample | CPU delta | Allocations per operation, baseline → candidate |
| --- | ---: | ---: | ---: |
| Valid prefix and return | 300 | −4.1% | 19,783 → 19,783 |
| 256 independent errors | 250 | +5.7% | 16,341 → 16,424 |
| 12 malformed array entries | 200 | +1.4% | 10,249 → 10,251 |
| 12 malformed object entries | 200 | +8.3% | 12,053 → 12,895 |
| Repeated operator errors | 500 | −4.8% | 4,326 → 4,324 |
| Large repeated errors | 16 | +3.0% | 254,052 → 254,050 |

The isolated object allocation profiles (`-test.memprofile` at 200 iterations,
examined with `go tool pprof -top -alloc_space`) attributed over 84% of bytes on
both revisions to ANTLR prediction configuration storage. The larger isolated
allocation sample was concentrated there. The collector handled one callback
on both revisions, and its retained count stayed at ten.

### Final review and validation

The second review used separately constructed saturated sources and traced
matching, recovery suppression, and publication for lazy and prefilled streams.
It checked out-of-order replacement and both notice transitions. The review
also moved line lookup to the retained spans so evictions leave no stale
line markers and repeated readers do not mutate the handler. All affected
checks were rerun on the resulting implementation.

```sh
make test
make compile-32bit
make fmt
make lint
go test ./test/integration/compiler -run '^$' -fuzz '^FuzzParserDiagnosticEdits$' -fuzztime=60s -parallel=2
go test ./pkg/parser -run '^$' -fuzz '^FuzzLexerRecognitionBoundary$' -fuzztime=30s -parallel=2
git diff --check
```

All commands passed. Formatting and lint used Go 1.26 and the pinned tools on
a copy of the tracked candidate, which excluded a generated website snapshot
in the local checkout. The formatter produced an identical Go tree. The full
test suite ran with local listener access and included race and security
coverage. The compiler and lexer fuzz runs completed 29,576 and 22,752
executions, respectively. The Linux/386 check was a cross-build locally.

### Follow-up review

Ten functions with bodies shaped like `LET y = ] RETURN FOR x IN [1] RETURN x`
produce 20 callbacks for ten independent assignment errors. The initial
18-callback allowance stopped after nine repairs because each error was
followed by a derivative callback. The allowance is now `N + max(N, 8)`.
Compile and Analyze report all ten bracket locations without a notice. Repairing
the first assignment leaves nine repairs, including the last one. Eleven broken
assignments in the same pattern report ten repairs and the processing cutoff.
Nine broken assignments plus a terminal escape report ten actionable diagnostics
without a notice in both lazy and prefilled parser runs.

Only lexer and parser admission ranks candidates by source. Lowering retains
diagnostics in encounter order. When an early undefined variable is followed by
ten duplicate-function errors discovered in the catalog pass, both compiler
operations retain the duplicate-function diagnostics and a semantic overflow
notice. Repairing the undefined variable leaves the same ten reports with no
notice.

The handler keeps recovered internal failures outside the ordinary budget,
preserving their cause. The compiler and formatter use the same handler entry
point. An existing collection reference stays valid. If a caller appends
directly after a notice, the handler restores the notice to the end on its next
admission or cutoff operation. The notice and internal failures are ineligible
for source-ranked eviction.

The follow-up benchmark compared the initial PR head (`ad25cec9`) and the
fixed code using Go 1.27.4 on Darwin/ARM64. Each revision used its own test
binary, with six alternating samples and the same flags:

```sh
go test -c -o "$binary" ./test/integration/compiler
GOMAXPROCS=1 "$binary" -test.run '^$' -test.bench '^BenchmarkParserDiagnosticAggregation$' -test.benchmem -test.benchtime=100ms
benchstat baseline.txt candidate.txt
```

Published counts matched for every workload. The valid workload had the same
allocation count and no detected timing change. At 64 and 256 independent
errors, the two additional classifications increased allocated bytes by 0.32%
and 0.08% and allocations by 0.51% and 0.13%, respectively. Timing for both
workloads was within the variation between samples.

The first terminal-escape comparison measured a 3.08% timing increase. Eight
alternating samples of that case measured 1.037 ms before and 1.041 ms after
(`p=0.505`). Allocation counts matched. The follow-up used
`-test.bench '^BenchmarkParserDiagnosticAggregation$/^terminal-escape$'` and
`-test.benchtime=250ms`.

The second review checked the complete diff, including the compiler and
formatter recovery callers. The focused regressions, `make test`,
`make compile-32bit`, `make fmt`, `make lint`, and `git diff --check` passed.
The compiler and lexer fuzz runs completed 38,076 and 26,207 executions in
60 and 30 seconds, respectively. The 2,161-source corpus again matched in
all 8,644 lazy and prefilled comparisons at limits 1, 2, 3, and 10.

## Task 5 — Final interactive diagnostic qualification

### Decision and baseline

**BLOCKED for the interactive diagnostic beta gate.** A missing operand in an
in-progress WAITFOR predicate can produce a repair for a complete TIMEOUT
clause. The candidate and Task 4.3 both reproduce it, and it reaches the
Playground UI. The archived corpus, Core verification, fuzzing, and
publication limits passed. The false repair was found by editing a valid
program independently of the archived cases. The browser and a candidate-backed
editor both ran, so the decision reflects a confirmed Core defect.

| Component | Qualified revision or environment |
| --- | --- |
| Core | `ef7f9d4e4bcccaf1c2f04e35bee8538c023fc4e4`, described as `v2.0.0-alpha.63-10-gef7f9d4e`. Ancestors include #1071, #1073, #1074, #1093, #1094, #1095, and the #1096 token-history fix tracked by #1091. |
| Comparison | Final merged Task 4.3, `9e79c787bb5379df2c564f4b8776776ab94703ee`. The archived manifest contains 2,161 distinct sources, SHA-256 `089a2b1c694262f40fcca1ea9f66fb67a5d2549de9920cc565750da4d840cd3b`. |
| Toolchain | macOS 26.7.3 (25G342), Apple M2 Max, Darwin/ARM64, Go 1.27.4. Formatting used Go 1.26.9 and the pinned tools. Core requires Go 1.26.0. |
| Core dependencies and configuration | ANTLR Go v4.13.1, UAPI v1.0.0-alpha.22. Independent snapshots ran under default, None, Basic, Full, and debug (effective None). |
| Playground | Backend `607a6c4e9480457302da6affa13066406450e981`, site `4dfc3246336647339a3313ce682c5f76ab269a4e8`, Brave 158.0.8127.92. The site was served locally with the candidate API origin and cached CSS. The preview rendered the Playground route and current JavaScript while the full site build reported missing generated stdlib pages. |
| CLI and Lab | CLI `9bf903c54bb043be4c28e9b7121f28b8129fbd57` (alpha.48), Lab `768e1aeb1802dd6938088eb6e2235735375db054` (alpha.47), Wire `6acea8c3b8fe11eb20b0ae514205f61f8b15dc0a` (alpha.6). Both pinned Wire alpha.4, which cannot implement the alpha.22 debugger interface. The disposable builds used alpha.6 and the candidate Core from a local module proxy. |
| Daemon and editors | ferretd `6e839a3ae532a9c8fad2b0c9d626cfd8cd53d511` (alpha.15 source, rebuilt), Editorium `35ea2dc3504cde3e8b3f0e4d8c0d585662e9922f`, VS Code 1.95.0, IntelliJ IDEA IU-262.8665.337, Temurin 25.0.4.1. The isolated harness cache staged the candidate daemon under a local archive checksum. |

### Core evidence

| Invariant | Qualification result |
| --- | --- |
| Classification and evidence | Permanent classification, metamorphic, token-history, report-like source and truncated-excerpt tests passed. Independent WAITFOR editing found the false specialization below. |
| Coordinates and identity | Half-open UTF-8 byte spans, insertion points, selected characters, tab/CRLF controls and source identity passed in structured Core and UAPI results. The native terminal caret defect in #1090 reproduced separately. |
| Lexical ownership | Genuine terminal template escapes failed compilation, suppressed derivative parser errors, and preserved independently recognized repairs. The public-operation subprocess test and auxiliary lexer controls passed. |
| Semantic consistency | Compile and Analyze each ran twice per corpus input. Both revisions accepted 260 and rejected 1,901. All ordered diagnostic records matched across revisions. The configuration matrix kept validity consistent across the independent snapshots. Syntax-invalid analysis kept tokens where available. Semantically invalid analysis preserved supported information for valid bindings and references. The existing nonconstant MATCH order dependency reproduced with Compile and Analyze in agreement on each order. |
| Aggregation | All 8,644 lazy/prefilled comparisons matched at limits 1, 2, 3 and 10. At the default limit, 10 missing values published 10 repairs, 11 published 10 plus one overflow notice, and 64 or 256 callbacks classified 20. A distinct 22-callback cascade classified 20 and produced the cutoff with 10 actionable repairs. Internal-error survival, source-ranked parser retention, lowering encounter order and notice precedence passed their focused regressions. |
| Presentation and embedding | The parser report and excerpt bounds passed, including the stream probe that detects an ANTLR token-interval request. The public-output and concurrent-isolation tests passed. The parser presentation result has a narrower scope than all compiler text. Duplicate 64 KiB function names and illegal reassignment of a 64 KiB binding still produce compiler-internal messages exceeding 65 KB. |

The permanent suite reran the 115 named records, 727 generated edits, original
Playground fixtures, large malformed cases, and classification, lexical,
debugger, semantic, and admission regressions. The recovered Task 4.3 manifest
and current test helper reproduced the complete differential. The independent
pass exercised 49 snapshots, including 22 valid inputs, across nested
collections, calls and closures, FOR clauses, MATCH, QUERY and selectors,
WAITFOR, interpolation, error recovery, and namespaced standard-library calls.

| Edit and control | Observed diagnostic |
| --- | --- |
| Original loop/object source, then append the brace | `Unclosed object literal` at `[286,286)`. The repaired input cleared it. The smaller original put the insertion at `[43,43)`. |
| Type a call with no arguments yet, type one argument, then close | `Unclosed function call` followed the insertion from `[36,36)` to `[37,37)`, then cleared. Interrupting `math::abs(-2)` gave the same classification at `[19,19)`. |
| Remove both assignment values, then repair either independently | Both names were reported. Repairing only `x` left `y`, and repairing only `y` left `x`. The two repairs cleared the file. |
| Break an interpolated template at its terminal backslash | `Incomplete escape sequence in template literal` highlighted `[15,16)` after a multibyte character. Completing the escape and closing the template cleared it. |
| Insert a wrong closer after an emoji in a tab-indented CRLF source | `Unexpected closing delimiter ')'` highlighted `[27,28)`. The Playground Problems link selected exactly the closer at zero-based UTF-16 `(1,15)–(1,16)`. |
| Remove a MATCH comma, QUERY dialect, or selector closer | Each produced a local repair and cleared on restoration. A missing FOR filter operand fell back to `Unexpected token 'x'` at `[39,40)` and cleared when the filter was restored. |
| Remove a recovery fallback value or misspell a captured binding | Compile and Analyze reported `Expected expression after 'RETURN' in recovery tail` or an undefined variable. Repair cleared the error. The grammar admits a bare recovery RETURN, so the syntax-only Formatter handled it while lowering enforced the value requirement. |

Compile, Engine and UAPI withheld executable handles for the invalid snapshots.
Native and portable compilation matched in diagnostic order, kind, message,
hint, note, identities and annotations. The overflow notice kept its source
identity and carried zero annotations. This Core UAPI revision exposes
Compile, with no Analyze method. Formatter rejected recognition failures
without output in these probes and formatted valid controls. The debugger
returned bounded syntax and lexical diagnostics without evaluation. A complete
unsupported call still returned its unsupported-operation error and `1 / 0`
still returned a runtime error.

### Reproducible beta blocker

```fql
RETURN WAITFOR VALUE [1] WHEN LENGTH(.) > TIMEOUT 20ms
```

Compile and Analyze publish `Expected value after 'TIMEOUT' in WAITFOR clause`
on `[42,49)`, with a hint to provide a duration. `20ms` is already present.
Inserting only `0 ` before `TIMEOUT` clears all diagnostics. Removing the
duration from the repaired program yields the same message, this time
correctly. Moving the WAITFOR after a declaration reproduces the false
specialization at the shifted range. The message directs the user to repair a
different, complete clause.

Propose a focused change in
[WAITFOR classification](../../../pkg/parser/diagnostics/match_error_waitfor.go)
to establish a missing duration from authoritative tokens before emitting that
specialization. Prefer the incomplete predicate if established and a truthful
generic diagnostic otherwise. Cover the false positive and both independent
controls in the existing diagnostic evidence suite, including an editor or
Playground reproduction before closing the gate.

### Downstream evidence and follow-ups

The shared set contained 20 snapshots, including nine valid or repaired
controls, with invalid and repaired variants for the original missing brace,
incomplete nesting, missing assignment, two independent assignments, terminal
escape, Unicode closer, undefined reference, and overflow.

| Consumer and evidence level | Observed result |
| --- | --- |
| Playground HTTP and real browser | All 80 shared HTTP checks passed across Analyze, Format, Compile and Execute. The browser ran the actual local UI against this candidate, displayed and cleared Problems for all 20 snapshots, navigated to the Unicode closer, showed the overflow notice without a source link, and rejected the invalid Run. Valid and repaired controls ran and exposed bytecode. The WAITFOR false repair is a Core diagnostic visible in this UI. |
| Playground existing integration | The candidate-backed `TestNativeUnicodeAndEOFDiagnostics` and `TestFormatDiagnostics` still expect the old one-character highlight on `+` when the right operand is absent. They passed with their declared alpha.62 pin. Candidate returns the insertion immediately after the operator, which repair validates. Refresh those assertions in a focused Playground follow-up. |
| UAPI / Wire and CLI | The real Core-over-Wire diagnostic, version and debugger tests passed. CLI builtin and Wire variants rejected invalid files, displayed independent errors and the overflow notice, and ran repaired controls. The terminal caret issue remains under #1090. |
| Lab CLI | Builtin and Wire variants rejected invalid files and ran repairs. The builtin reporter displayed a single message or an aggregate count. The Wire reporter collapsed compilation failures to `runtime preparation failed`. The same host returned specific diagnoses to CLI. Propose a Lab follow-up to carry ordered portable source diagnostics into its reporters. |
| ferretd LSP, execution and DAP | Daemon integration passed. The stdio LSP probe saw all 20 shared states, correct UTF-16 positions and empty publications after repair. It sent the locationless overflow notice as a required LSP range at `(0,0)–(0,0)`. VS Code displayed it as a source error at line 1, column 1. Propose a daemon/editor follow-up to present file-wide limit notices without misleading source navigation. |
| VS Code visible workbench and both native conformance hosts | Candidate-backed Editorium language diagnostics and Native/Wire compile-failure and repaired execution conformance passed on both editors. The isolated VS Code workbench showed diagnostic counts and messages, navigated to the Unicode mark, and cleared repaired inputs. The visible VS Code workbench also reproduced the overflow location issue. |
| Additional environments | Installed JetBrains UI, candidate-backed editor runs on Linux/Windows, deployed Playground UI mixed with its existing runtime, and a packaged browser service release were outside the verified matrix. Keep editor gaps under [Editorium #32](https://github.com/MontFerret/editorium/issues/32). Debugger, Wire and broader workflow follow-ups align with [ferretd #35](https://github.com/MontFerret/ferretd/issues/35), [API #5](https://github.com/MontFerret/api/issues/5), and [Core #1080](https://github.com/MontFerret/ferret/issues/1080). |

### Resource evidence and known limitations

Six alternating same-host runs used one process per sample and
`GOMAXPROCS=1`. Times below are medians. Allocated bytes and allocations were
materially stable. Timing varied with process warm-up and host load, so
apparent wins in the broader suite are inconclusive.

| Existing workload | Task 4.3 → candidate | Candidate allocation or diagnostic evidence |
| --- | --- | --- |
| Original 1,024-property open object | 5.285 → 5.070 ms/op | 2.978 MiB and 37.32k allocations/op on both. One 23-byte message. |
| 64 KiB open object and array | 35.12 → 31.96 ms/op and 60.87 → 57.72 ms/op | Excerpt interval-read and bounded-presentation tests passed. |
| 64 KiB offending-token prediction and template | 2.402 → 2.301 ms/op and 3.203 → 3.078 ms/op | Template had one 46-byte message. |
| 64 and 256 independent assignment errors | 478.5 → 482.0 μs/op and 1.841 → 1.802 ms/op | 20 classifications and 11 published items on each input. |
| Editing snapshots and valid UDF control | 65.43 → 57.44 ms per snapshot batch and 13.51 → 11.68 ms/op | 52.14 MiB and 10.60 MiB/op respectively on both. UDF had 145.1k allocations/op on both. |

The isolated fresh-process object medians were 108.0 → 110.6 ms open and
111.0 → 111.0 ms repaired. The next compilation in each process was
5.6 → 4.8 ms open and 8.3 → 6.1 ms repaired. The open first-operation median
allocated 97.7 → 100.9 MB, versus 3.11 MB on the next operation on both
revisions. These results distinguish a cold prediction cost from steady-state
diagnostic construction. No sustained material regression was established.

| Finding | Current evidence and disposition |
| --- | --- |
| [#1086](https://github.com/MontFerret/ferret/issues/1086) Debugger trailing text | `F(1`, `1 +` and `1 2` still return the same trailing-input error. All three were rejected without evaluation. Defer the more actionable standalone diagnostics for debugger clients. |
| [#1087](https://github.com/MontFerret/ferret/issues/1087) Semantic text bounds | Duplicate-function and illegal-reassignment cases reproduced 65,566- and 65,568-byte messages. The parser-owned/display-bounded undefined-name control emitted 61 bytes. Keep as a compiler presentation follow-up with embedding and tooling impact. The parser qualification cannot establish a universal byte bound. |
| [#1088](https://github.com/MontFerret/ferret/issues/1088) Full-source inspection | Source inspection confirmed remaining lexer entry points. In the 64 KiB broken-template profile, 71.85% of sampled bytes came from the authoritative ANTLR input stream. The historical auxiliary uppercase-copy share was absent in that sample. The separate query-dialect profile was dominated by ANTLR prediction. Keep the broader source-inspection follow-up open. |
| [#1089](https://github.com/MontFerret/ferret/issues/1089) Valid-expression scaling | Valid calls at 32 and 256 arguments took about 0.26 and 2.16 ms. Valid addition chains at those sizes allocated about 5.5k and 72k objects per compile. Reproduced as an existing compiler scaling issue. Defer general parsing optimization. |
| [#1090](https://github.com/MontFerret/ferret/issues/1090) Human-readable Unicode snippets | The original CRLF input with `é` and an emoji still published a correct insertion at byte 12 and rendered its terminal caret one display column too far right. Keep renderer work tracked. Playground and VS Code selected the correct character in the structured Unicode fixture. |
| [#1092](https://github.com/MontFerret/ferret/issues/1092) Cold versus steady state | The first-operation comparison reproduced a large cache warm-up effect. Three fresh-process single-iteration UDF runs allocated 2.12–2.14 million objects each, versus the 145.1k/op steady-state median. Track the measurement reliability separately. |
| [#1078](https://github.com/MontFerret/ferret/issues/1078) Nonconstant MATCH | The arm containing an assignment can change the type seen by the alternate arm. Both APIs accepted one order and rejected the other with the same assignment error. Defer to the language semantics gate. |
| Ordinary-string escape, coarse WAITFOR and staged recovery | A dangling ordinary-string backslash still gets a closing-quote hint. The historical incomplete WAITFOR EVENT expression points at `EVENT`. A missing array comma delays discovery of subsequent independent repairs until it is fixed. These remain source-dependent recovery limitations. Propose narrow escape and localization entries if they lack a tracker. |
| Dependency-owned recognition costs | The malformed object profile still attributed substantial allocation to ANTLR tokens, buffering and prediction. The interval-read probes passed. Retain the distinction between bounded diagnostic construction and recognition costs, with follow-up under #1088/#1089 where applicable. |

### Validation commands and results

Run Core commands from the matching source archive. The scratch directory for
this run was `/private/tmp/ferret-task5.aLKHoi`. It contains source manifests,
probe scripts, screenshots, build information and timed logs. In the commands
below, `$q` is that directory, and `$overlay` and `$binary` select the
appropriate revision's scratch overlay and executable. The full local suite
used loopback access for HTTP and DNS. Initial sandbox runs hit listener
permissions, and the recovered runs exercised those tests.

| Command | Actual result |
| --- | --- |
| `make verify-full` | Exit 0, 190.54 s. Race-enabled unit and integration suites, security tests, spec harness, lint and Core CLI harness build. |
| `go test -count=1 ./pkg/parser/... ./pkg/diagnostics ./pkg/source ./pkg/compiler/... ./pkg/formatter/... ./pkg/debugger/... ./pkg/engine ./uapi . ./test/integration/compiler ./test/integration/formatter` | Exit 0, 18.55 s. Uncached focused diagnostic suites. |
| `make compile-32bit` | Exit 0, 4.41 s. Local Linux/386 cross-compilation of production and test packages. Hosted Linux/386 jobs executed the binaries. |
| `make fmt && diff -qr "$q/candidate" "$q/format"` | Exit 0, 17.43 s on the original clean copies, with Go 1.26.9 and pinned tools. No formatting differences. |
| `go test ./test/integration/compiler -run '^$' -fuzz '^FuzzParserDiagnosticEdits$' -fuzztime=60s -parallel=2` | Exit 0, 14,292 executions and 41 new interesting inputs. |
| `go test ./pkg/parser -run '^$' -fuzz '^FuzzLexerRecognitionBoundary$' -fuzztime=30s -parallel=2` | Exit 0, 45,746 executions and 56 new interesting inputs. |
| `TASK5_CORPUS="$q/fixtures/corpus-sources.json" go test -overlay="$overlay" -run '^TestTask5HistoricalCorpus$' -v -count=1 ./test/integration/compiler` | Exit 0 on both revisions, 15.36 s candidate and 18.48 s Task 4.3. Ordered result diff empty on the exact manifest. |
| `go run "$q/fixtures/audit_parser.go" "$q/fixtures/corpus-sources.json"` | Exit 0, 21.00 s. All 8,644 stream pairs matched. |
| `TASK5_EDITING="$q/fixtures/editing.json" go test -overlay="$q/fixtures/editing-overlay.json" -run '^TestTask5Interactive$' -v -count=1 ./test/integration/compiler` | Exit 0, 2.41 s. The probe checks contract, acceptance and projection. Its captured messages expose the WAITFOR defect. |
| `go test -mod=mod -count=1 ./internal/httpapi ./internal/runtimehost` in Playground | Exit 1, 4.13 s. Two old range expectations above. Both passed when selected with `-run '^(TestNativeUnicodeAndEOFDiagnostics\|TestFormatDiagnostics)$'` at the released pin. |
| `python3 "$q/fixtures/consumers.py" http` and `node "$q/fixtures/browser.mjs"` | Both exit 0. Candidate HTTP matrix and real browser fixture run. `node "$q/fixtures/browser-waitfor.mjs"` also exited 0 after capturing the incorrect WAITFOR message and its repaired control. |
| `go test -mod=mod -run '^(TestCompilerDiagnostics\|TestRuntimeVersionRoundTrip\|TestDebuggerRoundTrip)$' -v -count=1 .` in Wire's `test/ferret` module | Exit 0, 8.40 s, real gRPC round trips. |
| `python3 "$q/fixtures/consumers.py" exec` | Exit 0, 3.05 s. 80 CLI and Lab commands with builtin and local Wire runtimes. The probe checked exit status and absence of raw ANTLR messages. Reporter limitations are recorded above. |
| `go test -mod=mod -count=1 ./internal/diagnostic ./internal/workspace ./internal/language ./internal/lsp ./internal/integration` in ferretd and `python3 "$q/fixtures/consumers.py" lsp` | Both exit 0. The independent probe covered 20 stdio LSP states. |
| `make test vscode SUITE=conformance CASE=language.diagnostics` and `make test jetbrains SUITE=conformance CASE=language.diagnostics` in Editorium | Both exit 0, 30.61 s and 40.39 s. `CASE=execution.compile-failure` passed for VS Code and for JetBrains after the local staged manifest matched the daemon's reported version. |
| `node "$q/fixtures/vscode-visual.mjs"` | Exit 0, 4.78 s. Visible Problems panel confirmed partial repair, later full clearing, the Unicode mark and the positioned overflow notice. |
| `bash "$q/fixtures/bench.sh"` and `bash "$q/fixtures/cold.sh"` | Both exit 0. Six alternating samples each. Steady-state used `-test.benchmem -test.benchtime=100ms`, the valid UDF used `-test.benchtime=20x`, and cold runs used independently started probe binaries. The UDF cold control used the same filter with `-test.benchtime=1x`. |
| `go tool pprof -top -alloc_space "$binary" "$profile"` and `GOMAXPROCS=1 go run "$q/fixtures/scale.go"` | Exit 0. Profiles from `BenchmarkQueryDialectTemplateInspection`, the open 64 KiB template and the 1,024-property open object used `-test.benchtime=100x`. The scaling probe warmed each size and measured ten valid compiles. |
| Hosted exact SHA | The [build workflow](https://github.com/MontFerret/ferret/actions/runs/46954738464) passed all seven jobs, including Go 1.26 and 1.27, both Linux/386 jobs, race, security and static analysis. [CodeQL](https://github.com/MontFerret/ferret/actions/runs/46954738740) passed its Go analysis. |

Review covered the append-only diff, baselines, sample counts, source
coordinates, tracker links, and separation of candidate, pinned-release,
protocol and actual UI evidence. The qualification leaves production code and
downstream repositories untouched. Recheck the WAITFOR reproduction and its
independent controls before reopening the gate.

## Task 5.1 — WAITFOR operand ownership remediation

### Recognition trace and repair

The unmodified Core baseline was `ef7f9d4e4bcccaf1c2f04e35bee8538c023fc4e4`.
Compile and Analyze both rejected the Task 5 reproduction with the same
missing-TIMEOUT diagnostic. Inserting `0` after `>` made both operations
succeed. Removing `20ms` from that repaired program produced a genuine
missing-TIMEOUT diagnostic.

For the original source, the first callback carries an
`antlr.NoViableAltException`. The rule stack reaches `predicate` through
`expression` and `waitForPredicateWhenClause`. Both the reported offender
and the restored parser cursor are `>` at stream index 17. The preceding
default-channel token at that cursor is `)` at 15. Prediction also tried
`TIMEOUT` as an identifier and left it at the end of the tracking history
at 19. The authoritative stream already held the duration `20ms` at 21.
The expected set at the restored cursor includes operators, WAITFOR
clause keywords and EOF because it describes the prediction decision.

The general expression-boundary check had no clause case for this
prediction. The former WAITFOR matcher used the speculative end of history
and a prior WAITFOR token as evidence of a missing value. Recovery then
consumed `TIMEOUT` in the expression and reported the duration as trailing
input at program scope, where the same matcher attributed it to TIMEOUT
again. Moving matchers would leave the missing-value assertion unsupported.

The WAITFOR matcher now uses authoritative token positions and a bounded
view of the owning expression. The existing generated-rule validator
checks a local token view with one placeholder and verifies that the
generated tree assigns it to the proposed operand and the next keyword
to a complete clause. A live prediction failure in the same WAITFOR at
the insertion anchor supplies original failure evidence. Rewound and
ambiguous cases also check the original view through the verified boundary.
Temporary indices belong to the local view. The original lexer, token
indices, source coordinates and collector remain authoritative. Genuine
clause omissions require a generated value slot. A secondary callback
is suppressed only when its state ties it to reinterpretation of the
verified clause.

| Editing case | Baseline | Candidate |
| --- | --- | --- |
| VALUE predicate with `LENGTH(.) > TIMEOUT 20ms` | Missing TIMEOUT value at `[42,49)` | `Expected right-hand expression after '>'` at `[41,41)` |
| VALUE predicate with `LENGTH(.) + EVERY 20ms` | Missing EVERY value at `[42,47)` | `Expected right-hand expression after '+'` at `[41,41)` |
| VALUE predicate with `true AND TIMEOUT 20ms` | Missing TIMEOUT value at `[30,37)` | `Expected right-hand expression after 'AND'` at `[29,29)` |
| TIMEOUT expression with `2 + EVERY 20ms` | Missing EVERY value at `[38,43)` | `Expected right-hand expression after '+'` at `[37,37)` |
| EVENT filter with `LENGTH(.) > TIMEOUT 20ms` | Missing TIMEOUT value at `[57,64)` | `Expected right-hand expression after '>'` at `[56,56)` |
| Complete comparison and terminal `TIMEOUT` | Missing TIMEOUT value at `[44,51)` | Missing TIMEOUT value at `[44,51)` |

The permanent tests also cover an empty WHEN, repeated WHEN, EVENT TRIGGER,
nested WAITFOR, a keyword-named member, contextual variables and calls,
missing polling clause values, and an independently reparable declaration.
Each classified edit has a compiling counterpart. The parser test checks
that bounded validation preserves the authoritative token indices and cursor.
Coarse localization for a broken expression entirely inside a parenthesized
filter, and the earlier `IN` callback in some malformed EVENT sources,
remain distinct recovery limitations.

### Core requalification

The archived 2,161-source manifest retained 260 accepted and 1,901 rejected
inputs. All ordered diagnostic records matched the archived `ef7f9d4e`
result. Among the 49 interactive snapshots, the only record change was
the missing comparison operand in the Task 5 reproduction. The paired
repair and the remaining snapshots retained their acceptance, Compile and
Analyze agreement, portable diagnostic projection and Formatter behavior.

All 8,644 lazy and prefilled comparisons matched at limits 1, 2, 3 and 10.
At the default limit, 10 assignment failures published 10 repairs and 11
failures published 10 repairs plus overflow. At 64 and 256 parser
callbacks, 20 reports were classified. The separate 22-callback fixture
classified 20 and published 10 actionable diagnostics plus the cutoff
notice. The prior lexical, locality, independent-error, ordering and report
bound regressions passed, including the original Playground object edits.
The new qualification test fails on `ef7f9d4e` with the false TIMEOUT
diagnostic and passes on the candidate.

The candidate was the `ef7f9d4e` working-tree patch. Builds and full
verification used its snapshot at
`/private/tmp/ferret-task51.57R03y/core-final`. In the commands below, `$q`
is `/private/tmp/ferret-task51.57R03y` and `$history` is the Task 5 scratch
directory documented above. Core tests ran with Go 1.27.4 on Darwin/ARM64.

| Command | Result |
| --- | --- |
| `make verify-full` | Exit 0, 181.89 s. Included race-enabled unit and integration tests, the security suites, spec harness, lint and Core CLI build. The first pass found a second fixture-count assertion for the extended corpus, which was updated and reverified. |
| `go test -count=1 ./pkg/parser/... ./pkg/diagnostics ./pkg/source ./pkg/compiler/... ./pkg/formatter/... ./pkg/debugger/... ./pkg/engine ./uapi . ./test/integration/compiler ./test/integration/formatter` | Exit 0, 19.13 s, with loopback enabled for the public API HTTP fixture. |
| `make compile-32bit` | Exit 0, 17.60 s. Linux/386 production and test packages cross-compiled. |
| `GOTOOLCHAIN=go1.26.9 make fmt` and `diff -qr -x bin "$q/core-final" "$q/format-final"` | Exit 0, 19.49 s for formatting. The format tools produced an identical copy. |
| `go test ./test/integration/compiler -run '^$' -fuzz '^FuzzParserDiagnosticEdits$' -fuzztime=60s -parallel=2` | Exit 0, 70,712 executions on the final candidate. |
| `go test ./pkg/parser -run '^$' -fuzz '^FuzzLexerRecognitionBoundary$' -fuzztime=30s -parallel=2` | Exit 0, 682 executions on the final candidate. |
| `TASK5_CORPUS="$history/fixtures/corpus-sources.json" TASK5_EDITING="$history/fixtures/editing.json" go test -overlay="$q/corpus-overlay.json" -run '^TestTask5(HistoricalCorpus\|Interactive)$' -v -count=1 ./test/integration/compiler` | Exit 0, 11.98 s. The archived diagnostic diff is empty and the interactive diff contains the expected WAITFOR change. |
| `go run "$history/fixtures/audit_parser.go" "$history/fixtures/corpus-sources.json"` | Exit 0, 15.23 s. The stream comparison and admission fixtures matched the prior results. |

### Downstream requalification

Playground backend `607a6c4e`, website `4dfc3246`, and ferretd `6e839a3a`
used the original Task 5 sources in disposable copies. The rebuilt Go
consumers resolve Core to `$q/core-final` in `go version -m`. The standalone
daemon and the Editorium cache use the same binary. The editor extension
was built from Editorium `35ea2dc35`.

| Consumer | Evidence |
| --- | --- |
| Playground HTTP and real Brave 158.0.8127.92 browser | `bash "$q/fixtures/playground.sh"` exited 0 in 13.55 s. All 92 Analyze, Compile, Format and Execute checks and 23 browser snapshots passed. Problems navigation placed the insertion at UTF-16 `(0,41)–(0,41)`, selected the genuine TIMEOUT keyword at `(0,44)–(0,51)`, and cleared on repair. The object and Unicode controls still passed. |
| ferretd stdio | `python3 "$q/fixtures/consumers.py" lsp` exited 0 for all 23 states. The exact WAITFOR diagnostics were severity 1, code `SyntaxError`, and had the same UTF-16 ranges. The repaired document published an empty list. |
| Installed VS Code 1.148.0 | `bash "$q/fixtures/vscode.sh"` exited 0 in 5.39 s. The actual Problems view showed the missing operand at line 1, column 42 and navigated the caret there. It showed the genuine missing TIMEOUT at column 45 and cleared after repair. |
| Editorium native conformance | `make test vscode SUITE=conformance CASE=language.diagnostics` exited 0 in 11.97 s with the staged candidate daemon. |

The previous Task 5 findings about locationless notices, Lab Wire,
Playground’s pinned range expectations and other compatibility environments
remain separately tracked. The focused downstream run covered the local
browser and macOS VS Code. Hosted candidate workflows and the wider
environment matrix were outside this requalification.

### Performance

`bash "$q/fixtures/bench.sh"` exited 0 in 16.47 s. Six alternating
same-host runs used `GOMAXPROCS=1` and one process per sample. The WAITFOR
workloads used `-test.benchmem -test.benchtime=200ms`, and the existing UDF
benchmark used `-test.benchmem -test.benchtime=20x`. The table reports
rounded medians from `ef7f9d4e` to the candidate.

| Workload | ns/op | B/op | allocs/op |
| --- | ---: | ---: | ---: |
| Missing comparison operand | 1,005,877 → 1,010,472 | 1,015,063 → 1,022,074 | 13,579 → 13,488 |
| Missing operand in TIMEOUT before EVERY | 341,553 → 343,959 | 326,015 → 330,860 | 4,494 → 4,442 |
| Repaired WAITFOR | 1,162,439 → 1,147,971 | 1,121,156 → 1,121,150 | 14,889 → 14,889 |
| Existing valid UDF compilation, optimization None | 11,688,825 → 11,540,653 | 11,117,910 → 11,117,908 | 145,096 → 145,096 |

`benchstat` found no significant timing difference for either malformed
workload. The bounded token view increased allocated bytes by 0.69% and
1.49%, with fewer allocations on both cases. The valid controls had
stable allocation counts. The local validation runs after a parser
callback and reuses live failure evidence when the parser is still at
the insertion anchor. The draft that replayed that failure allocated
roughly twice as many objects in the comparison workload.

### Decision

**PASS for the Core interactive diagnostic beta gate.** The candidate
reports the missing comparison operand through Compile, Analyze, the
Playground Problems panel and the installed VS Code extension. A genuine
missing TIMEOUT value still points to its clause. The archived corpus,
repair controls, admission bounds and focused performance comparison
support clearing the blocker recorded in Task 5.

Final diff review checked scope, generated-rule ownership, callback
precedence, token identity, bounded validation, the corpus assertions and
the append-only qualification record. Review corrections covered
contextual WAITFOR member names, avoiding duplicate validation on live
failures, fixture counts and pinned formatting. The final checks passed
and the original Task 5 evidence was preserved byte for byte.

## Task 5.1 — Review fixes and requalification

Review of the first Task 5.1 candidate reopened the gate. The original edit
was fixed, but the review reproduced six more failures. These included two
cases where Core `ef7f9d4e` had correctly identified a missing TIMEOUT.
The focused tests reproduced the failures against the reviewed working tree
before the corrections below.

### Review findings and dispositions

| Finding | Final behavior and regression coverage |
| --- | --- |
| A contextual duration was called missing | With `LET TIMEOUT = 1ms`, `EVERY TIMEOUT = 2` still rejects the invalid suffix. Removing `= 2` compiles. A missing-value claim ahead of a keyword requires the repaired grammar to consume that keyword as a following clause. `TIMEOUT EVERY 20ms` retains its genuine TIMEOUT diagnostic. |
| An enclosing comma lost the TIMEOUT diagnostic | `RETURN {x: WAITFOR VALUE true TIMEOUT, y: 42}` highlights TIMEOUT at `[30,37)`. Inserting `1ms` compiles. Array and argument separators have corresponding controls. The generated EVERY rule can consume its own cap comma, including in the repair of `EVERY , 20ms`. |
| Statement keywords cut through a wait | A member named `.RETURN` allows the terminal missing TIMEOUT to be diagnosed. The shared member-name check also covers LET and VAR. In an EVENT filter, `true AND TRIGGER LET x = 1` reports the missing AND operand. The generated trigger rule recognizes the declaration. A separate declaration after a complete wait retains its own error. |
| Prediction rewound to the enclosing call | `RETURN LENGTH(WAITFOR VALUE [1] WHEN LENGTH(.) > TIMEOUT 20ms)` reports the insertion at `[48,48)`. The matcher checks the callee, uses the speculative keyword to locate a proposed repair, and requires the repaired argument list to consume the insertion and reach a real closing parenthesis. An invalid callee and a separate malformed argument retain their enclosing failure. |
| A long EVERY tail changed an earlier diagnostic | With either 25 or 26 terms in the EVERY duration, the original comparison still reports `[41,41)`. A later clause supplies a stopping point inside the 64-token budget. When an apparent clause keyword is itself an operand, the generated rule uses the remaining bounded lookahead. A regression uses a variable named `EVERY` immediately before the actual EVERY clause. |
| Reading an identifier to recognize ON exceeded the text bound | The validator checks token kind and source length before reading the spelling. A live parser probe on a 65,536-character identifier measured two full reads in the reviewed candidate and zero in the final candidate. The longest read fell from 65,536 to five runes. Both reported the same insertion at `[65568,65568)`. |

The public integration tests compare Compile and Analyze, assert message,
kind and byte span for the classified cases, and compile independent repairs.
The parser test instruments the source stream during validation. The changes
belong to parser diagnostics and its existing rule validator. All production
changes run on the diagnostic path.

### Qualification evidence

The final candidate is the working-tree patch on `ef7f9d4e`. In the commands
below, `$q` is `/private/tmp/ferret-waitfor-review.zxmDZX` and `$history`
is `/private/tmp/ferret-task5.aLKHoi`. Core commands ran from `$q/core`
on Darwin/ARM64 with Go 1.27.4. The comparison used the archived baseline
and the first Task 5.1 candidate at `/private/tmp/ferret-task51.57R03y/core-final`.

| Check | Result |
| --- | --- |
| `go test -count=1 ./pkg/parser/diagnostics ./test/integration/compiler -run 'TestWaitForClauseBoundary\|TestSyntaxErrorsWaitfor'` | Passed, including repaired controls, contextual keywords, comma ownership, call rewind, the recovery-window boundary and the bounded-read assertion. |
| `go test -count=1 ./pkg/parser/... ./pkg/diagnostics ./pkg/source ./pkg/compiler/... ./pkg/formatter/... ./pkg/debugger/... ./pkg/engine ./uapi . ./test/integration/compiler ./test/integration/formatter` | Passed in 41.10 s with loopback enabled. |
| `make verify-full` | Passed in 177.79 s, including race-enabled tests, security and specification suites, lint and the CLI build. |
| `TASK5_CORPUS="$history/fixtures/corpus-sources.json" TASK5_EDITING="$history/fixtures/editing.json" go test -overlay="$q/corpus-overlay.json" -run '^TestTask5(HistoricalCorpus\|Interactive)$' -v -count=1 ./test/integration/compiler` | Passed in 31.21 s. All 2,161 ordered diagnostic records matched both comparison revisions. The 49 interactive states matched the reviewed candidate. The original WAITFOR correction was the sole change against the baseline. |
| `go run "$history/fixtures/audit_parser.go" "$history/fixtures/corpus-sources.json"` | Passed in 25.85 s. All 8,644 lazy/prefilled pairs matched, and the admission, overflow and cutoff records matched the previous run. |
| `go test ./test/integration/compiler -run '^$' -fuzz '^FuzzParserDiagnosticEdits$' -fuzztime=60s -parallel=2` and `go test ./pkg/parser -run '^$' -fuzz '^FuzzLexerRecognitionBoundary$' -fuzztime=30s -parallel=2` | Both passed with 58,785 compiler executions and 10,604 lexer executions. |
| `make compile-32bit` and `GOTOOLCHAIN=go1.26.9 make fmt` | Linux/386 cross-compilation passed in 11.64 s. Formatting passed in 15.04 s on a disposable copy. `diff -qr -x bin "$q/core" "$q/format"` was empty. |
| `go run "$q/reads.go"` on both Task 5.1 candidates | Passed. The source-read comparison above used the same input, tracking history and live listener. |
| `bash "$q/fixtures/playground.sh"` and `python3 "$q/fixtures/consumers.py" lsp` | Passed in 13.45 s and 1.21 s. All 108 HTTP checks, 27 real browser states and 27 stdio LSP states passed. Brave navigated to the comparison insertion at column 41, the call insertion at 48, and the object’s TIMEOUT range at 30–37, in zero-based UTF-16 units. |
| `bash "$q/fixtures/vscode.sh"` and `EDITORIUM_VSCODE_TEST_EXECUTABLE="$q/bin/code-test" make test vscode SUITE=conformance CASE=language.diagnostics` | The installed VS Code workbench passed in 8.67 s. Its Problems view located the original, terminal TIMEOUT, call and object cases at one-based columns 42, 45, 49 and 31, and cleared on repair. Native conformance passed in 10.45 s. An earlier harness run timed out with its cached editor. The successful run selected the installed executable explicitly. |

Both Go consumers resolved Core to `$q/core` in `go version -m`. The daemon
in the Editorium conformance archive matched the daemon used by the workbench
and stdio probe byte for byte. Downstream revisions and platform scope were
the same as in the first Task 5.1 qualification.

### Performance

`bash "$q/fixtures/bench.sh"` completed in 24.71 s. Six samples per revision
covered all six execution orders on the same host with `GOMAXPROCS=1`.
WAITFOR samples used a 200 ms benchmark duration and the valid UDF samples
used 20 iterations. Times below are medians. Percentages compare the final
candidate with `ef7f9d4e`.

| Workload | Baseline µs/op | First candidate µs/op | Final µs/op | Final B/op change | Baseline → final allocs/op |
| --- | ---: | ---: | ---: | ---: | ---: |
| Missing comparison operand | 1,071.1 | 1,065.0 | 1,079.5 | +0.69% | 13,579 → 13,487 |
| Missing operand in TIMEOUT before EVERY | 359.8 | 361.5 | 365.3 | +1.49% | 4,494 → 4,442 |
| Repaired WAITFOR | 1,230.4 | 1,213.7 | 1,223.6 | <0.01% decrease | 14,889 → 14,889 |
| Valid UDF compilation, optimization None | 12,356.3 | 12,165.0 | 12,238.5 | <0.01% decrease | 145,096 → 145,096 |

`benchstat` found a 1.52% time increase for the malformed TIMEOUT case
against the baseline (`p=0.026`). The three other timing comparisons against
the baseline and all four against the first candidate were within sample
variation. The final fixes saved one further allocation in the comparison
case. Both valid controls kept their allocation counts across all revisions.

### Decision

**PASS for the Core interactive diagnostic beta gate after the six review
fixes.** Compile, Analyze, the Playground and installed VS Code identify the
missing right-hand operand at byte 41 in the original report. They select
the TIMEOUT keyword when the duration is genuinely missing and clear the
diagnostic after repair. The archived corpus and admission results match,
and the live parser now recognizes ON without reading an entire identifier.

One existing recovery limit surfaced during review. With an incomplete
WAITFOR comparison followed by a separate incomplete LET declaration, the
baseline parser produced one callback for the two errors. The final candidate
reports the comparison first. Repairing it exposes the declaration error.
