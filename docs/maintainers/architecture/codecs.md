# Codec I/O

`pkg/encoding` owns content-type registration and the runtime-value codec
contract. JSON and MessagePack implement context-aware synchronous I/O:

```go
Encode(ctx context.Context, dst io.Writer, value runtime.Value) error
Decode(ctx context.Context, src io.Reader) (runtime.Value, error)
```

The caller lends I/O only for the operation. Codecs never close it, retain it, or
use it after returning. Write buffers may be reused when Write returns. Success
completes codec-owned writes and flushing; callers flush, finalize, and close
their own wrappers. Failure may leave a written prefix or consumed input.
Non-nil I/O errors retain their identity. A short write without an error returns
`io.ErrShortWrite` and stops without retrying.

`EncodeBytes(ctx, enc, value)` uses a bytes.Buffer and returns its written prefix
with any encoding error. `DecodeBytes(ctx, dec, data)` uses bytes.NewReader.
Atomic publication requires buffering and checking encoding success before
publishing those bytes. There is no compatibility interface for the former
byte methods. SDK host-value codecs and bytecode serialization are independent.

## Hooks and contexts

Encoder hooks run recursively in depth-first order for visited runtime values:

```go
type PreEncoderHook func(context.Context, runtime.Value) error
type PostEncoderHook func(context.Context, runtime.Value, error) error
type PreDecoderHook func(context.Context) error
type PostDecoderHook func(context.Context, runtime.Value, error) error
```

Decoder hooks run once per operation. Their post-hook receives the materialized
value on decoding success and runtime.None on decoding failure. Same-kind hooks
run in registration order and stop at the first hook error. A pre-hook failure
skips the operation and its post-hooks; ancestor encoder post-hooks still see
descendant failures. Joined errors preserve operation and hook causes.

Contexts reach hooks and runtime capabilities. Built-ins reject nil contexts and
nil or typed-nil readers/writers with errors wrapping runtime.ErrInvalidArgument.
Argument validation precedes ownership discovery and cancellation, so invalid
I/O remains an invalid-argument failure even with a canceled context.

After validation, encoding binds the optional ownership callback and completes
stored-root discovery before checking cancellation directly. This check also
observes cancellation during discovery and returns before user hooks,
serialization, or writes begin. Decoding checks cancellation directly after
validation, before hooks or reads; it has no source-root discovery phase.

Once an operation starts, built-ins check cancellation at bounded I/O boundaries,
every 256 traversal values/tokens, and between large payload chunks. They avoid
ctx.Err calls on every item. Arbitrary blocking
I/O and context-free custom marshalers cannot be forcibly interrupted.
Context-free Go MarshalJSON protocols use background context only at that
unavoidable boundary; stdlib and HTTP adapters use their caller's context.

When a codec-owned iterator's release panics, the encoder captures the panic
as a structured cleanup error. Returned read and release failures are joined.
If a read panic is already unwinding, that original panic propagates after
the cleanup attempt. The [materialization qualification record](resource-ownership-qualification.md#task-27g--materialization-and-retained-debugger-completion)
describes staged borrowed traversal; the explicit traversal now takes the
[producer-granted cursor contract](resource-ownership-qualification.md#task-27h--operation-local-resource-management).

## Implementations and materialization

Built-in codec values share immutable hook configuration through a private
pointer. The zero value needs no configuration allocation. Configurers publish
independent snapshots, and each operation borrows its configuration once;
recursive encoding does not copy hook slices at every value. This also avoids
allocating a copy of the codec when passing a concrete value to `EncodeBytes`.

After validation, root discovery, and the initial cancellation check, exact
`bytes.Buffer` destinations can encode a native String, Duration, or non-nil Regexp root
without borrowing traversal state. This requires no encoder hooks or adoption
callback. JSON accepts unescaped ASCII text up to 4,089 bytes; MessagePack accepts
strings shorter than 32 bytes using its fixstr representation. Both retain the
traversal step and final cancellation check. Other values and destinations use
normal traversal. JSON retains already-formatted native root text when its
shortcut declines it and uses the normal pooled string writer, avoiding repeated
duration formatting. The collecting helper has no separate codec dispatch API.

JSON writes numbers, containers, escaped strings, and Base64 progressively.
NaN and positive or negative infinity are rejected with an
`encoding/json.UnsupportedValueError` instead of being written as JSON numbers.
Numeric scratch and bounded 4 KiB payload scratch avoid container materialization
for generic iterables. Custom marshalers and generic Go-value fallbacks may
buffer. Its standard JSON tokenizer handles fragmented readers and strictly
rejects extra roots, malformed separators, and truncated containers; integer
width is preserved.

Exact `*bytes.Buffer` destinations use direct checked writes and available
capacity for numeric formatting. Hook-free native JSON ranges collect at most
4 KiB of numeric output between checked buffer writes, while retaining traversal
cancellation checks. Arbitrary writers, including wrappers around a buffer,
retain immediate checked writes so hooks and iterators observe failures during
traversal. JSON literals use reusable scratch without per-value allocations.
String encoding copies unescaped ASCII runs within the same payload checkpoints;
escaping, Unicode output, and invalid-UTF-8 replacement retain their existing
behavior.

MessagePack connects the dependency encoder/decoder to borrowed I/O through a
short-write and cancellation adapter. Its pooled encoding state owns both the
dependency encoder and checked writer. Instances are reset on every operation
and release I/O, contexts, discovery callbacks, and custom encoder settings on
every exit. Output bytes belong to the collecting caller, not the pool.
An exact-buffer adapter is selected once per operation and shares the base
writer's cancellation counters and sticky error. Normal strings and map keys
still use the dependency encoder, including settings changed by custom encoding
earlier in that operation. Wrappers around buffers retain generic checked I/O.
Hook-free MessagePack ranges without a discovery callback encode native integers
directly, retaining sampled cancellation; the same rule applies to exact integer
map values after key encoding. Native string keys avoid an interface method call,
while host-defined keys retain their String method. Other values and configured
operations use the ordinary visitor.
Generic iterables still materialize to
determine the length required by a MessagePack container header. Decoding in both
formats returns a fully materialized runtime.Value and may read ahead. This is
not a constant-memory guarantee or a lazy decoding API.

Both encoders borrow the source value and traverse with runtime.ForEachIter.
Under explicit traversal (the detached materialization path) the iterator
handle takes the producer's cursor grant through `runtime.OpenScopedCursor`:
admission authority comes from the operation's issued context, while the
visitor context reaches the producer so a host map that replaces it keeps its
presentation values without gaining authority. The operation's context also
keeps deciding the budget, cancellation and revocation of a fresh cursor, so a
replacement visitor context can neither hide a canceled operation nor outlive
its invocation. A borrowed grant and an
undeclared `Iterate` result are loans; a fresh grant is reserved against the
result's account before its factory runs and settled once at encoder exit. The
legacy operation keeps its identity rule until Task 2.7e: it owns only a
distinct acquired iterator, and an iterator that is the source itself, or
shares its runtime.Resource identity, remains with the source's owner. Managed
source and iterator wrappers share an identity when they expose the same
canonical acquisition. ID-only resources share an identity when their numeric
IDs match. A mixed pair represents distinct resources. Non-comparable resource
aliases require runtime.Resource for stable identity. The encoders do not
change runtime.ForEach's cleanup contract for other callers.

Distinct acquired iterators close once after traversal and child encoding,
including on failure and cancellation. MessagePack collects the items, encodes
the collected list after successful traversal, then closes the iterator. Joined
non-EOF traversal failures remain errors even when another cause is io.EOF.

Native materialization lends one private, synchronous discovery callback through
the operation context. Both built-ins cache it once per encoding operation in a
private operation context wrapper, without replacing contexts passed to hooks or
host capabilities. Codecs report values; the callback registers them with
vm.Result. Concrete JSON/MessagePack
codec types, including configured and pointer instances, use this callback alone.
Custom codecs and decorators retain the injected ownership pre-hook for
compatibility; selection uses Go type rather than content type.

The root and successful iterator yields, host List.At results, and host map
callback values and keys acquire ownership before cancellation checkpoints,
key/separator writes, and user hooks can abandon them. Discovery scans only
concrete runtime.Array and runtime.Object storage at these acquisition boundaries
and around hooks or container failures. MessagePack also scans its collected
buffer before hooks and when hooks or failure can leave changed stored children.
Ordinary recursive visits register directly, keeping successful hook-free
traversal linear. Hook and failure rescans may repeat stored graph walks.
The iterative walker completes
independently of cancellation, resets cycle protection for each discovery, and
reuses scratch. Repeated containers are rescanned to discover later mutations.
It never evaluates host capabilities or lazy collections, runs marshalers, or
reads further iterator values merely to discover resources. Discovery does not
change which values receive user encoding hooks.

Result identity deduplication recognizes managed acquisitions, legacy numeric IDs
and comparable plain closers. Plain dynamically non-comparable closers have no
safe identity and need runtime.Resource to deduplicate aliases. Direct codec
calls without the callback retain caller-owned cleanup. Callback and traversal
scratch are borrowed only for materialization; pools release operation state
before reuse.

Iterator close errors join encoding errors before the parent's post-hooks. The
VM result remains responsible for closing adopted source
and child resources. Direct codec callers retain that responsibility themselves;
a fresh cursor grant met outside any issued scope is a standalone operation that
settles its cursor before the encoding call returns. Under a context that only
derives from an issued one it is refused instead.

Native and UAPI output remain eager and byte-backed. Native materialization
collects into an owned buffer with the original invocation context; before-run
replacement contexts remain execution-only. Debugger materialization receives
the active execution or resume-command context. Successful zero-byte encoding
produces present empty Content; failed zero-byte encoding leaves Content absent.
Nonempty error prefixes have LengthKnown=false. Encoding and cleanup error
identities and result/session cleanup ordering remain
intact. Collected data survives codec scratch reuse and result/session closure.
Query execution, record iteration, and the output lifecycle are unchanged.

## JSON nesting

The JSON codec limits how many arrays and objects are open at once, and applies
one limit to encoding and decoding. A scalar root has depth zero. Every open
container adds one, including an empty one; native ranges and iterables count as
arrays. MessagePack has no such limit.

`json.Default` and the zero `Codec` use `json.DefaultMaxDepth`, which equals the
ceiling `json.MaxDepthLimit` of 10,000. That is the nesting `encoding/json`
itself accepts, so standard validation never rejects encoded documents for their
depth, and documents that standard tools accept keep decoding. The guarantee
covers nesting only: raw fragments and custom marshaler output are measured, not
validated, and can still be invalid JSON. Earlier versions could encode deeper
values, which standard validation then rejected. Hosts choose a lower limit when
they construct a codec:

```go
codec, err := json.New(json.WithMaxDepth(256))
```

Limits below 1 or above the ceiling return an error wrapping
`runtime.ErrInvalidArgument`. Configuration is immutable, codecs derived through
`EncodeWith` and `DecodeWith` keep it, and a codec can be shared by concurrent
calls. A registered codec carries its limit to every consumer that resolves it
from the context. `ENCODING::JSON_PARSE`, `ENCODING::JSON_STRINGIFY` and HTTP
request bodies do so, return lookup errors, and use `json.Default` only when the
context has no registry.

Exceeding the limit returns `json.ErrMaxDepthExceeded`. When the encoder reaches
the limit with the same container open twice, it returns `json.ErrCyclicValue`
instead. Repeated references in an acyclic value are not cycles. Containers are
identified by pointer, so a cycle longer than the limit, or one through host
values that are recreated on each access, is reported as excessive depth. Either
failure can leave a written prefix.

VM objects and aggregate collectors are traversed within the current operation,
so their levels count and they receive the operation's context and cancellation.
This includes a VM value that is boxed directly or inside Go maps, slices and
arrays: `encoding/json` writes those containers, and each VM value in them
continues the same traversal. A VM value behind a struct field or another pointer
in a boxed Go value is not covered. `encoding/json` calls its `MarshalJSON`, which
starts a new encode with `json.Default`, so a cycle through it is not stopped.
User hooks and resource discovery see the value
itself but not its descendants, and the context passed to descendants carries no
value adopter, so an encode that one of them starts keeps its own values.

Map keys are written as text, which adds no nesting to the document. Native
containers and VM values used as keys, and the grouping keys of an aggregate
collector, are formatted within the operation: a cyclic key returns
`json.ErrCyclicValue`, and a key nested beyond `json.MaxDepthLimit` returns
`json.ErrMaxDepthExceeded`. Cancellation is sampled between their elements.

Output from other `MarshalJSON` methods, `RawMessage`, and the `json.Marshal`
fallback is measured before it is written, with a cancellation check for every
4 KiB. Depth failures reported by `encoding/json` itself also match
`json.ErrMaxDepthExceeded` and keep their cause. Recursion inside a host
marshaler or a host `String` method, including one that calls a codec again, is
outside the codec's control.

## Performance evidence

JSON/MessagePack encoding and decoding, borrowed I/O, iterator ownership, and
native materialization benchmarks are recorded in the linked
[historical codec streaming migration report](https://github.com/MontFerret/ferret/blob/e45153dfd59c98b85313f4fa64fb9bf6fa6c854f/docs/maintainers/architecture/codec-streaming-migration.md). The report
separates collecting buffers, cancellation, hooks, callback registration, and
stored discovery costs from the durable contracts above.

The [subsequent encoder optimizations](https://github.com/MontFerret/ferret/commit/3995763121b92b67f07484af1ca766e5c5235e80)
introduced reusable encoder configuration and a JSON ASCII fast path. The
current [collecting](../../../pkg/encoding/encode_bench_test.go) and
[writer](../../../pkg/encoding/io_bench_test.go) benchmarks cover codec interface
conversion, buffer collection, and writes to caller-owned destinations.
