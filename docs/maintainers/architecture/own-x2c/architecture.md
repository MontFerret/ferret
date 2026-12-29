# Candidate architecture and API

All candidates share one owner model, taken unchanged from the
[OWN.X2 contract](https://github.com/MontFerret/ferret/blob/281c49c996467968961f163693d415c55792fe04/docs/maintainers/architecture/own-x2/contract.md):
a lazy account per execution, `charged = reserved + private + published + settling`,
live duties in a doubly linked list, reverse-acceptance drain, a terminal seal,
and handoff of the account, limit and charges to the raw result. Records are
fresh and never reused. The candidates differ only in **how authority reaches
the code that acquires**.

| ID | How authority arrives | Lifetime of the authority | Cost on a call that acquires nothing |
| --- | --- | --- | --- |
| **A** | The run's one `context.Context`. A 48-byte value that embeds the caller's context and answers one private key with itself. | Run start to terminal seal | None. The VM passes the context it already passes. |
| **B1** | A plus `sdk.Scope`: a derived context whose acquisitions are private until published and end with the scope. | Scope entry to scope exit | None outside a scope. One 112-byte allocation per scope. |
| **B2** | A plus region marks: read the account's acceptance sequence before and after a call and move what the call accepted into a private set. Exact only when no other goroutine of the execution acquires during the bracket. | The bracketed call | Two atomic loads per bracket. No allocation unless the call acquired. |
| **C1** | A fresh derived authority per native or capability call, revoked at return. | One call | One 48-byte allocation per call. |
| **C2** | As C1, from a single-use arena of 64 records. | One call | No allocation count, 50 B per call, and a retained view pins its chunk. |
| **X2T** | Control: the authority is a typed argument of an opt-in producer, as in OWN.X2. | As A | None, but every acquiring interface is duplicated. |

Not prototyped, as the brief requires: goroutine-local storage, unsafe or stack
inspection, global or per-execution "current operation" state, reusable tokens
and generation counters.

## The execution context

```go
type authority struct {
    context.Context                  // the caller's context: values, Done, Err, deadline
    acct  atomic.Pointer[account]    // created by the first acquisition
    up    *authority                 // enclosing authority, nil for an execution
    priv  *privateSet                // set for a scope
    state atomic.Uint32              // active or sealed
    meta  uint32                     // limit, kind, join policy
}

func (c *authority) Value(key any) any {
    if _, ok := key.(authorityKey); ok {
        return c
    }
    return c.Context.Value(key)
}
```

`Done`, `Err` and `Deadline` are promoted from the embedded context, so the
execution context has the caller's own cancellation channel and Go's
propagation takes its direct path. Every standard derivation
(`WithValue`, `WithCancel`, `WithTimeout`, `WithoutCancel`) finds the authority
through `Value`. Admission then checks, in order: the authority and every
enclosing authority are unsealed; the **execution's own** context is not done;
the caller's derived context is not done. A derived context can therefore only
restrict. The check is repeated under the account lock at commit, so a factory
that loses a race with the terminal is rolled back.

Source: [`experiments/own/own.go`](experiments/own/own.go),
[`experiments/own/scope.go`](experiments/own/scope.go).

## Additive API

Everything below is new. No released declaration changes
([API oracle](experiments/evidence/apidiff.txt): 0 lines removed from
`pkg/runtime` and `pkg/sdk`).

```go
package sdk

func Acquire[T io.Closer](ctx context.Context, open func(context.Context) (T, error)) (T, error)
func AcquireGrant[T io.Closer](ctx context.Context, open func(context.Context) (T, error)) (T, Grant, error)
func Adopt(ctx context.Context, resource io.Closer) (Grant, error)

func Scope(ctx context.Context, fn func(context.Context) error) error
func OpenScope(ctx context.Context) (context.Context, ScopeHandle)

func Standalone(ctx context.Context) (context.Context, func() error)

func (Grant) Release() error   // early settlement, idempotent
func (Grant) Publish() error   // move a private duty to the execution
func (ScopeHandle) End() error

var ErrUnmanaged, ErrExpired, ErrResourceLimit error
```

| Call | Order of events | On failure |
| --- | --- | --- |
| `Acquire` | Find authority, admit, reserve one unit, call `open`, commit. | Refusal happens before `open`. An `open` error is returned unchanged. A value returned with an error, a lost commit and a panic return the unit; the first two close the value. |
| `Adopt` | Admit and commit an already open resource. | Custody stays with the caller. There is no pre-open refusal, so it is for resources the caller could not open through `Acquire`. |
| `Scope` | Derive a private scope, run `fn`, seal, wait for in-flight factories, release what was not published in reverse order. | Runs on error and panic. Cleanup errors are joined to the primary error. |
| `Standalone` | Create a caller-owned authority. | The returned function is its disposal boundary. Nothing falls back to it implicitly. |

Where the duty lands is decided by the innermost authority that `ctx` carries:
an operation scope (private), else the execution or the converting result
(published). A context with no authority yields `ErrUnmanaged` and `open` is
never called.

VM and engine internals, not public: begin, seal, abort, handoff, the result's
one conversion authority and result close. The research patch adds
`vm.Result.ConversionContext` for the harness only.

## Author examples

A native function with the released signature:

```go
func Connect(ctx context.Context, dsn runtime.Value) (runtime.Value, error) {
    conn, err := sdk.Acquire(ctx, func(ctx context.Context) (*Conn, error) {
        return dial(ctx, dsn.String())
    })
    if err != nil {
        return runtime.None, err
    }
    return conn, nil
}
```

A capability getter that lends on one key and opens on another, with the
released `KeyReadable` method set:

```go
func (p *Provider) Get(ctx context.Context, key runtime.Value) (runtime.Value, error) {
    if key.String() == "app" {
        return p.app, nil                       // a loan: nothing is registered
    }
    return sdk.Acquire(ctx, p.checkout)         // refused before opening at capacity
}
```

A fresh cursor. The acquisition is the declaration: a consumer that brackets
the traversal ends it at loop exit, and an `Iterate` that acquires nothing is a
loan:

```go
func (t *Table) Iterate(ctx context.Context) (runtime.Iterator, error) {
    cur, err := sdk.Acquire(ctx, t.openCursor)
    if err != nil {
        return nil, err
    }
    return &rows{cur: cur}, nil
}
```

Private work with a published result:

```go
func (p *Provider) Length(ctx context.Context) (runtime.Int, error) {
    var n runtime.Int
    err := sdk.Scope(ctx, func(ctx context.Context) error {
        session, err := sdk.Acquire(ctx, p.openSession)   // ends with the scope
        if err != nil {
            return err
        }
        n = session.Count()
        return nil
    })
    return n, err
}
```

A third-party interface that Ferret has never seen
([`experiments/extmod`](experiments/extmod/extmod.go)):

```go
type Fetcher interface {
    Fetch(ctx context.Context, id string) (*Session, error)
}

func (b *Backend) Fetch(ctx context.Context, id string) (*Session, error) {
    return sdk.Acquire(ctx, func(context.Context) (*Session, error) { return b.open(id) })
}
```

## What consumers must do

Producers need no VM cooperation. The unmodified baseline VM already forwards
the caller's context to every native and capability call, so Tier 1 of the
experiments runs the whole capability matrix on untouched alpha.64 interfaces
and an untouched VM by beginning the execution context outside `vm.Run`.

Prompt release of traversal-local work does need the consumer. Without it a
fresh cursor stays published until the terminal: safe, but late, and it holds
capacity ([`TestUnmodifiedConsumerReleasesLate`](experiments/tier1/counterexamples_test.go)).
The [research patch](experiments/patches/baseline.patch) on the baseline,
320 added and 17 removed lines in eight files, does the following:

| Site | Change |
| --- | --- |
| `vm.Run` | Begin the execution context, abort on failure, hand off to `vm.Result` on success. |
| `OpIter` | Bracket `Iterate`. If it acquired, wrap the iterator so the existing `CLOSE` and failure paths end the traversal scope. An environment switch selects region marks (B2), an exact derived scope kept for the loop (B1), or an exact scope ended at once when `Iterate` acquired nothing. |
| `runtime.ForEach`, `ToList`, `ToMap` | The same bracket, with released signatures. |
| `vm.Result.Close` | Drain the inherited account. |
| `pkg/sdk/own.go` | The additive surface above. |

Legacy `io.Closer` tracking is left in place, so the comparison isolates the
incremental cost.

The baseline's own suites for `pkg/vm`, `pkg/runtime`, `pkg/sdk`, `pkg/engine`
and `pkg/stdlib` pass on the patched tree. One integration test does not
([regression log](experiments/evidence/regress.txt)):
`TestStdlibCompletesBeforeVMCancellationBoundary` uses a fixture that requires
the iterator to receive the **identical** context value that was passed to
`vm.Run`. A context derived inside `vm.Run` keeps the values, the `Done`
channel, the error, the cause and the deadline, but it cannot be `==` to its
parent. Two placements resolve this, and the choice is the maintainer's
([amendments](amendments.md#maintainer-decisions)):

| Placement | Identity at `vm.Run` | Who is managed |
| --- | --- | --- |
| Begin inside `vm.Run` (the patch) | Lost for every caller | Every run, with no embedder change |
| Begin at the embedder, `vm.Run` forwards unchanged (Tier 1) | Kept | Engine runs. A direct `vm.Run` caller opts in or its acquiring producers return `ErrUnmanaged` |

The engine already derives its own context five times per run, so identity
with the engine caller's context is not a released property there.
