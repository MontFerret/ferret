# Function and workload usage assessment

## Corpus and limits

The [inventory](evidence/corpus.csv) contains 326 Core declarations/literals with
a first `CallContext` parameter and 224 contrib library declarations/literals
with a first context parameter. These are **syntax-shaped candidates**, including
helpers and overloads, not a count of independently registered public functions.
The scanner records direct method syntax, calls receiving the named context,
and resource-related selector hints. It does not prove transitive resource
freedom, resolve aliases, or assign purity. Nested syntax can overlap between
rows. No percentages of real workloads are inferred from this inventory.

Core is pinned to `8a328d479cdc6884420767fca009d9ba7d6b99c0`;
contrib to `cc618dbf9eadf7afb92bfeee35d382f75c923342`; examples to
`ad586fe6b1476aecf54a7c9cdeb1db3e0f8bfab0`. The example manifest preserves
[paths and hashes](evidence/example-files.json). All three are independently
snapshotted; their source repositories are unchanged.

The contrib revision still declares many callbacks with `context.Context`,
including wrappers returning runtime function types. It has not been adapted
here to the pinned Core CallContext API. Its implementation paths are useful
qualitative evidence, not correctness-equivalent executable v2 benchmark fixtures.
Browser, database, and external-service examples were inspected, not represented
as measured end-to-end workload frequencies.

## Manually traced sample

Core source paths below are relative to
[the pinned Core tree](https://github.com/MontFerret/ferret/tree/8a328d479cdc6884420767fca009d9ba7d6b99c0/pkg/stdlib).
The sample deliberately includes direct, transitive, conditional and borrowed
behavior rather than classifying a function by its name or return type.

| Function/path | Context and lifetime behavior observed |
| --- | --- |
| `math/abs.go`: Abs | Ignores CallContext; validates and computes a number. Ordinary allocation/boxing is still separate from invocation bookkeeping. |
| `datetime/now.go`: Now | Ignores context but reads the clock. Context independence is not purity. |
| `strings/regex.go`: RegexTest/RegexReplace | Ignore context; compile and execute a Go regexp. No managed resource declaration follows from that fact. |
| `strings/regex.go`: RegexFindAll | Passes context into output Append, although the constructed native array is in-memory. Syntactic context forwarding does not establish external resource usage. |
| `utils/wait.go`: Wait | Converts using context and waits on Done or a timer; stops the timer on cancellation and returns the context error. No managed resource result is produced. |
| `random/int.go`: Int | Resolves the session random source through context and draws from it. A resource-free result still depends on a session service. |
| `io/fs/read.go`: Read | Resolves the filesystem reader through context; returns bytes rather than an escaping file handle. |
| `io/net/http/request.go`: REQUEST/execMethod/makeRequest | Forwards context through parameter reads, service lookup, optional codec selection, and HTTP execution. The returned Binary does not describe those context requirements. |
| `collections/reverse.go`: Reverse | String path computes directly; List path calls Length/At/Append and BuildCollection. A host list can require a managed destination and rollback. One public function has input-dependent resource behavior. |
| `objects/merge.go`: Merge/MergeMutable | Immutable merge builds a destination and rolls it back on population failure; mutable merge borrows and changes its target. Context propagates through normalization, iteration, copying and backend operations. |

Contrib paths are relative to
[the pinned contrib modules](https://github.com/MontFerret/contrib/tree/cc618dbf9eadf7afb92bfeee35d382f75c923342/modules).

| Function/path | Context and lifetime behavior observed |
| --- | --- |
| `web/article/lib/extract.go`, `helpers.go`, `core/context.go` | Extractor lookup uses an ordinary context value; a string input needs no browser resource. Page/document/element inputs borrow existing host values and propagate context while reading them. |
| `csv/lib/decode_rows_stream.go` | Context participates in SDK option decoding; the returned iterator has its own declared wrapper/lifetime. An iterator result alone does not show whether the callback consulted context. |
| `db/sqlite/lib/lifecycle.go` | Open decodes options with context and delegates resource creation; Begin delegates to a connection; Commit/Rollback/Close operate on an existing handle while ignoring the supplied context. Those operations still have lifetime effects. |
| `document/pdf/lib/open.go` | Captures immutable module options, validates a path, and delegates context-aware filesystem/resource opening. Shared configuration does not replace invocation state. |
| `net/rest/lib/client.go` | Decodes configuration using context and constructs a reusable queryable client. Later query execution is a distinct lifetime and context boundary. |
| `security/jwt/lib/inspect.go` | Captured configuration is shared, while context is passed through inspection and conversion. Producing an ordinary Object does not imply context can be removed. |

## Dynamic invocation evidence

The trace overlay changes only the disposable VM's host-dispatch path. It counts
`callDescriptor.DisplayName` immediately before callback entry through a
research-only context hook. It is never used in a timing or memory campaign.
The [trace fixture](fixtures/trace.go.txt) executes twelve unchanged local Core
examples with their documented sample parameters; the replay driver requires
all twelve named leaves to pass. The five dynamic clamp invocations in
`basics/functions.fql` and the two sums/one round in the shopping cart are explicit
independent controls for the instrumentation.

Some examples execute no host functions even though they exercise loops,
filtering, grouping or pattern matching. The normalization example dynamically
calls trim repeatedly through UDFs and nested loops; static callback composition
cannot predict that frequency. Counts are in
[example-traces.jsonl](evidence/example-traces.jsonl); they describe only this
corpus and these parameters. Source helpers, UDFs, intrinsics and VM operations
are not counted as host invocations.

## Controlled workload measurements

The [VM fixture](fixtures/vm.go.txt) runs identical compiled 128-call workloads
against each VM overlay. It verifies actual callback counts and private
open/close counts. The scenarios are ignored context, ordinary values, deadline/
cancellation reads, an actual rnd context service lookup, borrowing, conditional
private acquisition (8/128), complete private acquisition, physical private
release failures, mixed acquisition (64/128), derived contexts, two joined workers
per callback, a nested VM executing a host callback, and protected retry
(256 callback attempts). The nested row's normalization counts outer callbacks;
its inner invocations are additional work and are explicitly not a pure dispatch
cost. Acquisition ratios are fixture parameters, not corpus estimates.

Production VM admission remains unavailable before 2.7e. Private fresh cursors
therefore use the baseline's standalone operation semantics. Separate component
fixtures measure the staged managed permit/acquisition machinery. Their costs
must not be charged to every current production host invocation.

The separate [escaping-resource fixture](fixtures/mixed.go.txt) returns eight
new legacy resources among 128 callbacks. It checks that all eight remain open
until Result.Close and that each closes exactly once afterward. Its
[six-sample comparison](evidence/mixed-escaping-medians.md) measures the existing
result-discovery lifetime, separately from private temporary operations and the
staged acquisition ledger. The selected ratio is a fixture parameter.
