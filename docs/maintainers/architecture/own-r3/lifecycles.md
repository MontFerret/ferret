# Ownership at ten lifecycle boundaries

Read each sequence against the numbered rules in the [proposed specification](architecture.md). Arrows show who can act on a resource and when. They do not prescribe locks or allocation strategy.

### 1. Ordinary scalar host invocation

```mermaid
sequenceDiagram
    participant V as VM
    participant H as Host callback
    V->>H: Issue call authority with original Go parent
    H->>H: Read a context value and compute 42
    H-->>V: Return 42
    V->>V: Expire authority before next attempt
```

Rule 2. This path creates no grant and changes no acquisition ledger.

### 2. Borrowed-resource passthrough

```mermaid
sequenceDiagram
    participant L as Caller and lender
    participant V as VM and host callback
    participant R as Raw result
    L->>V: Lend an open handle
    V->>V: Identity returns its input
    V->>R: Detach borrowed root
    R->>R: Dispose result
    L->>L: Physical use succeeds, zero Ferret closes
```

Rules 1–2 and 5. The lender covers the borrow interval, including materialization if requested.

### 3. Conditional resource acquisition

```mermaid
sequenceDiagram
    participant H as Same registered host callback
    participant A as Managed account
    participant P as Provider
    alt Borrow or scalar
        H-->>H: Return value directly
    else New acquisition
        H->>A: Reserve one slot
        A-->>H: Reservation or capacity error
        opt Reservation succeeded
            H->>P: Invoke factory
            P-->>H: Fresh exclusive grant
            H->>A: Commit before publication
            A-->>H: Accepted value
        end
    end
```

Rule 3. The accepted charge replaces its reservation. A failed commit follows the rollback rule.

### 4. Partial acquisition failure

```mermaid
sequenceDiagram
    participant A as Account
    participant P as Private operation
    participant F as Factory
    A->>P: Reserve before managed factory starts
    P->>F: Begin construction
    F->>F: Open first component and arm rollback
    F->>F: Later component fails or panics
    F->>F: Unwind unpublished prefix in reverse order
    F-->>P: Failure and cleanup evidence, or original panic
    P->>A: Finish rollback and refund slot
```

Rules 3 and 6. While rollback blocks, a competing managed factory at capacity cannot start.

### 5. Recovered failure after a side effect

```mermaid
sequenceDiagram
    participant H as Attempt A
    participant E as Execution
    participant B as Opaque box
    participant R as Recovery
    H->>E: Commit fresh handle
    H->>B: Store its loan
    H->>H: Later work fails, settle private cursor
    H-->>E: Attempt error with its cleanup faults
    E->>E: Expire A before entering recovery
    E->>R: Deliver failed attempt
    R->>B: Read previously published handle
    B-->>R: Live until execution or result settles it
```

Rules 2–4. Revocation precedes entry into recovery. D10's otherwise unassigned successful-operation faults go directly to their operation reporter. They do not follow another attempt.

### 6. Raw result escape

```mermaid
sequenceDiagram
    participant E as Execution
    participant R as Raw result
    participant P as VM pool
    E->>R: Atomically move root, grants and original account
    E-->>P: Return reusable VM
    P->>P: Reuse or evict VM
    R->>R: Access native nested resource
    R->>R: First close claims its grants
```

Rule 5. Even a scalar result can hold discarded acquisitions. Materialized public bytes have a separate owner.

### 7. Fresh acquisition in a detached materializer

```mermaid
sequenceDiagram
    participant C as Raw caller or embedding guard
    participant R as Detached result
    participant M as Materializer
    C->>R: Consume one conversion attempt
    R->>M: Lend root and issue result-local authority
    M->>R: Reserve inherited capacity before open
    M->>R: Commit fresh grant before fallible encoding
    alt Success
        M-->>R: Produce detached content
    else Error or panic after commitment
        M-->>R: Unwind with conversion outcome
    end
    R->>R: Expire materializer authority on exit
    R-->>C: Deliver content, error or original panic
    C->>R: Dispose inherited and freshly committed grants
```

Rules 3 and 5. Expiry occurs before the terminal call returns or propagates a panic. A private cursor instead closes at encoder exit. When no slot is available the factory never runs.

### 8. Result disposal and output delivery

```mermaid
sequenceDiagram
    participant C as Caller
    participant R as Raw result
    participant H as Release hooks
    C->>R: First Close
    R->>R: Invalidate root and seal
    loop Reverse acceptance order
        R->>H: Claim entry, invoke release outside lock
        H-->>R: Success, error or isolated cleanup panic
    end
    R-->>C: Ordered cleanup outcome
    C->>R: Repeat Close
    R-->>C: nil
```

Rules 5–6. An embedding performs raw disposal before exposing its detached Output. During Consume, concurrent external Output.Close requests cancellation and waits for the callback and finalization before returning recorded cleanup.

### 9. Shared provider dependency

```mermaid
sequenceDiagram
    participant A as Result A
    participant P as Sharing provider
    participant B as Result B
    P->>A: One admitted lease over backend
    P->>B: Separate admitted lease over same backend
    A->>P: Release lease A
    B->>P: Access via still-live B
    B->>P: Release lease B
    P->>P: Last lease permits physical release
```

Rules 1, 3–4. Each accepted independent lease costs one slot in its account. Aliases of A cannot outlive A by naming the same lease twice.

### 10. Retained context during a later invocation

```mermaid
sequenceDiagram
    participant V as VM
    participant A as Retained context A
    participant B as Active callback B
    V->>A: Issue A
    V->>V: Expire A on return
    V->>B: Issue distinct B
    A->>A: Parent values, deadlines and cancellation still work
    A->>V: Try managed acquisition
    V-->>A: Authority expired
    A->>A: First late diagnostic lookup has no route
    B-->>V: B returns its own outcome
```

Rules 2 and 6. In the unmerged comparator, A could reach its originating reporter after return. Under D9 an explicitly owned operation completing rollback uses its operation route independently of A and B.
